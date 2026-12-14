#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

import datetime
import json
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import promote_release as promote
import release_candidate as candidate
from packaging.packages import versions

REPO = "nico97118/git-ez"
DATE = datetime.date(2026, 12, 14)
HISTORY = """## [Unreleased]

## [1.2.3-rc.2] - 2026-12-10

- Prior entry.

[Unreleased]: https://github.com/nico97118/git-ez/compare/v1.2.3-rc.2...main
"""


class PromotionPolicyTests(unittest.TestCase):
    def test_first_prerelease_is_packageable_and_promotable(self):
        config = json.loads((candidate.ROOT / "release-please-config.json").read_text())
        package = config["packages"]["."]
        self.assertEqual(package["versioning"], "prerelease")
        self.assertIs(package["prerelease"], True)
        # Release Please uses the configured suffix verbatim after a stable tag.
        first = "0.2.1-" + package["prerelease-type"]
        self.assertEqual(first, "0.2.1-alpha.1")
        self.assertEqual(versions(first)["deb"], "0.2.1~alpha.1")
        self.assertEqual(candidate.promotion_version(first, "beta"), "0.2.1-beta.1")

    def test_adjacent_channels_only(self):
        for current, channel, expected in (
            ("0.2.0-alpha.12", "beta", "0.2.0-beta.1"),
            ("1.2.3-beta.1", "rc", "1.2.3-rc.1"),
            ("1.2.3-rc.2", "stable", "1.2.3"),
        ):
            self.assertEqual(candidate.promotion_version(current, channel), expected)
            for other in {"alpha", "beta", "rc", "stable", ""} - {channel}:
                with self.assertRaises(ValueError):
                    candidate.promotion_version(current, other)
        for invalid in ("1.0.0", "1.0.0-preview.1", "01.2.3-rc.1", "1.0.0-rc.01"):
            with self.assertRaises(ValueError):
                candidate.promotion_version(invalid, "stable")

    def test_no_changes_and_curated_notes(self):
        for notes in ("", "### Fixed\n\n- A fix."):
            original = HISTORY.replace("[Unreleased]\n", f"[Unreleased]\n{notes}\n")
            text = candidate.render_changelog(original, "1.2.3", REPO, DATE, fallback="Promotion note.")
            candidate.validate_changelog(text, "1.2.3", REPO)
            self.assertIn(notes or "Promotion note.", text)
            self.assertEqual("Promotion note." in text, not notes)
            self.assertIn("- Prior entry.", text)

    def test_create_and_update_pr_use_the_release_bot_contract(self):
        url = "https://example.invalid/42"
        with patch.object(subprocess, "check_output", return_value=url + "\n") as create:
            self.assertEqual(promote.submit_pr(REPO, "a" * 40, "1.2.3-rc.2", "1.2.3", None), url)
        args = create.call_args.args[0]
        self.assertEqual(args[:3], ["gh", "pr", "create"])
        self.assertEqual(args[args.index("--label") + 1], "autorelease: pending")
        self.assertEqual(args[args.index("--base") + 1], "main")
        self.assertEqual(args[args.index("--head") + 1], candidate.RELEASE_BRANCH)
        self.assertIn(candidate.PROMOTION_MARKER, args[args.index("--body") + 1])
        with patch.object(subprocess, "run") as edit:
            pr = {"number": 42, "html_url": url}
            self.assertEqual(promote.submit_pr(REPO, "a" * 40, "1.2.3-rc.2", "1.2.3", pr), url)
        args = edit.call_args.args[0]
        self.assertEqual(args[:4], ["gh", "pr", "edit", "42"])
        self.assertEqual(args[args.index("--title") + 1], "chore(main): release 1.2.3")

    def test_stable_rechecks_the_rc_tree(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(candidate, "ROOT", Path(tmp)):
            def commit():
                candidate.git("add", ".")
                candidate.git("-c", "user.name=CI", "-c", "user.email=ci@example.invalid",
                              "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")

            candidate.git("init", "-q")
            source = Path(tmp, "source")
            source.write_text("published")
            commit()
            subprocess.run(["git", "tag", "v1.2.3-rc.2"], cwd=tmp, check=True)
            candidate.check_stable_tree("1.2.3-rc.2", "HEAD")
            Path(tmp, "CHANGELOG.md").write_text("notes")
            manifest = Path(tmp, candidate.MANIFEST)
            manifest.parent.mkdir(parents=True)
            manifest.write_text("version")
            commit()
            candidate.check_stable_tree("1.2.3-rc.2", "HEAD")
            source.write_text("changed after review")
            commit()
            with self.assertRaisesRegex(ValueError, "another RC"):
                candidate.check_stable_tree("1.2.3-rc.2", "HEAD")


class PromotionWorkflowTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name, "checkout")
        self.root.mkdir()
        self.enterContext(patch.object(candidate, "ROOT", self.root))
        candidate.git("init", "-q", "-b", "main")
        candidate.git("config", "user.name", "CI")
        candidate.git("config", "user.email", "ci@example.invalid")
        candidate.git("config", "commit.gpgsign", "false")
        candidate.git("init", "--bare", "-q", "../remote")
        candidate.git("remote", "add", "origin", "../remote")
        self.manifest = self.root / candidate.MANIFEST
        self.manifest.parent.mkdir(parents=True)
        self.manifest.write_text('{".":"1.2.3-rc.2"}\n')
        (self.root / "CHANGELOG.md").write_text(HISTORY)
        candidate.git("add", ".")
        candidate.git("commit", "-qm", "published")
        self.base = candidate.git("rev-parse", "HEAD").strip()
        candidate.git("tag", "v1.2.3-rc.2")
        candidate.git("push", "-q", "origin", "main")
        self.branch = "origin/" + candidate.RELEASE_BRANCH
        self.pulls = self.enterContext(patch.object(candidate, "release_pulls", return_value=[]))
        self.ready = self.enterContext(patch.object(candidate, "baseline_status", return_value=(True, "")))
        self.submit = self.enterContext(patch.object(promote, "submit_pr"))

    def dispatch(self):
        promote.promote(REPO, self.base, "stable", DATE)

    def pending(self):
        head = candidate.git("rev-parse", self.branch).strip()
        return dict(head=dict(ref=candidate.RELEASE_BRANCH, repo=dict(full_name=REPO), sha=head),
                    base=dict(ref="main", repo=dict(full_name=REPO), sha=self.base),
                    user=dict(login=candidate.BOT), labels=[dict(name=promote.PENDING)],
                    body=candidate.PROMOTION_MARKER, number=42, html_url="https://example.invalid/42")

    def test_promotes_an_unchanged_rc_and_can_retry(self):
        self.dispatch()
        self.submit.assert_called_once_with(REPO, self.base, "1.2.3-rc.2", "1.2.3", None)
        pr = self.pending()
        self.assertEqual(candidate.manifest_version_at_revision(self.branch), "1.2.3")
        self.assertEqual(candidate.git("rev-parse", "main").strip(), self.base)
        self.assertEqual(candidate.git("diff", "--name-only", "main", self.branch).splitlines(),
                         ["CHANGELOG.md", candidate.MANIFEST])
        notes = candidate.git("show", self.branch + ":CHANGELOG.md")
        self.assertIn("Promote [v1.2.3-rc.2]", notes)
        candidate.validate_changelog(notes, "1.2.3", REPO)
        candidate.check_stable_transition("1.2.3", self.base, self.branch)
        self.assertEqual(candidate.git("status", "--porcelain"), "")
        self.dispatch()  # Retry after pushing but before PR creation.
        self.pulls.return_value = [pr]
        self.assertTrue(candidate.promotion_pending(REPO))
        self.dispatch()
        self.assertEqual(self.pending()["head"], pr["head"])
        self.assertEqual(self.submit.call_args.args[-1], pr)

    def test_replaces_only_the_generated_pending_increment(self):
        history = HISTORY.replace("[Unreleased]\n", "[Unreleased]\n\n### Fixed\n\n- A fix.\n")
        (self.root / "CHANGELOG.md").write_text(history)
        candidate.git("commit", "-am", "notes", "-q")
        self.base = candidate.git("rev-parse", "HEAD").strip()
        candidate.git("push", "-q", "origin", "main")
        self.manifest.write_text('{\n  ".": "1.2.3-rc.3"\n}\n')
        (self.root / "CHANGELOG.md").write_text(candidate.render_changelog(history, "1.2.3-rc.3", REPO, DATE))
        candidate.git("add", ".")
        head = candidate.git("commit-tree", candidate.git("write-tree").strip(), "-p", self.base, "-m", "bot").strip()
        candidate.git("push", "-q", "origin", f"{head}:refs/heads/{candidate.RELEASE_BRANCH}")
        candidate.git("restore", "--source=HEAD", "--staged", "--worktree", ".")
        pr = self.pending()
        pr["body"] = "Automatic increment"
        self.pulls.return_value = [pr]
        self.assertFalse(candidate.promotion_pending(REPO))
        self.dispatch()
        self.assertEqual(self.submit.call_args.args[-1], pr)
        self.assertIn("- A fix.", candidate.git("show", self.branch + ":CHANGELOG.md"))
        self.assertEqual(candidate.manifest_version_at_revision(self.branch), "1.2.3")

    def test_refuses_hand_edited_release_notes(self):
        self.dispatch()
        candidate.git("switch", "-q", "--detach", self.branch)
        with (self.root / "CHANGELOG.md").open("a") as notes:
            notes.write("Manual changes\n")
        candidate.git("commit", "-qam", "manual edits")
        candidate.git("push", "-q", "origin", f"HEAD:refs/heads/{candidate.RELEASE_BRANCH}")
        candidate.git("switch", "-q", "main")
        self.pulls.return_value = [self.pending()]
        with self.assertRaisesRegex(ValueError, "manual edits"):
            self.dispatch()
        self.submit.assert_called_once()

    def test_refuses_unpublished_or_existing_target(self):
        self.ready.return_value = False, "paused"
        with self.assertRaisesRegex(ValueError, "paused"):
            self.dispatch()
        self.ready.return_value = True, ""
        candidate.git("tag", "v1.2.3")
        with self.assertRaisesRegex(ValueError, "already exists"):
            self.dispatch()
        self.submit.assert_not_called()

    def test_rejects_untrusted_or_changed_branch(self):
        self.dispatch()
        pr = self.pending()
        self.pulls.return_value = [pr | {"user": {"login": "someone"}}]
        with self.assertRaisesRegex(ValueError, "bot"):
            self.dispatch()
        self.pulls.return_value = [pr]
        pr["head"]["sha"] = "a" * 40
        with self.assertRaisesRegex(ValueError, "moved"):
            self.dispatch()
        self.submit.assert_called_once()


if __name__ == "__main__":
    unittest.main()
