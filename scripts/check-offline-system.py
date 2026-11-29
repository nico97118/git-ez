#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Qualify an actual offline /usr/local install in a disposable root container."""
import argparse
import json
import os
import pathlib
import platform
import subprocess
import tarfile
import tempfile
p = argparse.ArgumentParser()
p.add_argument('directory', type=pathlib.Path)
p.add_argument('--isolated', action='store_true', required=True)
a = p.parse_args()
assert os.geteuid() == 0, 'Disposable root container required'
metadata = json.loads((a.directory / 'provenance.json').read_text())
arch = {'x86_64': 'amd64', 'aarch64': 'arm64'}[platform.machine()]
name = f'git-ez_{metadata["version"]}_linux_{arch}'
assert not pathlib.Path('/usr/local/bin/git-ez').exists(), 'Prefix must be unused'
with tempfile.TemporaryDirectory() as temporary:
    root = pathlib.Path(temporary)
    with tarfile.open(a.directory / (name + '.tar.gz')) as tar:
        tar.extractall(root, filter='data')
    package = root / name
    for _ in range(2):
        subprocess.run([str(package / 'install.sh'), '--prefix', '/usr/local'], cwd='/', check=True)
        for command in (['/usr/local/bin/git-ez', '--version'], ['git', 'ez', '--version']):
            assert subprocess.check_output(command, text=True).strip() == 'git-ez ' + metadata['version']
        subprocess.run(['man', '-w', 'git-ez'], check=True)
    for _ in range(2):
        subprocess.run([str(package / 'uninstall.sh'), '--prefix', '/usr/local'], cwd='/', check=True)
    assert not pathlib.Path('/usr/local/bin/git-ez').exists()
    assert not pathlib.Path('/usr/local/share/man/man1/git-ez.1').exists()
print('Offline system-prefix installation/reinstallation/removal passed')
