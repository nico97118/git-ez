#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Propose the qualified formula from a clean checkout of the tap."""
import os
from pathlib import Path
import re
import subprocess
import sys

from packaging.version import is_release_tag, parse


def git(*args):
    return subprocess.check_output(["git", *args], text=True)


tag = os.environ["RELEASE_TAG"]
formula = Path(sys.argv[1]).read_text()
if not is_release_tag(tag, stable_only=True) or f'  version "{tag[1:]}"' not in formula.splitlines():
    raise SystemExit("Expected a matching stable formula")

path = Path("Formula/git-ez.rb")
if path.is_symlink() or path.parent.is_symlink():
    raise SystemExit("Expected a regular formula path")
if path.exists():
    current = path.read_text()
    if current == formula:
        raise SystemExit(0)
    version = re.search(r'^  version "(\d+\.\d+\.\d+)"$', current, re.M)
    if not version or parse(version[1]) > parse(tag[1:]):
        raise SystemExit("Cannot replace a newer or unrecognized formula")

base = git("branch", "--show-current").strip()
branch = f"git-ez-{tag}"
title = f"chore: update git-ez to {tag}"
if git("branch", "--remotes", "--list", f"origin/{branch}"):
    # A previous run may have pushed successfully before PR creation failed.
    if git("show", f"origin/{branch}:{path}") != formula:
        raise SystemExit("Review the existing tap branch before retrying")
else:
    git("switch", "-c", branch)
    path.parent.mkdir(exist_ok=True)
    path.write_text(formula)
    git("add", str(path))
    git("-c", "user.name=github-actions[bot]", "-c", "user.email=41898282+github-actions[bot]@users.noreply.github.com",
        "commit", "-m", title)
    git("push", "origin", branch)

pr = ["--base", base, "--head", branch]
url = subprocess.check_output(["gh", "pr", "list", *pr, "--json", "url", "--jq", ".[0].url // empty"], text=True)
if url.strip():
    print(url.strip())
else:
    subprocess.run(["gh", "pr", "create", *pr, "--title", title,
                    "--body", "Install the verified stable archives. Review the tap checks before merging."], check=True)
