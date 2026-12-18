#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Run the real staging script against an offline GitHub CLI fixture."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

SCRIPTS = Path(__file__).resolve().parent
REPO = "example/git-ez"
# Replay one response per API read and record the requested writes.
FAKE_GH = r'''#!/bin/sh
set -eu
printf '%s\n' "$*" >> calls
if [ "$1" = api ] && [ "$2" = -X ]; then
    [ "$3" = PATCH ] && [ "$4" = "repos/$GITHUB_REPOSITORY/releases/42" ] || exit 1
    cp "${6#body=@}" notes
    case "$RELEASE_TAG" in *-*) pre=true ;; *) pre=false ;; esac
    case "$*" in
      *draft=false*)
        git push -q origin "$SOURCE_COMMIT:refs/tags/$RELEASE_TAG"
        draft=false ;;
      *) draft=true ;;
    esac
    printf '{"id":42,"draft":%s,"prerelease":%s}\n' "$draft" "$pre"
elif [ "$1" = api ]; then
    [ "$2" = "repos/$GITHUB_REPOSITORY/releases/42" ] || exit 1
    sed -n "$(grep -c '^api repos/' calls)p" responses
fi
'''


class StageTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        gh = self.root / "gh"
        gh.write_text(FAKE_GH)
        gh.chmod(0o755)
        (self.root / "curl").symlink_to(gh)
        scripts = self.root / "scripts"
        scripts.mkdir()
        shutil.copy(SCRIPTS / "release_notes.py", scripts)
        # Integrity of the seven real archives is covered by test-release.py.
        (scripts / "verify-release.py").write_text(
            'import subprocess, sys\nsubprocess.run(["sha256sum", "-c", "SHA256SUMS"], cwd=sys.argv[1], check=True)\n'
        )
        self.dist = self.root / "dist"
        self.dist.mkdir()

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.root, text=True).strip()

    def prepare(self, tag="v1.0.0"):
        git = self.git
        git("init", "-q")
        git("config", "user.name", "CI")
        git("config", "user.email", "ci@example.invalid")
        git("init", "-q", "--bare", "origin.git")
        git("remote", "add", "origin", str(self.root / "origin.git"))
        (self.root / "CHANGELOG.md").write_text(
            f"# Changelog\n\n## [{tag[1:]}](https://github.com/{REPO}/compare/v0.9.0...{tag}) (2026-12-14)\n"
            "\n### Features\n\n* Release.\n\n## [0.9.0] - 2026-11-30\n\n- Older version.\n"
        )
        git("add", "CHANGELOG.md")
        git("commit", "--no-gpg-sign", "-qm", "release")
        sha = git("rev-parse", "HEAD")
        git("update-ref", "refs/remotes/origin/main", sha)
        self.env = dict(os.environ, PATH=str(self.root) + os.pathsep + os.environ["PATH"], GH_TOKEN="fixture",
                        GITHUB_REPOSITORY=REPO, RELEASE_TAG=tag, RELEASE_ID="42", SOURCE_COMMIT=sha)
        (self.dist / "provenance.json").write_text(json.dumps(dict(version=tag, tag=tag, source_commit=sha, repository=REPO)))
        (self.dist / "binary").write_text("archive")
        sums = subprocess.check_output(["sha256sum", "binary", "provenance.json"], cwd=self.dist)
        (self.dist / "SHA256SUMS").write_bytes(sums)

        self.assets = [
            dict(name=p.name, state="uploaded", digest="sha256:" + hashlib.sha256(p.read_bytes()).hexdigest())
            for p in sorted(self.dist.iterdir())
        ]

    def release(self, assets=None, *, draft=True):
        tag = self.env["RELEASE_TAG"]
        body = (self.root / "CHANGELOG.md").read_text().split("## [0.9.0]")[0].split("# Changelog")[1].strip()
        return dict(id=42, tag_name=tag, prerelease="-" in tag, draft=draft, body=body,
                    target_commitish=self.env["SOURCE_COMMIT"], author={"login": "github-actions[bot]"},
                    assets=self.assets if assets is None else assets)

    def stage(self, mode, *responses, success=True):
        calls = self.root / "calls"
        calls.write_text("")
        (self.root / "responses").write_text("\n".join(map(json.dumps, responses)) + "\n")
        result = subprocess.run(["bash", SCRIPTS / "stage-release.sh", mode], cwd=self.root,
                                env=self.env, capture_output=True, text=True)
        self.assertEqual(result.returncode == 0, success, result.stdout + result.stderr)
        log = calls.read_text()
        self.assertEqual(sum(line.startswith("api repos/") for line in log.splitlines()), len(responses), log)
        return log

    def test_fill_resume_and_publish(self):
        self.prepare()
        calls = self.stage("draft", self.release([]), self.release())
        self.assertNotIn("draft=false", calls)
        self.assertEqual(self.git("ls-remote", "--tags", "origin"), "")
        for asset in self.assets:
            self.assertIn("releases/42/assets?name=" + asset["name"], calls)
        notes = (self.root / "notes").read_text()
        self.assertIn("git-ez_v1.0.0_source.tar.gz", notes)
        self.assertIn("GPL-3.0-only", notes)
        self.assertIn("### Features", notes)
        self.assertNotIn("Older version", notes)
        complete = self.release() | {"body": notes.strip()}
        partial = complete | {"assets": [a for a in self.assets if a["name"] != "binary"]}
        calls = self.stage("draft", partial, complete)
        self.assertIn("assets?name=binary", calls)
        self.assertEqual(calls.count("@dist/"), 1)
        self.assertNotIn("PATCH", calls)
        self.assertIn("draft=false", self.stage("automatic", complete))
        self.assertEqual(self.git("--git-dir=origin.git", "rev-parse", "v1.0.0"), self.env["SOURCE_COMMIT"])
        for mode in ("draft", "automatic"):
            calls = self.stage(mode, complete | {"draft": False})
            self.assertEqual(calls.splitlines(), ["api repos/example/git-ez/releases/42"])

    def test_rejects_replaced_draft_or_edited_notes(self):
        self.prepare()
        self.assertNotIn("PATCH", self.stage("automatic", {"message": "Not Found"}, success=False))
        for change in (dict(id=41), dict(body="edited"), dict(tag_name="v1.0.1"),
                       dict(target_commitish="main"), dict(prerelease=True), dict(author={"login": "other"})):
            calls = self.stage("automatic", self.release([]) | change, success=False)
            self.assertNotIn("PATCH", calls)
            self.assertNotIn("assets?", calls)

    def test_mismatch_refuses_all_uploads_and_publication(self):
        self.prepare()
        conflict = self.release([self.assets[0] | {"digest": "sha256:" + "0" * 64}])
        for mode in ("draft", "automatic"):
            calls = self.stage(mode, conflict, success=False)
            self.assertNotIn("assets?", calls)
            self.assertNotIn("PATCH", calls)

    def test_missing_digest_incomplete_or_corrupt_upload_blocks_publication(self):
        self.prepare()
        for asset in ({"digest": None}, {"digest": "sha256:wrong"}, {"state": "starter"}):
            with self.subTest(asset=asset):
                bad = self.release([self.assets[0] | asset, *self.assets[1:]])
                calls = self.stage("automatic", self.release([]), bad, success=False)
                self.assertIn("assets?", calls)
                self.assertNotIn("pr edit", calls)
                self.assertNotIn("PATCH", calls)

    def test_unknown_mode_and_unexpected_remote_file(self):
        self.prepare()
        self.assertEqual(self.stage("disabled", success=False), "")
        extra = self.release([*self.assets, self.assets[0] | {"name": "extra"}])
        self.assertNotIn("PATCH", self.stage("automatic", extra, success=False))

    def test_wrong_tag_target(self):
        self.prepare()
        self.git("commit", "--no-gpg-sign", "-qm", "other", "--allow-empty")
        self.git("push", "-q", "origin", "HEAD:refs/tags/v1.0.0")
        self.assertEqual(self.stage("draft", success=False), "")
        self.assertEqual(self.git("--git-dir=origin.git", "rev-parse", "v1.0.0"), self.git("rev-parse", "HEAD"))

    def test_existing_annotated_tag(self):
        self.prepare()
        self.git("tag", "--no-sign", "-a", "v1.0.0", "-m", "release")
        self.git("push", "-q", "origin", "refs/tags/v1.0.0")
        self.stage("draft", self.release())

    def test_stable_zero_is_corrected_before_manual_or_automatic_publication(self):
        self.prepare("v0.3.0")
        draft = self.release() | {"prerelease": True}
        calls = self.stage("draft", draft)
        self.assertIn("prerelease=false", calls)
        self.assertNotIn("draft=false", calls)
        self.assertNotIn("make_latest", calls)
        calls = self.stage("automatic", draft)
        self.assertIn("prerelease=false", calls)
        self.assertIn("draft=false", calls)
        self.assertIn("draft=false -f make_latest=true", calls)
        self.assertNotIn("PATCH", self.stage("automatic", draft | {"draft": False}, success=False))

    def test_prerelease_stays_off_latest(self):
        self.prepare("v1.0.0-rc.2")
        calls = self.stage("automatic", self.release())
        self.assertIn("draft=false -f make_latest=false", calls)


if __name__ == "__main__":
    unittest.main()
