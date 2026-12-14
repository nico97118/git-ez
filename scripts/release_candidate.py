#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Validate the release version, source commit, and merged Release Please PR."""

import argparse
import base64
import datetime
import json
import os
import pathlib
import re
import subprocess

ROOT = pathlib.Path(__file__).resolve().parents[1]
MANIFEST = "cmd/git-ez/release-version.json"
BOT = "github-actions[bot]"
PROMOTION_MARKER = "<!-- git-ez:promotion -->"
RELEASE_BRANCH = "release-please--branches--main"
SHA = re.compile(r"[0-9a-f]{40}")
NUMBER = r"(?:0|[1-9][0-9]*)"
IDENTIFIER = rf"(?:{NUMBER}|[0-9]*[A-Za-z-][0-9A-Za-z-]*)"
VERSION = re.compile(rf"{NUMBER}\.{NUMBER}\.{NUMBER}(?:-{IDENTIFIER}(?:\.{IDENTIFIER})*)?")


def git(*args, env=None, data=None):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True, env=env, input=data)


def gh_pages(endpoint):
    data = subprocess.check_output(["gh", "api", "--paginate", "--slurp", endpoint], text=True)
    return json.loads(data)


def bot_pr(pr, repository):
    return (
        pr["base"]["ref"] == "main"
        and pr["base"]["repo"]["full_name"] == repository
        and pr["head"]["ref"] == RELEASE_BRANCH
        and (pr["head"]["repo"] or {}).get("full_name") == repository
        and pr["user"]["login"] == BOT
    )


