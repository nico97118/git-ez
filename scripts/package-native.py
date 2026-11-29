#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Package existing release tarballs using nFPM or native FreeBSD pkg create."""
import argparse
import datetime
import json
import os
import pathlib
import platform
import re
import shutil
import subprocess
import tarfile
import tempfile
from packaging.packages import NFPM_VERSION, FREEBSD_MAJOR, filename, versions, checksums, sha

p = argparse.ArgumentParser()
p.add_argument('directory', type=pathlib.Path)
p.add_argument('--format', choices=['linux', 'freebsd'], required=True)
p.add_argument('--arch', choices=['amd64', 'arm64'])
p.add_argument('--nfpm', default='nfpm')
a = p.parse_args()
assets = a.directory.resolve()
metadata = json.loads((assets / 'provenance.json').read_text())
tag = metadata['version']
v = versions(tag)
if a.format == 'linux':
    tool = subprocess.check_output([a.nfpm, '--version'], text=True)
    if not re.search(r'\b' + re.escape(NFPM_VERSION) + r'\b', tool):
        build = subprocess.check_output(['go', 'version', '-m', shutil.which(a.nfpm) or a.nfpm], text=True)
        if '\tmod\tgithub.com/goreleaser/nfpm/v2\tv' + NFPM_VERSION + '\t' not in build:
            raise SystemExit('Use pinned nFPM ' + NFPM_VERSION)
else:
    if platform.system() != 'FreeBSD' or int(platform.release().split('.')[0]) != FREEBSD_MAJOR:
        raise SystemExit(f'Use a native FreeBSD {FREEBSD_MAJOR} packaging host (no ABI override)')
    if not a.arch:
        raise SystemExit('Select the native --arch')
    native = {'amd64': 'amd64', 'arm64': 'arm64', 'aarch64': 'arm64'}[platform.machine()]
    if native != a.arch:
        raise SystemExit('Package on the matching native architecture')
for arch in ([a.arch] if a.arch else ['amd64', 'arm64']):
    system = 'linux' if a.format == 'linux' else 'freebsd'
    name = f'git-ez_{tag}_{system}_{arch}'
    with tempfile.TemporaryDirectory(prefix='git-ez-native-') as temporary:
        root = pathlib.Path(temporary)
        with tarfile.open(assets / (name + '.tar.gz')) as tar:
            names = set()
            for member in tar:
                path = pathlib.PurePosixPath(member.name)
                if not member.isfile() or path.is_absolute() or '..' in path.parts or not member.name.startswith(name + '/') or member.name in names:
                    raise SystemExit('Unsafe native package input archive')
                names.add(member.name)
            tar.extractall(root, filter='data')
        source = root / name
        prefix = '/usr' if system == 'linux' else '/usr/local'
        files = {prefix + '/bin/git-ez': source / 'git-ez',
                 prefix + '/share/man/man1/git-ez.1': source / 'docs/man/git-ez.1'}
        for path in sorted(source.rglob('*')):
            if path.is_file() and path.name not in ('git-ez', 'install.sh', 'uninstall.sh'):
                dest = prefix + '/share/doc/git-ez/' + str(path.relative_to(source))
                if system == 'linux' and path.name == 'LICENSE' and path.parent == source:
                    dest = '/usr/share/doc/git-ez/copyright'
                files[dest] = path
        if system == 'linux':
            for kind in ('deb', 'rpm'):
                kind_files = {('/usr/share/licenses/git-ez/LICENSE' if kind == 'rpm' and dest == '/usr/share/doc/git-ez/copyright' else dest): path for dest, path in files.items()}
                config = json.loads((pathlib.Path(__file__).parent / 'packaging/nfpm.json').read_text())
                config.update(arch=arch, version=v[kind],
                              depends=['git (>= 2.38)'] if kind == 'deb' else ['git >= 2.38'],
                              contents=[{'src': str(path), 'dst': dest,
                                         'type': ('license' if dest == '/usr/share/licenses/git-ez/LICENSE' else 'doc' if kind == 'rpm' and '/share/doc/' in dest else ''),
                                         'file_info': {'mode': 0o755 if dest.endswith('/bin/git-ez') else 0o644,
                                                       'mtime': datetime.datetime.fromtimestamp(metadata['source_date_epoch'], datetime.timezone.utc).isoformat()}}
                                        for dest, path in kind_files.items()],
                              mtime=datetime.datetime.fromtimestamp(metadata['source_date_epoch'], datetime.timezone.utc).isoformat())
                if kind == 'rpm':
                    config['release'] = '1'
                    config['rpm'] = {'buildhost': 'git-ez-release'}
                else:
                    config['deb'] = {'compression': 'gzip'}
                configuration = root / 'nfpm.json'
                configuration.write_text(json.dumps(config))  # JSON is a YAML subset.
                subprocess.run([a.nfpm, 'package', '--config', str(configuration), '--packager', kind,
                                '--target', str(assets / filename(kind, tag, arch))], check=True,
                               env=dict(os.environ, SOURCE_DATE_EPOCH=str(metadata['source_date_epoch'])))
        else:
            staging = root / 'staging'
            for dest, path in files.items():
                to = staging / dest.lstrip('/')
                to.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(path, to)
                to.chmod(0o755 if dest.endswith('/bin/git-ez') else 0o644)
            # pkg's dependency version is a package identity, not a >= constraint.
            # Use the actual native git package; runtime keeps the 2.38 floor.
            dependency = subprocess.check_output(['pkg', 'query', '%n %v %o', 'git'], text=True).split()
            if len(dependency) != 3:
                raise SystemExit('Install the native git package before packaging')
            manifest = json.loads((pathlib.Path(__file__).parent / 'packaging/freebsd-manifest.json').read_text())
            manifest.update(version=v['pkg'], abi=f'FreeBSD:{FREEBSD_MAJOR}:' + ('amd64' if arch == 'amd64' else 'aarch64'),
                            arch=f'FreeBSD:{FREEBSD_MAJOR}:' + ('amd64' if arch == 'amd64' else 'aarch64'),
                            deps={dependency[0]: {'version': dependency[1], 'origin': dependency[2]}},
                            files={dest: sha(path) for dest, path in files.items()})
            manifest_path = root / '+MANIFEST'
            manifest_path.write_text(json.dumps(manifest))
            plist = root / 'plist'
            plist.write_text('@owner root\n@group wheel\n' + ''.join(
                '@mode ' + ('0755' if dest.endswith('/bin/git-ez') else '0644') + '\n' + dest + '\n' for dest in files))
            generated = root / 'packages'
            generated.mkdir()
            subprocess.run(['pkg', 'create', '-f', 'tgz', '-t', str(metadata['source_date_epoch']),
                            '-r', str(staging), '-m', str(root), '-p', str(plist), '-o', str(generated)], check=True,
                           env=dict(os.environ, SOURCE_DATE_EPOCH=str(metadata['source_date_epoch'])))
            package, = generated.glob('*.pkg')
            shutil.copyfile(package, assets / filename('pkg', tag, arch))
checksums(assets)
