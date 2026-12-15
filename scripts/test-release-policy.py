#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Check the project release policy without Git or network access."""

import json
from pathlib import Path
import subprocess
import sys
import unittest

from packaging import version as policy
from release_notes import release_notes


class PolicyTests(unittest.TestCase):
    def test_latest_notes_match_the_manifest(self):
        heading = "## [1.0.0](https://github.com/example/git-ez/compare/v0.9.0...v1.0.0)"
        notes = heading + "\n\n* A new command."
        self.assertEqual(release_notes(notes + "\n\n## [0.9.0]\n\n* Older.", "1.0.0"), notes)
        for invalid in (heading, "## [0.9.0]\n\n" + notes, notes.replace("...v1.0.0", "...v1.0.1")):
            with self.assertRaises(ValueError):
                release_notes(invalid, "1.0.0")

    def test_imports_from_repository_root(self):
        subprocess.run([sys.executable, "-c", "from scripts.packaging import homebrew, packages"],
                       cwd=Path(__file__).resolve().parents[1], check=True)

    def test_manifest_requires_one_root_version(self):
        for manifest in (None, ["."], {}, {".": 1}, {".": "0.1.0", "extra": "0.1.0"}, {".": "invalid"}):
            with self.subTest(manifest=manifest), self.assertRaises(ValueError):
                policy.manifest_version(json.dumps(manifest))

    def test_publishable_and_stable_tags(self):
        self.assertTrue(policy.is_release_tag("v0.3.0", stable_only=True))
        for tag in ("v0.3.0-alpha.1", "v1.0.0-beta.12", "v1.0.0-rc.2"):
            self.assertTrue(policy.is_release_tag(tag))
            self.assertFalse(policy.is_release_tag(tag, stable_only=True))
        for tag in ("1.0.0", "v1.0.0-rc.0", "v01.0.0", "v0.0.0-dev.abcd", "v0.0.0-snapshot.abcd", None):
            self.assertFalse(policy.is_release_tag(tag))

    def test_published_channels(self):
        for version in ("0.10.0", "0.10.0-beta.12", "1.0.0-alpha.1", "2.0.0-rc.3"):
            with self.subTest(version=version):
                self.assertEqual(policy.parse(version).core, version.split("-")[0])
        for version in ("", "1.2", "01.2.3", "1.2.3-alpha", "1.2.3-beta.0", "1.2.3-preview.1",
                        "1.2.3-rc.01", "v1.2.3", "1.2.3+build", " 1.2.3", "1.2.3\n", "1.2.3;exit 0"):
            with self.subTest(version=version), self.assertRaises(ValueError):
                policy.parse(version)


if __name__ == "__main__":
    unittest.main()
