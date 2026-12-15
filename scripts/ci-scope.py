#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

"""Print true only for documentation or a Release Please metadata update."""

import subprocess
import sys
from pathlib import PurePosixPath

ROOT_PROSE = {"AGENTS.md", "CHANGELOG.md", "CONTRIBUTING.md", "README.md", "SECURITY.md"}
PACKAGED_PROSE = {"README.md", "SECURITY.md", "docs/installation.md"}
SITE_FILES = {
    "docs/.nojekyll",
    "docs/app.js",
    "docs/assets/casts.js",
    "docs/assets/favicon.svg",
    "docs/assets/terminal-player.js",
    "docs/index.html",
    "docs/presentation/app.js",
    "docs/presentation/index.html",
    "docs/presentation/styles.css",
    "docs/styles.css",
}


def documentation_change(metadata: bytes, path: str) -> bool:
    old_mode, new_mode, _, _, status = metadata.removeprefix(b":").split()
    if {old_mode, new_mode} - {b"000000", b"100644"} or status not in {b"A", b"D", b"M"}:
        return False
    if path in SITE_FILES or path in PACKAGED_PROSE:
        return status == b"M"
    return path in ROOT_PROSE or (
        path.startswith("docs/") and PurePosixPath(path).suffix == ".md"
    )


def main(base: str, head: str, release_pr: str = "false") -> None:
    raw = subprocess.check_output(
        ["git", "diff", "--raw", "-z", "--no-renames", f"{base}...{head}", "--"]
    )
    fields = raw.split(b"\0")[:-1]
    if release_pr == "true":
        paths = {b"CHANGELOG.md", b"cmd/git-ez/release-version.json"}
        modified = all(m.startswith(b":100644 100644 ") and m.endswith(b" M") for m in fields[::2])
        print(str(modified and set(fields[1::2]) == paths).lower())
        return
    result = bool(fields) and all(
        documentation_change(metadata, path.decode("utf-8", errors="surrogateescape"))
        for metadata, path in zip(fields[::2], fields[1::2], strict=True)
    )
    print(str(result).lower())


if __name__ == "__main__":
    main(*sys.argv[1:])
