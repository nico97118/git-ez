#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Generate the stable binary-only tap formula from verified release metadata."""
import argparse
import json
import pathlib
import subprocess

p = argparse.ArgumentParser()
p.add_argument('directory', type=pathlib.Path)
p.add_argument('--tag', help='Expected published release tag')
p.add_argument('--output', required=True, type=pathlib.Path)
a = p.parse_args()
subprocess.run(['python3', str(pathlib.Path(__file__).with_name('verify-release.py')),
                str(a.directory), '--publication'], check=True)
metadata = json.loads((a.directory / 'provenance.json').read_text())
tag = metadata['tag']
if a.tag and tag != a.tag:
    raise SystemExit('Downloaded release does not match the requested tag')
sums = dict((name, value) for value, name in
            (line.split('  ') for line in (a.directory / 'SHA256SUMS').read_text().splitlines()))
from packaging.homebrew import render
a.output.parent.mkdir(parents=True, exist_ok=True)
a.output.write_text(render(metadata, sums))
