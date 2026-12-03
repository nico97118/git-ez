#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Validate the release version, source commit, and merged Release Please PR."""

import argparse
import datetime
import json
import os
import pathlib
import re
import subprocess

SHA = re.compile(r"[0-9a-f]{40}")
NUMBER = r"(?:0|[1-9][0-9]*)"
IDENTIFIER = rf"(?:{NUMBER}|[0-9]*[A-Za-z-][0-9A-Za-z-]*)"
VERSION = re.compile(rf"{NUMBER}\.{NUMBER}\.{NUMBER}(?:-{IDENTIFIER}(?:\.{IDENTIFIER})*)?")


def git(*args):
    return subprocess.check_output(["git", *args], text=True)


def gh_pages(endpoint):
    data = subprocess.check_output(["gh", "api", "--paginate", "--slurp", endpoint], text=True)
    return json.loads(data)


def release_pr(pr, repository, sha, actor):
    return (
        pr["merged_at"] is not None
        and pr["merge_commit_sha"] == sha
        and pr["base"]["ref"] == "main"
        and pr["base"]["repo"]["full_name"] == repository
        and pr["head"]["ref"] == "release-please--branches--main"
        and (pr["head"]["repo"] or {}).get("full_name") == repository
        and pr["user"]["login"] == actor
        and any(label["name"] in ("autorelease: pending", "autorelease: tagged") for label in pr["labels"])
    )


def validate_changelog(text, version, repository):
    heading = re.search(rf"^## \[{re.escape(version)}\] - (\d{{4}}-\d{{2}}-\d{{2}})$", text, re.M)
    if not heading:
        raise ValueError(f"Expected a dated changelog section for {version}")
    datetime.date.fromisoformat(heading[1])
    if not re.search(rf"^## \[Unreleased\]\n\s*## \[{re.escape(version)}\] - ", text, re.M):
        raise ValueError("Move the curated Unreleased entries into the new release section")
    release = f"https://github.com/{repository}/releases/tag/v{version}"
    compare = f"https://github.com/{repository}/compare/v{version}...main"
    if f"[{version}]: {release}" not in text.splitlines() or f"[Unreleased]: {compare}" not in text.splitlines():
        raise ValueError("Update the changelog release and comparison links")


def prepare_changelog(path, version, repository, date):
    text = path.read_text()
    match = re.search(r"^## \[Unreleased\]\n(.*?)(?=^## \[)", text, re.M | re.S)
    if not match or not match[1].strip():
        raise ValueError("Unreleased must contain curated notes")
    if re.search(rf"^## \[{re.escape(version)}\]", text, re.M):
        raise ValueError("Release section already exists")
    updated = (text[:match.start()] + f"## [Unreleased]\n\n## [{version}] - {date}\n"
               + match[1] + text[match.end():])
    root = f"https://github.com/{repository}"
    updated, count = re.subn(r"^\[Unreleased\]: .*$",
                             f"[Unreleased]: {root}/compare/v{version}...main\n"
                             f"[{version}]: {root}/releases/tag/v{version}", updated, flags=re.M)
    if count != 1:
        raise ValueError("Expected one Unreleased link")
    validate_changelog(updated, version, repository)
    path.write_text(updated)


def manifest_version(text):
    manifest = json.loads(text)
    if set(manifest) != {"."} or not isinstance(manifest["."], str) or not VERSION.fullmatch(manifest["."]):
        raise ValueError("Expected one canonical SemVer release version")
    return manifest["."]


def find_candidate(sha, repository, actor):
    if not SHA.fullmatch(sha) or not actor:
        raise ValueError("Set the release actor and use a full source SHA")
    if subprocess.run(["git", "merge-base", "--is-ancestor", sha, "origin/main"], check=False).returncode:
        raise ValueError("Release source must be on main")
    repo = f"repos/{repository}"
    records = gh_pages(f"{repo}/commits/{sha}/pulls")
    matches = [pr for page in records for pr in page if release_pr(pr, repository, sha, actor)]
    if not matches:
        return None
    if len(matches) != 1:
        raise ValueError("Expected exactly one merged Release Please PR")
    number = matches[0]["number"]
    files = {f["filename"] for page in gh_pages(f"{repo}/pulls/{number}/files") for f in page}
    required = {".release-please-manifest.json", "CHANGELOG.md"}
    if files != required:
        raise ValueError("The release PR must change only the manifest and curated changelog")
    runs = gh_pages(f"{repo}/actions/workflows/main-ci.yml/runs?head_sha={sha}&event=push&branch=main&status=success")
    if not any(run["head_sha"] == sha and run["conclusion"] == "success"
               and run["head_repository"]["full_name"] == repository
               for page in runs for run in page["workflow_runs"]):
        raise ValueError("Main CI has not succeeded for this source SHA")
    version = manifest_version(git("show", f"{sha}:.release-please-manifest.json"))
    validate_changelog(git("show", f"{sha}:CHANGELOG.md"), version, repository)
    return number, f"v{version}"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--sha")
    parser.add_argument("--check-changelog", action="store_true")
    parser.add_argument("--prepare-changelog", metavar="YYYY-MM-DD")
    args = parser.parse_args()
    repository = os.environ.get("GITHUB_REPOSITORY", "nico97118/git-ez")
    if args.prepare_changelog:
        date = datetime.date.fromisoformat(args.prepare_changelog)
        version = manifest_version(pathlib.Path(".release-please-manifest.json").read_text())
        prepare_changelog(pathlib.Path("CHANGELOG.md"), version, repository, date)
    elif args.check_changelog:
        version = manifest_version(pathlib.Path(".release-please-manifest.json").read_text())
        validate_changelog(pathlib.Path("CHANGELOG.md").read_text(), version, repository)
    else:
        candidate = find_candidate(args.sha or "", repository, os.environ.get("RELEASE_ACTOR", ""))
        if candidate:
            number, tag = candidate
            print(f"pr={number}\ntag={tag}")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, subprocess.CalledProcessError) as error:
        raise SystemExit(str(error)) from error
