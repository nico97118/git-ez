#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Generate the stable binary-only tap formula from verified release metadata."""
import argparse
import json
import pathlib
import re
import subprocess

p = argparse.ArgumentParser()
p.add_argument('directory', type=pathlib.Path)
p.add_argument('--output', required=True, type=pathlib.Path)
a = p.parse_args()
subprocess.run(['python3', str(pathlib.Path(__file__).with_name('verify-release.py')),
                str(a.directory), '--publication'], check=True)
metadata = json.loads((a.directory / 'provenance.json').read_text())
tag = metadata['tag']
if not re.fullmatch(r'v\d+\.\d+\.\d+', tag):
    raise SystemExit('Homebrew git-ez accepts stable releases only; prereleases use archives/native packages')
sums = dict((name, value) for value, name in
            (line.split('  ') for line in (a.directory / 'SHA256SUMS').read_text().splitlines()))
from packaging.homebrew import render
a.output.parent.mkdir(parents=True, exist_ok=True)
a.output.write_text(render(metadata, sums))
