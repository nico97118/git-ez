#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Qualify the stable formula with local assets on disposable runners; never publishes."""
import argparse
import json
import os
import pathlib
import shutil
import subprocess
import tempfile
from packaging.homebrew import render
from packaging.packages import sha

p = argparse.ArgumentParser()
p.add_argument('directory', type=pathlib.Path)
p.add_argument('--isolated', action='store_true', required=True)
p.add_argument('--prepare-only', action='store_true', help='Only render/check Ruby; no native brew qualification')
p.add_argument('--evidence', type=pathlib.Path, required=True)
a = p.parse_args()
assets = a.directory.resolve()
metadata = json.loads((assets / 'provenance.json').read_text())
# The only differences from the public formula are fixture URLs and the test's
# expected version. No prerelease formula is published or admitted to the real tap.
fixture = {'tag': 'v0.0.0', 'repository': 'qualification/fixture'}
sums = {}
urls = {}
for system in ('darwin', 'linux'):
    for arch in ('amd64', 'arm64'):
        name = f'git-ez_v0.0.0_{system}_{arch}.tar.gz'
        actual = assets / f'git-ez_{metadata["version"]}_{system}_{arch}.tar.gz'
        sums[name] = sha(actual)
        urls[f'https://github.com/qualification/fixture/releases/download/v0.0.0/{name}'] = actual.as_uri()
formula = render(fixture, sums)
for original, local in urls.items():
    formula = formula.replace(original, local)
formula = formula.replace('"git-ez v0.0.0"', json.dumps('git-ez ' + metadata['version']))
env = dict(os.environ, HOMEBREW_NO_AUTO_UPDATE='1', HOMEBREW_NO_INSTALL_FROM_API='1')
result = {'version': metadata['version'], 'fixture_only': True, 'native_install': False, 'real_model_requests': 0}
with tempfile.TemporaryDirectory(prefix='git-ez-brew-') as temporary:
    file = pathlib.Path(temporary) / 'git-ez.rb'
    file.write_text(formula)
    subprocess.run(['ruby', '-c', str(file)], check=True)
    if not a.prepare_only:
        brew = shutil.which('brew') or '/home/linuxbrew/.linuxbrew/bin/brew'
        def run(*arguments):
            return subprocess.check_output([brew, *arguments], env=env, text=True).strip()
        if subprocess.run([brew, 'list', '--versions', 'git-ez'], env=env, capture_output=True).returncode == 0:
            raise SystemExit('Use a disposable runner with no existing git-ez Homebrew installation')
        tap = 'nico97118/release-qualification'
        qualified = tap + '/git-ez'
        run('tap-new', '--no-git', tap)
        try:
            destination = pathlib.Path(run('--repository', tap)) / 'Formula/git-ez.rb'
            shutil.copyfile(file, destination)
            if subprocess.run([brew, 'command', 'trust'], env=env, capture_output=True).returncode == 0:
                env['XDG_CONFIG_HOME'] = temporary
                run('trust', '--formula', qualified)
            try:
                run('install', qualified)
                run('test', qualified)
                prefix = pathlib.Path(run('--prefix', qualified))
                binary = prefix / 'bin/git-ez'
                import platform
                system = {'Darwin': 'darwin', 'Linux': 'linux'}[platform.system()]
                arch = {'arm64': 'arm64', 'aarch64': 'arm64', 'x86_64': 'amd64'}[platform.machine()]
                import tarfile, hashlib
                with tarfile.open(assets / f'git-ez_{metadata["version"]}_{system}_{arch}.tar.gz') as tar:
                    member = next(m for m in tar if m.name.endswith('/git-ez'))
                    expected = hashlib.sha256(tar.extractfile(member).read()).hexdigest()
                assert sha(binary) == expected, 'Homebrew modified the precompiled binary'
                brew_prefix = pathlib.Path(run('--prefix'))
                cli_env = dict(env, PATH=str(brew_prefix / 'bin') + os.pathsep + env['PATH'],
                               MANPATH=str(brew_prefix / 'share/man') + ':', MANPAGER='cat', PAGER='cat')
                for command in ([str(binary), '--version'], ['git', 'ez', '--version']):
                    assert subprocess.check_output(command, env=cli_env, text=True).strip() == 'git-ez ' + metadata['version']
                subprocess.run(['git', 'ez', '--help'], env=cli_env, check=True, stdout=subprocess.DEVNULL)
                subprocess.run(['man', '-w', 'git-ez'], env=cli_env, check=True)
                result.update(native_install=True, target=system + '/' + arch, binary_sha256=expected)
            finally:
                if subprocess.run([brew, 'list', '--versions', qualified], env=env, capture_output=True).returncode == 0:
                    run('uninstall', qualified)
            assert not binary.exists(), 'Residual Homebrew binary'
            result['native_uninstall'] = True
        finally:
            run('untap', tap)
a.evidence.parent.mkdir(parents=True, exist_ok=True)
a.evidence.write_text(json.dumps(result, indent=2) + '\n')
print(json.dumps(result))
