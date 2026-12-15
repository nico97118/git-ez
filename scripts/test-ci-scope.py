#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

"""Regression checks for the lightweight PR checks."""

from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

CLASSIFIER = Path(__file__).with_name("ci-scope.py").resolve()


class ScopeTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.git("init", "-q")
        self.write("README.md", "old")
        self.write("docs/index.html", "old")
        self.write("docs/assets/terminal-player.js", "old")
        self.write("docs/usage.md", "old")
        self.write("CHANGELOG.md", "old")
        self.write("cmd/git-ez/release-version.json", "old")
        self.base = self.commit()

    def git(self, *args):
        return subprocess.check_output(
            ["git", "-c", "user.name=CI fixture", "-c", "user.email=ci@example.invalid",
             "-c", "commit.gpgsign=false", *args],
            cwd=self.root, text=True,
        ).strip()

    def write(self, name, content="new"):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")

    def commit(self):
        self.git("add", "-A")
        tree = self.git("write-tree")
        if hasattr(self, "base"):
            return self.git("commit-tree", tree, "-p", self.base, "-m", "change")
        return self.git("commit-tree", tree, "-m", "base")

    def scope(self, head, release=False):
        result = subprocess.check_output(
            [sys.executable, CLASSIFIER, self.base, head, str(release).lower()], cwd=self.root, text=True,
        ).strip()
        self.assertIn(result, {"false", "true"})
        return result

    def test_release_requires_exactly_two_modified_regular_files(self):
        self.write("CHANGELOG.md")
        self.assertEqual(self.scope(self.commit(), release=True), "false")
        self.write("cmd/git-ez/release-version.json")
        head = self.commit()
        self.assertEqual(self.scope(head), "false")
        self.assertEqual(self.scope(head, release=True), "true")
        self.write("docs/usage.md")
        self.assertEqual(self.scope(self.commit(), release=True), "false")
        self.write("docs/usage.md", "old")
        manifest = self.root / "cmd/git-ez/release-version.json"
        manifest.unlink()
        manifest.symlink_to("../../README.md")
        self.assertEqual(self.scope(self.commit(), release=True), "false")

    def test_only_prose_and_site_changes_use_light_checks(self):
        for name in ("README.md", "docs/index.html", "docs/assets/terminal-player.js", "docs/maintainers/new guide.md"):
            self.write(name)
        self.assertEqual(self.scope(self.commit()), "true")

    def test_unrecognized_or_operational_changes_require_full_checks(self):
        self.assertEqual(self.scope(self.base), "false")
        self.write("README.md")
        for name in ("internal/engine/new.go", "go.sum", "docs/audit/example.json",
                     "docs/man/git-ez.1", "docs/new.js", "scripts/ci.sh",
                     ".github/workflows/ci.yml"):
            with self.subTest(path=name):
                self.write(name)
                self.assertEqual(self.scope(self.commit()), "false")
                (self.root / name).unlink()

    def test_missing_entry_point_or_symlink_requires_full_checks(self):
        entry = self.root / "docs/index.html"
        entry.unlink()
        self.assertEqual(self.scope(self.commit()), "false")
        self.write("docs/index.html", "old")
        (self.root / "docs/linked.md").symlink_to("usage.md")
        self.assertEqual(self.scope(self.commit()), "false")


if __name__ == "__main__":
    unittest.main()
