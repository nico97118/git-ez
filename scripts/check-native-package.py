#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Destructive native package smoke test: disposable container/VM only, as root."""
import argparse
import json
import io
import tarfile
import os
import pathlib
import platform
import subprocess
from packaging.packages import filename, native_freebsd_major, versions

p = argparse.ArgumentParser()
p.add_argument('directory', type=pathlib.Path)
p.add_argument('--format', choices=['deb', 'rpm', 'pkg'], required=True)
p.add_argument('--isolated', action='store_true', required=True)
p.add_argument('--evidence', required=True, type=pathlib.Path)
a = p.parse_args()
if os.geteuid() != 0:
    raise SystemExit('Run only as root inside a disposable container/VM')
major = native_freebsd_major() if a.format == 'pkg' else None
arch = {'x86_64': 'amd64', 'amd64': 'amd64', 'aarch64': 'arm64', 'arm64': 'arm64'}[platform.machine()]
metadata = json.loads((a.directory / 'provenance.json').read_text())
package = (a.directory / filename(a.format, metadata['version'], arch, major)).resolve()
def run(*args):
    return subprocess.check_output(args, text=True).strip()
if a.format == 'deb':
    assert run('dpkg-deb', '-f', str(package), 'Package') == 'git-ez'
    assert run('dpkg-deb', '-f', str(package), 'Version') == versions(metadata['version'])['deb']
    assert run('dpkg-deb', '-f', str(package), 'Architecture') == arch
    assert run('dpkg-deb', '-f', str(package), 'Depends') == 'git (>= 2.38)'
    with tarfile.open(fileobj=io.BytesIO(subprocess.check_output(['dpkg-deb', '--ctrl-tarfile', str(package)]))) as control:
        assert not {pathlib.PurePosixPath(name).name for name in control.getnames()} & {'preinst', 'postinst', 'prerm', 'postrm', 'config', 'triggers'}, 'Unexpected package lifecycle script'
    install = ['apt-get', 'install', '-y', str(package)]
    remove = ['apt-get', 'remove', '-y', 'git-ez']
    listed = ['dpkg-query', '-L', 'git-ez']
    prefix = '/usr'
elif a.format == 'rpm':
    assert run('rpm', '-qp', '--queryformat', '%{NAME}', str(package)) == 'git-ez'
    assert run('rpm', '-qp', '--queryformat', '%{VERSION}', str(package)) == versions(metadata['version'])['rpm']
    assert run('rpm', '-qp', '--queryformat', '%{ARCH}', str(package)) == {'amd64': 'x86_64', 'arm64': 'aarch64'}[arch]
    assert run('rpm', '-qp', '--scripts', str(package)) == ''
    assert 'git >= 2.38' in run('rpm', '-qp', '--requires', str(package))
    install = ['dnf', 'install', '-y', str(package)]
    remove = ['dnf', 'remove', '-y', 'git-ez']
    listed = ['rpm', '-ql', 'git-ez']
    prefix = '/usr'
else:
    manifest = json.loads(run('pkg', 'info', '-F', str(package), '--raw', '--raw-format', 'json'))
    assert manifest['name'] == 'git-ez'
    assert manifest['version'] == versions(metadata['version'])['pkg']
    assert not manifest.get('scripts')
    assert 'git' in manifest['deps']
    expected = f'FreeBSD:{major}:' + ('amd64' if arch == 'amd64' else 'aarch64')
    assert manifest['abi'] == expected
    install = ['pkg', 'add', str(package)]
    remove = ['pkg', 'delete', '-y', 'git-ez']
    listed = ['pkg', 'info', '-l', 'git-ez']
    prefix = '/usr/local'
# Sentinel outside package ownership verifies removal preserves user data.
import tempfile
with tempfile.TemporaryDirectory(prefix='git-ez-user-') as temporary:
    sentinel = pathlib.Path(temporary) / 'audit'
    sentinel.write_text('preserve user data\n')
    subprocess.run(install, check=True)
    paths = run(*listed)
    owned = [path.strip() for path in paths.splitlines() if path.strip().startswith('/') and pathlib.Path(path.strip()).is_file()]
    for file in owned:
        expected_mode = 0o755 if file == prefix + '/bin/git-ez' else 0o644
        assert pathlib.Path(file).stat().st_mode & 0o777 == expected_mode, file
    for command in ([prefix + '/bin/git-ez', '--version'], ['git', 'ez', '--version']):
        assert run(*command) == 'git-ez ' + metadata['version']
    subprocess.run([prefix + '/bin/git-ez', '--help'], check=True, stdout=subprocess.DEVNULL)
    subprocess.run(['git', 'ez', '--help'], check=True, stdout=subprocess.DEVNULL,
                   env=dict(os.environ, MANPAGER='cat', PAGER='cat'))
    assert 'git-ez.1' in run('man', '-w', 'git-ez')
    repo = pathlib.Path(temporary) / 'repo'
    env = {key: value for key, value in os.environ.items() if not key.startswith('GIT_')}
    env.update(GIT_CONFIG_GLOBAL='/dev/null', GIT_CONFIG_NOSYSTEM='1')
    def git(*arguments):
        return subprocess.check_output(['git', *arguments], cwd=repo, env=env, text=True).strip()
    repo.mkdir()
    git('init', '-b', 'main')
    git('config', 'user.name', 'Package qualification')
    git('config', 'user.email', 'qualification@example.invalid')
    # Required configuration is local and deliberately unreachable. All operations
    # are conflict-free; an unexpected assistance attempt must fail, not reach a model.
    git('config', 'ez.provider', 'ollama')
    git('config', 'ez.model', 'qualification-fixture')
    git('config', 'ez.endpoint', 'http://127.0.0.1:1')
    git('config', 'ez.modelContextTokens', '32768')
    (repo / 'base').write_text('base\n')
    git('add', '.'); git('commit', '-m', 'base')
    git('checkout', '-b', 'topic')
    (repo / 'topic').write_text('topic\n')
    git('add', '.'); git('commit', '-m', 'topic')
    git('checkout', 'main')
    git('ez', 'merge', 'topic')
    git('ez', 'rebase', 'topic')
    git('checkout', '-b', 'pick')
    (repo / 'picked').write_text('picked\n')
    git('add', '.'); git('commit', '-m', 'pick')
    picked = git('rev-parse', 'HEAD')
    git('checkout', 'main')
    git('ez', 'cherry-pick', picked)
    assert (repo / 'picked').read_text() == 'picked\n'
    assert git('status', '--porcelain') == ''

    subprocess.run(remove, check=True)
    assert not pathlib.Path(prefix + '/bin/git-ez').exists()
    assert not pathlib.Path(prefix + '/share/man/man1/git-ez.1').exists()
    assert all(not pathlib.Path(path).exists() for path in owned), 'Residual package files'
    assert sentinel.read_text() == 'preserve user data\n'
a.evidence.parent.mkdir(parents=True, exist_ok=True)
a.evidence.write_text(json.dumps({'format': a.format, 'arch': arch, 'version': metadata['version'],
    'host_os': platform.platform(), 'git_version': run('git', '--version'),
    'package_manager': run(*({'deb': ['dpkg', '--version'], 'rpm': ['rpm', '--version'], 'pkg': ['pkg', '--version']}[a.format])),
    'freebsd_major': major, 'native_git_smoke': True,
    'native_install': True, 'native_execution': True, 'native_remove': True,
    'lifecycle_fixture_qualification': 'separate check-package-lifecycle.py', 'package_files': paths.splitlines(), 'real_model_requests': 0}, indent=2) + '\n')
