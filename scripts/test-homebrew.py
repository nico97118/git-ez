#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Check generated Ruby syntax and all four OS/CPU URL/checksum branches offline."""
import os
import pathlib
import sys
import subprocess
import tempfile
from packaging.homebrew import formula_tag, render

metadata = {'tag': 'v0.1.0', 'repository': 'nico97118/git-ez'}
sums = {f'git-ez_v0.1.0_{os}_{cpu}.tar.gz': str(i) * 64
        for i, (os, cpu) in enumerate([(os, cpu) for os in ('darwin', 'linux') for cpu in ('amd64', 'arm64')], 1)}
for pre in ('v0.1.0-alpha.1', 'v0.1.0-beta.1', 'v0.1.0-rc.1'):
    try:
        render(dict(metadata, tag=pre), sums)
    except ValueError:
        pass
    else:
        raise AssertionError('Prerelease admitted to stable formula')
formula = render(metadata, sums)
assert formula_tag(formula) == metadata['tag']
assert formula.count('  on_macos do') == 1
assert all(len(line) <= 118 for line in formula.splitlines())
assert '  version "' not in formula
for invalid in ('', formula.replace('0.1.0', '0.2.0', 2), formula.replace('0.1.0', '0.1.0-rc.1')):
    try:
        formula_tag(invalid)
    except ValueError:
        pass
    else:
        raise AssertionError('Invalid archive selection accepted')
assert 'install.sh' not in formula and 'go build' not in formula
with tempfile.TemporaryDirectory() as temporary:
    file = pathlib.Path(temporary) / 'git-ez.rb'
    file.write_text(formula)
    subprocess.run(['ruby', '-c', str(file)], check=True)
    # Minimal DSL records active URL/checksum; real brew install/test remains a
    # separate post-publication qualification in a disposable hosted runner.
    harness = '''class Formula
      def self.method_missing(*); end
      def self.on_macos; yield if ENV['OS'] == 'darwin'; end
      def self.on_linux; yield if ENV['OS'] == 'linux'; end
      def self.on_intel; yield if ENV['CPU'] == 'amd64'; end
      def self.on_arm; yield if ENV['CPU'] == 'arm64'; end
      def self.url(value); puts value; end
      def self.sha256(value); puts value; end
      def self.test; end
    end
    load ARGV[0]
    '''
    for system in ('darwin', 'linux'):
        for cpu in ('amd64', 'arm64'):
            output = subprocess.check_output(['ruby', '-e', harness, str(file)], text=True,
                                             env=dict(os.environ, OS=system, CPU=cpu)).splitlines()
            name = f'git-ez_v0.1.0_{system}_{cpu}.tar.gz'
            assert output == [f'https://github.com/nico97118/git-ez/releases/download/v0.1.0/{name}', sums[name]], output
print('Ruby syntax and four Homebrew binary selections passed')

# Only the GitHub PR API is simulated. Git pushes stay inside the temporary directory.
updater = pathlib.Path(__file__).with_name('update-homebrew-tap.py').resolve()
with tempfile.TemporaryDirectory() as temporary:
    root = pathlib.Path(temporary)
    gh = root / 'gh'
    gh.write_text("""#!/bin/sh
set -eu
case "$1 $2" in
  'pr list') if test -f ../pr; then echo 'https://example.invalid/pr/1'; fi ;;
  'pr create') test ! -f ../pr && touch ../pr || exit 1 ;;
  *) exit 1 ;;
esac
""")
    gh.chmod(0o755)
    tap = root / 'tap'
    remote = root / 'origin.git'
    branch = 'git-ez-v0.1.0'
    source = root / 'git-ez.rb'
    source.write_text(formula)

    def git(*args):
        return subprocess.check_output(['git', '-C', str(tap), *args], text=True).strip()

    def update(tag='v0.1.0', success=True):
        env = dict(os.environ, PATH=temporary + os.pathsep + os.environ['PATH'], RELEASE_TAG=tag)
        result = subprocess.run([sys.executable, updater, source], cwd=tap, env=env, text=True, capture_output=True)
        assert (result.returncode == 0) == success, result.stderr

    subprocess.run(['git', 'init', '-q', '-b', 'main', tap], check=True)
    git('config', 'commit.gpgsign', 'false')
    git('-c', 'user.name=CI', '-c', 'user.email=ci@example.invalid', 'commit', '--no-gpg-sign', '--allow-empty', '-qm', 'init')
    git('clone', '--bare', '-q', '.', str(remote))
    git('remote', 'add', 'origin', str(remote))
    update('v0.1.0-rc.1', success=False)
    update()
    assert (root / 'pr').exists()
    assert git('show', 'origin/' + branch + ':Formula/git-ez.rb') == formula.strip()
    git('switch', '-q', 'main')
    update()
    (root / 'pr').unlink()
    update()
    assert (root / 'pr').exists()
    source.write_text(formula + '# different\n')
    update(success=False)
    git('merge', '-q', '--ff-only', branch)
    (root / 'pr').unlink()
    source.write_text(formula)
    update()
    assert not (root / 'pr').exists()
    source.write_text(formula.replace('0.1.0', '0.0.9'))
    update('v0.0.9', success=False)
    assert git('status', '--porcelain') == ''
print('Homebrew tap creation, retry and downgrade checks passed')
