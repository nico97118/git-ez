#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Create explicitly nonpublishable script fixtures for native lifecycle tests."""
import argparse
import copy
import io
import json
import pathlib
import subprocess
import tarfile

p = argparse.ArgumentParser()
p.add_argument('directory', type=pathlib.Path)
p.add_argument('--output', required=True, type=pathlib.Path)
p.add_argument('--format', choices=['linux', 'freebsd'], required=True)
p.add_argument('--arch', choices=['amd64', 'arm64'])
p.add_argument('--nfpm', default='nfpm')
a = p.parse_args()
metadata = json.loads((a.directory / 'provenance.json').read_text())
for version in ('v0.0.0-alpha.1', 'v0.0.0-alpha.2', 'v0.0.0'):
    output = a.output / version
    output.mkdir(parents=True, exist_ok=False)
    fixture = dict(metadata, version=version, tag=None, publishable=False, source_kind='scripted-package-fixture')
    (output / 'provenance.json').write_text(json.dumps(fixture))
    system = 'linux' if a.format == 'linux' else 'freebsd'
    for arch in ([a.arch] if a.arch else ['amd64', 'arm64']):
        original = f'git-ez_{metadata["version"]}_{system}_{arch}'
        prefix = f'git-ez_{version}_{system}_{arch}'
        binary = f"#!/bin/sh\nprintf '%s\\n' 'git-ez {version}'\n".encode()
        with tarfile.open(a.directory / (original + '.tar.gz')) as source, tarfile.open(output / (prefix + '.tar.gz'), 'w:gz') as tar:
            for member in source:
                data = binary if member.name == original + '/git-ez' else source.extractfile(member).read()
                renamed = copy.copy(member)
                renamed.name = prefix + member.name[len(original):]
                renamed.size = len(data)
                # PAX path/size fields override TarInfo values on read. Regenerate
                # these two fields after renaming/replacing a fixture member.
                renamed.pax_headers = {key: value for key, value in member.pax_headers.items() if key not in ('path', 'size')}
                tar.addfile(renamed, io.BytesIO(data))
    command = ['python3', str(pathlib.Path(__file__).with_name('package-native.py')), str(output), '--format', a.format, '--nfpm', a.nfpm]
    if a.arch:
        command += ['--arch', a.arch]
    subprocess.run(command, check=True)
