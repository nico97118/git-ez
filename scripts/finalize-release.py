#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Consolidate completed assets; hashes form a DAG, never a cycle."""
import argparse
import json
import pathlib
from packaging.packages import checksums, sha
p = argparse.ArgumentParser()
p.add_argument('directory', type=pathlib.Path)
a = p.parse_args()
root = a.directory
inventory = {f.name: sha(f) for f in sorted(root.iterdir())
             if f.is_file() and f.name not in ('SHA256SUMS', 'distribution-inventory.json')}
(root / 'distribution-inventory.json').write_text(json.dumps(inventory, indent=2, sort_keys=True) + '\n')
checksums(root)
