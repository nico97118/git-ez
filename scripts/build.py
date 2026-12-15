#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only
"""Compile all production packages and the CLI for every supported target."""
import argparse
import os
from pathlib import Path
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--go', default='go')
parser.add_argument('--output', type=Path, required=True)
parser.add_argument('--version', default='0.1.0-dev')
args = parser.parse_args()
args.output.mkdir(parents=True, exist_ok=True)

env = dict(os.environ, CGO_ENABLED='0', GOTOOLCHAIN='local', GOAMD64='v1', GOARM64='v8.0',
           GOEXPERIMENT='', GOFLAGS='')
build = [args.go, 'build', '-buildvcs=false']
for system in ('linux', 'freebsd', 'darwin'):
    for arch in ('amd64', 'arm64'):
        print(f'Building {system}/{arch}', flush=True)
        env.update(GOOS=system, GOARCH=arch)
        subprocess.run([*build, './...'], env=env, check=True)
        binary = args.output / f'git-ez-{system}-{arch}'
        subprocess.run([*build, '-trimpath', '-ldflags', f'-s -w -buildid= -X main.version={args.version}',
                        '-o', binary, './cmd/git-ez'], env=env, check=True)
