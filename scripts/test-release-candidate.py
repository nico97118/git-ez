#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only

import datetime
import json
import pathlib
import tempfile
import unittest
from unittest.mock import patch

import release_candidate as candidate

REPO = "nico97118/git-ez"
SHA = "a" * 40
ACTOR = "release-bot[bot]"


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
    def test_selects_landed_bot_pr(self):
        self.assertTrue(candidate.release_pr(pull_request(), REPO, SHA, ACTOR))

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
                self.assertFalse(candidate.release_pr(pull_request(**fields), REPO, SHA, ACTOR))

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
            candidate.prepare_changelog(changelog, version, REPO, date)
            text = changelog.read_text()
            candidate.validate_changelog(text, version, REPO)
            self.assertIn(f"## [{version}] - {date}\n\n### Fixed\n\n- One change.", text)
            self.assertEqual(text.count("One change."), 1)
            self.assertIn("## [0.1.0-alpha.2] - 2026-11-30\n\n- Previous release.", text)
            with self.assertRaises(ValueError):
                candidate.validate_changelog(text, "0.1.0-alpha.4", REPO)

    def test_requires_successful_main_ci_for_exact_sha(self):
        files = [[{"filename": name} for name in (".release-please-manifest.json", "CHANGELOG.md")]]
        run = {"head_sha": "b" * 40, "conclusion": "success", "head_repository": {"full_name": REPO}}
        with patch.object(candidate.subprocess, "run") as git, patch.object(
            candidate, "gh_pages", side_effect=[[[pull_request()]], files, [{"workflow_runs": [run]}]],
        ):
            git.return_value.returncode = 0
            with self.assertRaisesRegex(ValueError, "Main CI has not succeeded"):
                candidate.find_candidate(SHA, REPO, ACTOR)

    def test_rejects_release_pr_that_also_changes_workflow(self):
        files = [[{"filename": name} for name in (
            ".release-please-manifest.json", "CHANGELOG.md", ".github/workflows/release.yml",
        )]]
        with patch.object(candidate.subprocess, "run") as git, patch.object(
            candidate, "gh_pages", side_effect=[[[pull_request()]], files],
        ):
            git.return_value.returncode = 0
            with self.assertRaisesRegex(ValueError, "must change only"):
                candidate.find_candidate(SHA, REPO, ACTOR)


if __name__ == "__main__":
    unittest.main()
