#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Use the exact versioned changelog entry for English GitHub release notes."""
import argparse
import pathlib
import re
import subprocess
p = argparse.ArgumentParser()
p.add_argument('--tag', required=True)
p.add_argument('--revision', help='Read CHANGELOG.md from this full commit SHA')
p.add_argument('--output', required=True, type=pathlib.Path)
a = p.parse_args()
if not re.fullmatch(r'v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?', a.tag):
    raise SystemExit('Exact release tag required')
root = pathlib.Path(__file__).resolve().parents[1]
if a.revision:
    if not re.fullmatch(r'[0-9a-f]{40}', a.revision):
        p.error('--revision requires a full commit SHA')
    text = subprocess.check_output(['git', 'show', a.revision + ':CHANGELOG.md'], cwd=root, text=True)
else:
    text = (root / 'CHANGELOG.md').read_text()
match = re.search(r'^## \[' + re.escape(a.tag[1:]) + r'\] - \d{4}-\d{2}-\d{2}\n(.*?)(?=^## |^\[Unreleased\]:|\Z)', text, re.M | re.S)
if not match:
    raise SystemExit('Move the applicable Unreleased entries to the exact dated release section first')
a.output.write_text(match[1].strip() + '\n\nComplete Corresponding Source (GPL-3.0-only section 6(d)): '
                    + f'`git-ez_{a.tag}_source.tar.gz` in this same release, at no additional charge alongside all binary formats. '
                    + '`source.txt` and `build.json` identify its checksum; LICENSE, NOTICE and third_party preserve project and Python reference attribution and dependency terms.\n')
