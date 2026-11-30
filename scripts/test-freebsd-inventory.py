#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Test four-ABI inventory rules with synthetic tar payloads, never native pkg claims."""
import argparse
import io
import json
import os
import pathlib
import subprocess
import tarfile
import tempfile
from packaging.packages import FREEBSD_MAJORS, filename, versions

p = argparse.ArgumentParser()
p.add_argument('directory', type=pathlib.Path)
a = p.parse_args()
assets = a.directory.resolve()
metadata = json.loads((assets / 'provenance.json').read_text())
scripts = pathlib.Path(__file__).parent
with tempfile.TemporaryDirectory(prefix='git-ez-abi-fixture-') as temporary:
    root = pathlib.Path(temporary)
    for file in assets.iterdir():
        if file.suffix != '.pkg' and file.name not in ('SHA256SUMS', 'distribution-inventory.json'):
            os.link(file, root / file.name)  # Immutable inputs; only synthetic pkg files are rewritten.
    def package(major, arch, wrong_abi=False, wrong_binary=False):
        path = root / filename('pkg', metadata['version'], arch, major)
        manifest = {'name': 'git-ez', 'version': versions(metadata['version'])['pkg'],
                    'abi': f'FreeBSD:{major if not wrong_abi else 13}:' + ('amd64' if arch == 'amd64' else 'aarch64')}
        name = f'git-ez_{metadata["version"]}_freebsd_{arch}'
        with tarfile.open(assets / (name + '.tar.gz')) as source, tarfile.open(path, 'w:gz') as tar:
            for special in ('+MANIFEST', '+COMPACT_MANIFEST'):
                data = json.dumps(manifest).encode()
                info = tarfile.TarInfo(special); info.size = len(data); info.mode = 0o644
                tar.addfile(info, io.BytesIO(data))
            for member in source:
                relative = member.name[len(name) + 1:]
                if relative in ('install.sh', 'uninstall.sh'):
                    continue
                dest = 'usr/local/' + ('bin/git-ez' if relative == 'git-ez' else 'share/doc/git-ez/' + relative)
                data = source.extractfile(member).read()
                if wrong_binary and relative == 'git-ez':
                    data = b'wrong binary'
                for destination in ([dest, 'usr/local/share/man/man1/git-ez.1'] if relative == 'docs/man/git-ez.1' else [dest]):
                    info = tarfile.TarInfo(destination); info.size = len(data); info.mode = member.mode
                    tar.addfile(info, io.BytesIO(data))
    def verify(diagnostic=None):
        subprocess.run(['python3', str(scripts / 'finalize-release.py'), str(root)], check=True)
        result = subprocess.run(['python3', str(scripts / 'verify-release.py'), str(root)], capture_output=True, text=True)
        if diagnostic:
            assert result.returncode and diagnostic in result.stderr, (result.stdout, result.stderr)
        else:
            assert result.returncode == 0, result.stderr
    for major in FREEBSD_MAJORS:
        for arch in ('amd64', 'arm64'):
            package(major, arch)
    verify()
    package(14, 'amd64', wrong_abi=True); verify('Wrong FreeBSD ABI')
    package(14, 'amd64', wrong_binary=True); verify('Native binary differs from tarball')
    (root / filename('pkg', metadata['version'], 'amd64', 14)).unlink()
    verify('Incomplete native package inventory')
print('Synthetic four-ABI inventory accepted; wrong ABI/binary and missing package refused (no native pkg execution)')
