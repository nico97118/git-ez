#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Prepare a reviewed release PR on the existing Release Please branch."""
import argparse
import datetime
import json
import os
import re
import subprocess
import tempfile

import release_candidate as policy

BRANCH = policy.RELEASE_BRANCH
MANIFEST = policy.MANIFEST
NOTES = "CHANGELOG.md"
PENDING = "autorelease: pending"


def proposal(repository, base, channel, date):
    current = policy.manifest_version_at_revision(base)
    target = policy.promotion_version(current, channel)
    ready, message = policy.baseline_status(repository, current, "")
    if not ready:
        raise ValueError(message)
    if policy.git("tag", "--list", f"v{target}").strip():
        raise ValueError(f"Tag v{target} already exists")
    if channel == "stable":
        policy.check_stable_tree(current, base)
    else:
        policy.source_tag(current, base)
    return current, target, release_files(repository, base, current, target, date)


def release_files(repository, base, current, target, date):
    channel = target.split("-")[1].split(".")[0] if "-" in target else "stable"
    history = policy.git("show", f"{base}:{NOTES}")
    fallback = (f"### Changed\n\n- Promote [v{current}](https://github.com/{repository}/releases/tag/v{current}) "
                f"to {channel}.")
    notes = policy.render_changelog(history, target, repository, date, fallback=fallback)
    return {MANIFEST: json.dumps({".": target}, indent=2) + "\n", NOTES: notes}


def verify_generated_head(repository, base, head, target):
    # A lease prevents concurrent pushes. Also preserve any hand-edited notes
    # already on the branch by requiring the exact generated file contents.
    parent = policy.git("merge-base", base, head).strip()
    paths = policy.git("diff", "--no-renames", "--name-only", parent, head).splitlines()
    if set(paths) != {MANIFEST, NOTES}:
        raise ValueError("Refusing to replace changes outside the release files")
    pending = policy.manifest_version_at_revision(head)
    if pending.split("-")[0] != target.split("-")[0]:
        raise ValueError("A different release series is already pending")
    notes = policy.git("show", f"{head}:{NOTES}")
    policy.validate_changelog(notes, pending, repository)
    date = re.search(rf"^## \[{re.escape(pending)}\] - (.*)$", notes, re.M)[1]
    current = policy.manifest_version_at_revision(parent)
    expected = release_files(repository, parent, current, pending, date)
    if not all(policy.git("show", f"{head}:{path}") == text for path, text in expected.items()):
        raise ValueError("Release files contain manual edits. Review them before promotion")
    return pending


def previous_head(repository, base, target):
    """Only reuse the bot's release branch, including a retained merged head."""
    pulls = policy.release_pulls(repository)
    head = policy.git("branch", "-r", "--list", f"origin/{BRANCH}", "--format=%(objectname)").strip()
    if not pulls:
        if not head:
            return "", None
        if any(policy.bot_pr(pr, repository) and pr["merged_at"] and pr["head"]["sha"] == head
               for pr in policy.release_pulls(repository, "closed")):
            return head, None
        # A previous dispatch may have pushed successfully before PR creation failed.
        if (policy.git("log", "-1", "--format=%P", head).strip() == base
                and verify_generated_head(repository, base, head, target) == target):
            return head, None
        raise ValueError("Release branch exists without a matching merged bot PR")
    if len(pulls) != 1 or not policy.bot_pr(pulls[0], repository):
        raise ValueError("Expected one release PR owned by the GitHub Actions bot")
    pr = pulls[0]
    if not head or pr["head"]["sha"] != head or pr["base"]["sha"] != base:
        raise ValueError("Release branch or main moved. Retry the promotion")
    if not any(label["name"] == PENDING for label in pr["labels"]):
        raise ValueError("Expected a pending release PR")
    verify_generated_head(repository, base, head, target)
    return head, pr


def push_proposal(base, old, target, files):
    # Build exactly one release commit on the dispatch SHA, even if the bot
    # already proposed an increment. Never rewrite an unexpected remote head.
    with tempfile.TemporaryDirectory() as tmp:
        env = dict(os.environ, GIT_INDEX_FILE=os.path.join(tmp, "index"))
        policy.git("read-tree", base, env=env)
        for path, content in files.items():
            oid = policy.git("hash-object", "-w", "--stdin", data=content).strip()
            policy.git("update-index", "--cacheinfo", f"100644,{oid},{path}", env=env)
        tree = policy.git("write-tree", env=env).strip()
    if (old and policy.git("log", "-1", "--format=%P", old).strip() == base
            and policy.git("rev-parse", f"{old}^{{tree}}").strip() == tree):
        return
    commit = policy.git("-c", f"user.name={policy.BOT}",
                        "-c", "user.email=41898282+github-actions[bot]@users.noreply.github.com",
                        "commit-tree", tree, "-p", base, "-m", f"chore(main): release {target}").strip()
    ref = f"refs/heads/{BRANCH}"
    policy.git("-c", "credential.helper=!gh auth git-credential", "push", "--quiet",
               f"--force-with-lease={ref}:{old}", "origin", f"{commit}:{ref}")


def promote(repository, base, channel, date):
    if policy.git("rev-parse", "HEAD").strip() != base or policy.git("status", "--porcelain").strip():
        raise ValueError("Expected a clean checkout at the dispatch SHA")
    current, target, files = proposal(repository, base, channel, date)
    old, pr = previous_head(repository, base, target)
    if policy.git("ls-remote", "origin", "refs/heads/main").split() != [base, "refs/heads/main"]:
        raise ValueError("Main moved. Retry the promotion")
    push_proposal(base, old, target, files)
    return submit_pr(repository, base, current, target, pr)


def submit_pr(repository, base, current, target, pr):
    title = f"chore(main): release {target}"
    body = (f"{policy.PROMOTION_MARKER}\nPromote v{current} to **v{target}** from `{base}`.\n\n"
            f"[Review changes since v{current}](https://github.com/{repository}/compare/v{current}...{base}). "
            "Review the dated changelog and manifest before merging. "
            "The normal release qualification and publication rules apply.")
    if pr:
        subprocess.run(["gh", "pr", "edit", str(pr["number"]), "--repo", repository,
                        "--title", title, "--body", body], check=True)
        return pr["html_url"]
    return subprocess.check_output([
        "gh", "pr", "create", "--repo", repository, "--base", "main", "--head", BRANCH,
        "--title", title, "--body", body, "--label", PENDING,
    ], text=True).strip()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("channel", choices=("beta", "rc", "stable"))
    args = parser.parse_args()
    if os.environ.get("GITHUB_REF") != "refs/heads/main":
        raise SystemExit("Select main for promotion")
    try:
        url = promote(os.environ["GITHUB_REPOSITORY"], os.environ["GITHUB_SHA"], args.channel,
                      datetime.datetime.now(datetime.timezone.utc).date())
    except (ValueError, subprocess.CalledProcessError) as error:
        raise SystemExit(str(error)) from error
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as summary:
        print(f"Review the {args.channel} promotion at {url}", file=summary)
