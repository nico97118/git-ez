#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Exercise native upgrades/downgrades using script fixtures, never LLMs."""
import argparse
import os
import pathlib
import platform
import subprocess
from packaging.packages import filename, native_freebsd_major

p = argparse.ArgumentParser()
p.add_argument('fixtures', type=pathlib.Path)
p.add_argument('--format', choices=['deb', 'rpm', 'pkg'], required=True)
p.add_argument('--isolated', action='store_true', required=True)
a = p.parse_args()
assert os.geteuid() == 0, 'Disposable root container/VM required'
major = native_freebsd_major() if a.format == 'pkg' else None
arch = {'x86_64': 'amd64', 'amd64': 'amd64', 'aarch64': 'arm64', 'arm64': 'arm64'}[platform.machine()]
prefix = '/usr/local' if a.format == 'pkg' else '/usr'
for index, tag in enumerate(('v0.0.0-alpha.1', 'v0.0.0-alpha.2', 'v0.0.0', 'v0.0.0-alpha.1', 'v0.0.0-alpha.1')):
    file = (a.fixtures / tag / filename(a.format, tag, arch, major)).resolve()
    if a.format == 'deb':
        command = ['apt-get', 'install', '-y', '--allow-downgrades', '--reinstall', str(file)]
    elif a.format == 'rpm':
        operation = 'install' if index == 0 else 'downgrade' if index == 3 else 'reinstall' if index == 4 else 'upgrade'
        command = ['dnf', operation, '-y', str(file)]
    else:
        # -f permits replacing an installed version. It does not override ABI;
        # confirm the package ABI against the running kernel before invoking pkg.
        import json
        manifest = json.loads(subprocess.check_output(['pkg', 'info', '-F', str(file), '--raw', '--raw-format', 'json'], text=True))
        expected = subprocess.check_output(['pkg', 'config', 'ABI'], text=True).strip()
        assert manifest['abi'] == expected, (manifest['abi'], expected)
        command = ['pkg', 'add', '-f', str(file)]
    subprocess.run(command, check=True)
    assert subprocess.check_output([prefix + '/bin/git-ez', '--version'], text=True).strip() == 'git-ez ' + tag
remove = {'deb': ['apt-get', 'remove', '-y', 'git-ez'], 'rpm': ['dnf', 'remove', '-y', 'git-ez'], 'pkg': ['pkg', 'delete', '-y', 'git-ez']}[a.format]
subprocess.run(remove, check=True)
assert not pathlib.Path(prefix + '/bin/git-ez').exists()
assert not pathlib.Path(prefix + '/share/man/man1/git-ez.1').exists()
print('Native scripted package install/upgrade/stable/downgrade/reinstall/remove passed')
