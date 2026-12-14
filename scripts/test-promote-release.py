#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

import datetime
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import release_candidate as candidate

REPO = "nico97118/git-ez"
DATE = datetime.date(2026, 12, 14)
HISTORY = """## [Unreleased]

## [1.2.3-rc.2] - 2026-12-10

- Prior entry.

[Unreleased]: https://github.com/nico97118/git-ez/compare/v1.2.3-rc.2...main
"""


class PromotionPolicyTests(unittest.TestCase):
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


if __name__ == "__main__":
    unittest.main()