def release_pr(pr, repository, sha):
    return (
        bot_pr(pr, repository)
        and pr["merged_at"] is not None
        and pr["merge_commit_sha"] == sha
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


def render_changelog(text, version, repository, date, *, fallback=""):
    match = re.search(r"^## \[Unreleased\]\n(.*?)(?=^## \[)", text, re.M | re.S)
    if not match:
        raise ValueError("Expected an Unreleased section before the released history")
    if re.search(rf"^## \[{re.escape(version)}\]", text, re.M):
        raise ValueError("Release section already exists")
    notes = match[1].strip() or fallback
    section = f"## [Unreleased]\n\n## [{version}] - {date}\n\n"
    if notes:
        section += notes + "\n\n"
    updated = text[:match.start()] + section + text[match.end():]
    root = f"https://github.com/{repository}"
    updated, count = re.subn(r"^\[Unreleased\]: .*$",
                             f"[Unreleased]: {root}/compare/v{version}...main\n"
                             f"[{version}]: {root}/releases/tag/v{version}", updated, flags=re.M)
    if count != 1:
        raise ValueError("Expected one Unreleased link")
    validate_changelog(updated, version, repository)
    return updated


def read_remote_file(repository, path, sha):
    if not SHA.fullmatch(sha):
        raise ValueError("Expected a complete source SHA")
    return subprocess.check_output(
        ["gh", "api", "-H", "Accept: application/vnd.github.raw+json",
         f"repos/{repository}/contents/{path}?ref={sha}"], text=True,
    )


def release_pulls(repository, state="open"):
    owner = repository.split("/")[0]
    pages = gh_pages(f"repos/{repository}/pulls?state={state}&base=main&head={owner}:{RELEASE_BRANCH}")
    return [pr for page in pages for pr in page]


def promotion_pending(repository):
    return any(bot_pr(pr, repository) and PROMOTION_MARKER in (pr["body"] or "")
               for pr in release_pulls(repository))


def update_release_pr(repository):
    repo = f"repos/{repository}"
    matches = [
        pr for pr in release_pulls(repository)
        if bot_pr(pr, repository)
        and any(label["name"] == "autorelease: pending" for label in pr["labels"])
    ]
    if not matches:
        return
    if len(matches) != 1:
        raise ValueError("Expected at most one open Release Please PR")
    pr = matches[0]
    head = pr["head"]["sha"]
    base = pr["base"]["sha"]
    version = manifest_version(read_remote_file(repository, MANIFEST, head))
    original = read_remote_file(repository, "CHANGELOG.md", base)
    current = read_remote_file(repository, "CHANGELOG.md", head)
    published = re.search(rf"^## \[{re.escape(version)}\] - (\d{{4}}-\d{{2}}-\d{{2}})$", current, re.M)
    date = published[1] if published else datetime.datetime.now(datetime.timezone.utc).date().isoformat()
    rendered = render_changelog(original, version, repository, date)
    if current == rendered:
        return
    status = subprocess.check_output(
        ["gh", "api", f"{repo}/compare/{base}...{head}", "--jq", ".status"], text=True,
    ).strip()
    if status != "ahead":
        raise ValueError("Release branch must include the current base before updating the changelog")
    payload = {
        "query": "mutation($input: CreateCommitOnBranchInput!) { createCommitOnBranch(input: $input) { commit { oid } } }",
        "variables": {"input": {
            "branch": {"repositoryNameWithOwner": repository, "branchName": RELEASE_BRANCH},
            "expectedHeadOid": head,
            "message": {"headline": f"docs: prepare the changelog for v{version}"},
            "fileChanges": {"additions": [{
                "path": "CHANGELOG.md",
                "contents": base64.b64encode(rendered.encode()).decode(),
            }]},
        }},
    }
    subprocess.run(["gh", "api", "graphql", "--input", "-"], input=json.dumps(payload), text=True, check=True)


def manifest_version(text):
    manifest = json.loads(text)
    if set(manifest) != {"."} or not isinstance(manifest["."], str) or not VERSION.fullmatch(manifest["."]):
        raise ValueError("Expected one canonical SemVer release version")
    return manifest["."]


def baseline_status(repository, version, published_tag):
    tag = f"v{version}"
    if published_tag and published_tag != tag:
        return False, f"Ignoring a publication unrelated to the current manifest ({tag})."
    pages = gh_pages(f"repos/{repository}/releases")
    if any(release["tag_name"] == tag and not release["draft"] and release["published_at"]
           for page in pages for release in page):
        return True, f"Published {tag} found. Checking for changes to release."
    return False, f"Release Please paused until {tag} is published."


def promotion_version(current, channel):
    match = re.fullmatch(r"([0-9]+\.[0-9]+\.[0-9]+)-(alpha|beta|rc)\.[1-9][0-9]*", current)
    if not match or not VERSION.fullmatch(current):
        raise ValueError("Expected a published alpha.N, beta.N or rc.N version")
    base, source = match.groups()
    expected = {"alpha": "beta", "beta": "rc", "rc": "stable"}[source]
    if channel != expected:
        raise ValueError(f"Only {expected} can follow {current}")
    return base if channel == "stable" else f"{base}-{channel}.1"


def source_tag(current, revision):
    tag = f"refs/tags/v{current}"
    if git("merge-base", tag, revision).strip() != git("rev-parse", f"{tag}^{{commit}}").strip():
        raise ValueError("The published tag must be an ancestor of the release")
    return tag


def check_stable_tree(current, revision):
    # Recheck at qualification time in case main changed after the PR was opened.
    tag = source_tag(current, revision)
    if git("diff", "--name-only", "--no-renames", tag, revision, "--",
           f":(exclude){MANIFEST}", ":(exclude)CHANGELOG.md"):
        raise ValueError("Changes since the published RC require another RC before stable")


def manifest_version_at_revision(revision):
    # Reject ambiguous trees even when the stale file predates the release PR.
    paths = git("ls-tree", "-r", "--name-only", revision, "--", MANIFEST, ".release-please-manifest.json").splitlines()
    if paths != [MANIFEST]:
        raise ValueError("Expected only the canonical release manifest at the selected revision")
    return manifest_version(git("show", f"{revision}:{MANIFEST}"))


def check_stable_transition(version, base, revision):
    if "-" in version:
        return
    previous = manifest_version_at_revision(base)
    if "-rc." in previous:
        if promotion_version(previous, "stable") != version:
            raise ValueError("Stable version must match the published RC")
        check_stable_tree(previous, revision)


def merged_release_pr(sha, repository):
    repo = f"repos/{repository}"
    records = gh_pages(f"{repo}/commits/{sha}/pulls")
    matches = [pr for page in records for pr in page if release_pr(pr, repository, sha)]
    if not matches:
        return None
    if len(matches) != 1:
        raise ValueError("Expected exactly one merged Release Please PR")
    return matches[0]["number"]


def smoke_succeeded(sha, repository):
    # Main CI now includes release jobs. Recovery must still be possible if
    # a later packaging or publication job failed after the smoke test.
    actions = f"repos/{repository}/actions"
    runs = gh_pages(f"{actions}/workflows/main-ci.yml/runs?head_sha={sha}&event=push&branch=main")
    for page in runs:
        for run in page["workflow_runs"]:
            if run["head_sha"] != sha or run["head_repository"]["full_name"] != repository:
                continue
            jobs = gh_pages(f"{actions}/runs/{run['id']}/jobs")
            if any(job["name"] == "Landed commit smoke" and job["conclusion"] == "success"
                   for batch in jobs for job in batch["jobs"]):
                return True
    return False


def find_candidate(sha, repository):
    if not SHA.fullmatch(sha):
        raise ValueError("Use a full source SHA")
    if subprocess.run(["git", "merge-base", "--is-ancestor", sha, "origin/main"], cwd=ROOT, check=False).returncode:
        raise ValueError("Release source must be on main")
    repo = f"repos/{repository}"
    number = merged_release_pr(sha, repository)
    if number is None:
        return None
    files = {f["filename"] for page in gh_pages(f"{repo}/pulls/{number}/files") for f in page}
    if files != {MANIFEST, "CHANGELOG.md"}:
        raise ValueError("The release PR must change only the manifest and curated changelog")
    if not smoke_succeeded(sha, repository):
        raise ValueError("Main CI smoke test has not succeeded for this source SHA")
    version = manifest_version_at_revision(sha)
    check_stable_transition(version, f"{sha}^", sha)
    validate_changelog(git("show", f"{sha}:CHANGELOG.md"), version, repository)
    return number, f"v{version}"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--sha")
    parser.add_argument("--probe", metavar="SHA", help="Identify a merged bot PR before qualification")
    parser.add_argument("--check-baseline", metavar="PUBLISHED_TAG", help="Pass an empty tag for push or dispatch")
    parser.add_argument("--check-changelog", action="store_true")
    parser.add_argument("--base", help="Base SHA for the release PR check")
    parser.add_argument("--prepare-changelog", metavar="YYYY-MM-DD")
    parser.add_argument("--update-release-pr", action="store_true")
    args = parser.parse_args()
    repository = os.environ.get("GITHUB_REPOSITORY", "nico97118/git-ez")
    if args.check_baseline is not None:
        version = manifest_version(pathlib.Path(MANIFEST).read_text())
        ready, message = baseline_status(repository, version, args.check_baseline)
        if ready and promotion_pending(repository):
            ready, message = False, "A promotion PR is under review. Keeping its selected channel."
        with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as summary:
            print(message, file=summary)
        print(f"ready={str(ready).lower()}")
    elif args.probe:
        if not SHA.fullmatch(args.probe):
            raise ValueError("Use a full source SHA")
        print(merged_release_pr(args.probe, repository) or "")
    elif args.update_release_pr:
        update_release_pr(repository)
    elif args.prepare_changelog:
        date = datetime.date.fromisoformat(args.prepare_changelog)
        version = manifest_version(pathlib.Path(MANIFEST).read_text())
        path = pathlib.Path("CHANGELOG.md")
        path.write_text(render_changelog(path.read_text(), version, repository, date))
    elif args.check_changelog:
        version = manifest_version(pathlib.Path(MANIFEST).read_text())
        validate_changelog(pathlib.Path("CHANGELOG.md").read_text(), version, repository)
        if args.base:
            if not SHA.fullmatch(args.base):
                raise ValueError("Expected the full PR base SHA")
            check_stable_transition(version, args.base, "HEAD")
    else:
        candidate = find_candidate(args.sha or "", repository)
        if candidate:
            number, tag = candidate
            print(f"pr={number}\ntag={tag}")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, subprocess.CalledProcessError) as error:
        raise SystemExit(str(error)) from error
