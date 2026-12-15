#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Verify native Release Please notes and append the required source notice once."""

from pathlib import Path
import re
import sys


def release_notes(text, version):
    """Select the newest release only, including its native comparison link."""
    sections = re.split(r"^## ", text, maxsplit=2, flags=re.M)
    if len(sections) > 1:
        heading, _, body = sections[1].strip().partition("\n")
        if body.strip() and heading.startswith(f"[{version}](") and f"...v{version})" in heading:
            return "## " + sections[1].strip()
    raise ValueError(f"Expected nonempty release notes for {version} at the top of CHANGELOG.md")


if __name__ == "__main__":
    tag = sys.argv[1]
    try:
        reviewed = release_notes(sys.stdin.read(), tag.removeprefix("v"))
    except ValueError as error:
        raise SystemExit(str(error)) from error
    complete = (
        f"{reviewed}\n\n"
        "Complete Corresponding Source (GPL-3.0-only section 6(d)): "
        f"`git-ez_{tag}_source.tar.gz` in this same release, at no additional charge alongside all binary formats. "
        "`source.txt` and `build.json` identify its checksum. LICENSE, NOTICE and third_party preserve project attribution and dependency terms."
    )

    if Path(sys.argv[2]).read_text().strip() not in (reviewed, complete):
        raise SystemExit("Release Please notes differ from the reviewed changelog")
    sys.stdout.write(complete)
