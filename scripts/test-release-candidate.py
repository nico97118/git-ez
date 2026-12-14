#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only

import base64
import datetime
import json
import pathlib
import tempfile
import unittest
from unittest.mock import patch

import release_candidate as candidate

REPO = "nico97118/git-ez"
SHA = "a" * 40
ACTOR = candidate.BOT
SMOKE = {"name": "Landed commit smoke", "conclusion": "success"}


def pull_request(**overrides):
    record = {
        "number": 123,
        "merged_at": "2026-12-03T13:00:00Z",
        "merge_commit_sha": SHA,
        "base": {"ref": "main", "repo": {"full_name": REPO}},
        "head": {"ref": "release-please--branches--main", "repo": {"full_name": REPO}},
        "user": {"login": ACTOR},
        "labels": [{"name": "autorelease: pending"}],
    }
    return record | overrides


class ReleaseCandidateTests(unittest.TestCase):
    def test_push_and_publication_accept_published_stable_and_prerelease_tags(self):
        for version in ("1.2.3", "1.2.3-alpha.1"):
            tag = "v" + version
            release = {"tag_name": tag, "draft": False, "published_at": "2026-12-14T12:00:00Z"}
            for trigger in ("", tag):
                with self.subTest(version=version, trigger=trigger), patch.object(
                    candidate, "gh_pages", return_value=[[], [release]],
                ):
                    self.assertTrue(candidate.baseline_status(REPO, version, trigger)[0])

    def test_release_please_waits_for_the_current_publication(self):
        for releases in ([], [{"tag_name": "v1.2.2"}], [{"tag_name": "v1.2.3", "draft": True}],
                         [{"tag_name": "v1.2.3", "draft": False, "published_at": None}]):
            with self.subTest(releases=releases), patch.object(candidate, "gh_pages", return_value=[releases]):
                self.assertFalse(candidate.baseline_status(REPO, "1.2.3", "")[0])
        with patch.object(candidate, "gh_pages") as api:
            self.assertFalse(candidate.baseline_status(REPO, "1.2.3", "v1.2.2")[0])
            api.assert_not_called()

    def test_selects_landed_bot_pr(self):
        self.assertTrue(candidate.release_pr(pull_request(), REPO, SHA))

    def test_rejects_unrelated_or_unmerged_prs(self):
        for fields in (
            {"merged_at": None},
            {"merge_commit_sha": "b" * 40},
            {"head": {"ref": "ordinary-change", "repo": {"full_name": REPO}}},
            {"head": {"ref": "release-please--branches--main", "repo": {"full_name": "fork/git-ez"}}},
            {"user": {"login": "contributor"}},
            {"labels": []},
        ):
            with self.subTest(fields=fields):
                self.assertFalse(candidate.release_pr(pull_request(**fields), REPO, SHA))

    def test_manifest_semver(self):
        for version in ("0.1.0-alpha.3", "0.1.0-beta.1", "0.1.0-rc.1", "0.1.0", "1.2.3-7-x"):
            self.assertEqual(candidate.manifest_version(json.dumps({".": version})), version)
        for version in ("v0.1.0", "00.1.0", "0.1.0-01", "0.1.0-rc..1", "0.1.0-"):
            with self.subTest(version=version), self.assertRaises(ValueError):
                candidate.manifest_version(json.dumps({".": version}))

    def test_rolls_curated_notes_forward(self):
        with tempfile.TemporaryDirectory() as directory:
            changelog = pathlib.Path(directory) / "CHANGELOG.md"
            changelog.write_text(
                "# Changelog\n\n## [Unreleased]\n\n### Fixed\n\n- One change.\n\n"
                "## [0.1.0-alpha.2] - 2026-11-30\n\n- Previous release.\n\n"
                "[Unreleased]: https://github.com/nico97118/git-ez/compare/v0.1.0-alpha.2...main\n"
            )
            version = "0.1.0-alpha.3"
            date = datetime.date(2026, 12, 3)
            text = candidate.render_changelog(changelog.read_text(), version, REPO, date)
            candidate.validate_changelog(text, version, REPO)
            self.assertIn(f"## [{version}] - {date}\n\n### Fixed\n\n- One change.", text)
            self.assertEqual(text.count("One change."), 1)
            self.assertIn("## [0.1.0-alpha.2] - 2026-11-30\n\n- Previous release.", text)
            with self.assertRaises(ValueError):
                candidate.validate_changelog(text, "0.1.0-alpha.4", REPO)

    def test_updates_only_the_bot_branch_at_its_expected_head(self):
        base = "b" * 40
        pr = pull_request()
        pr["head"]["sha"] = SHA
        pr["base"]["sha"] = base
        previous = (
            "## [Unreleased]\n\n### Fixed\n\n- Curated fix.\n\n"
            "## [0.1.0-alpha.2] - 2026-11-30\n\n- Previous release.\n\n"
            "[Unreleased]: https://github.com/nico97118/git-ez/compare/v0.1.0-alpha.2...main\n"
        )
        with patch.object(candidate, "gh_pages", return_value=[[pr]]), patch.object(
            candidate, "read_remote_file", side_effect=['{".":"0.1.0-alpha.3"}', previous, previous],
        ), patch.object(candidate.subprocess, "check_output", return_value="ahead\n"), patch.object(
            candidate.subprocess, "run",
        ) as commit:
            candidate.update_release_pr(REPO)
        request = json.loads(commit.call_args.kwargs["input"])["variables"]["input"]
        self.assertEqual(request["expectedHeadOid"], SHA)
        self.assertEqual(request["branch"], {
            "repositoryNameWithOwner": REPO, "branchName": candidate.RELEASE_BRANCH,
        })
        entries = request["fileChanges"]["additions"]
        self.assertEqual([entry["path"] for entry in entries], ["CHANGELOG.md"])
        self.assertIn("### Fixed\n\n- Curated fix.", base64.b64decode(entries[0]["contents"]).decode())

    def test_ignores_a_release_branch_opened_by_a_contributor(self):
        pr = pull_request(user={"login": "contributor"})
        with patch.object(candidate, "gh_pages", return_value=[[pr]]), patch.object(
            candidate, "read_remote_file",
        ) as read:
            candidate.update_release_pr(REPO)
        read.assert_not_called()

    def test_release_candidate_reads_the_canonical_manifest_at_the_merge_sha(self):
        run = {"id": 42, "head_sha": SHA, "head_repository": {"full_name": REPO}}
        files = [[{"filename": name} for name in (candidate.MANIFEST, "CHANGELOG.md")]]
        pages = [[[pull_request()]], files, [{"workflow_runs": [run]}], [{"jobs": [SMOKE]}]]
        with patch.object(candidate.subprocess, "run") as git_run, patch.object(
            candidate, "gh_pages", side_effect=pages,
        ), patch.object(
            candidate, "git", side_effect=[candidate.MANIFEST + "\n", '{".":"0.1.0-alpha.3"}', "changelog"],
        ) as git, patch.object(candidate, "validate_changelog") as validate:
            git_run.return_value.returncode = 0
            self.assertEqual(candidate.find_candidate(SHA, REPO), (123, "v0.1.0-alpha.3"))
            git.assert_any_call("show", f"{SHA}:{candidate.MANIFEST}")
            validate.assert_called_once_with("changelog", "0.1.0-alpha.3", REPO)

    def test_rejects_missing_obsolete_or_ambiguous_source_manifest(self):
        obsolete = ".release-please-manifest.json"
        for paths in ("", obsolete, f"{obsolete}\n{candidate.MANIFEST}"):
            with self.subTest(paths=paths), patch.object(candidate, "git", return_value=paths) as git:
                with self.assertRaisesRegex(ValueError, "canonical release manifest"):
                    candidate.manifest_version_at_revision(SHA)
                git.assert_called_once_with("ls-tree", "-r", "--name-only", SHA, "--", candidate.MANIFEST, obsolete)

    def test_rejects_obsolete_manifest_in_release_pr(self):
        files = [[{"filename": name} for name in (".release-please-manifest.json", "CHANGELOG.md")]]
        with patch.object(candidate.subprocess, "run") as git, patch.object(
            candidate, "gh_pages", side_effect=[[[pull_request()]], files],
        ):
            git.return_value.returncode = 0
            with self.assertRaisesRegex(ValueError, "must change only"):
                candidate.find_candidate(SHA, REPO)

    def test_probe_ignores_ordinary_pushes(self):
        for records in ([], [pull_request(user={"login": "contributor"})]):
            with patch.object(candidate, "gh_pages", return_value=[records]) as api:
                self.assertIsNone(candidate.merged_release_pr(SHA, REPO))
                api.assert_called_once_with(f"repos/{REPO}/commits/{SHA}/pulls")

    def test_release_depends_on_smoke_even_during_main_ci_and_recovery(self):
        for conclusion in (None, "failure", "success"):
            run = {"id": 42, "head_sha": SHA, "head_repository": {"full_name": REPO},
                   "conclusion": conclusion}
            for job in (SMOKE, SMOKE | {"name": "Other"}, SMOKE | {"conclusion": "failure"},
                        SMOKE | {"conclusion": None}, SMOKE | {"conclusion": "skipped"}):
                with self.subTest(run=conclusion, job=job), patch.object(
                    candidate, "gh_pages", side_effect=[[{"workflow_runs": [run]}], [{"jobs": [job]}]],
                ) as api:
                    self.assertEqual(candidate.smoke_succeeded(SHA, REPO), job == SMOKE)
                    self.assertIn(f"head_sha={SHA}&event=push&branch=main", api.call_args_list[0].args[0])
                    self.assertEqual(api.call_args.args[0], f"repos/{REPO}/actions/runs/42/jobs")

    def test_requires_successful_main_ci_for_exact_sha(self):
        files = [[{"filename": name} for name in ("cmd/git-ez/release-version.json", "CHANGELOG.md")]]
        run = {"head_sha": "b" * 40, "conclusion": "success", "head_repository": {"full_name": REPO}}
        with patch.object(candidate.subprocess, "run") as git, patch.object(
            candidate, "gh_pages", side_effect=[[[pull_request()]], files, [{"workflow_runs": [run]}]],
        ):
            git.return_value.returncode = 0
            with self.assertRaisesRegex(ValueError, "Main CI smoke test has not succeeded"):
                candidate.find_candidate(SHA, REPO)

    def test_rejects_release_pr_that_also_changes_workflow(self):
        files = [[{"filename": name} for name in (
            "cmd/git-ez/release-version.json", "CHANGELOG.md", ".github/workflows/release.yml",
        )]]
        with patch.object(candidate.subprocess, "run") as git, patch.object(
            candidate, "gh_pages", side_effect=[[[pull_request()]], files],
        ):
            git.return_value.returncode = 0
            with self.assertRaisesRegex(ValueError, "must change only"):
                candidate.find_candidate(SHA, REPO)


if __name__ == "__main__":
    unittest.main()
