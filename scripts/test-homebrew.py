#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Check generated Ruby syntax and all four OS/CPU URL/checksum branches offline."""
import pathlib
import subprocess
import tempfile
from packaging.homebrew import render

metadata = {'tag': 'v0.1.0', 'repository': 'nico97118/git-ez-go'}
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
    import os
    for system in ('darwin', 'linux'):
        for cpu in ('amd64', 'arm64'):
            output = subprocess.check_output(['ruby', '-e', harness, str(file)], text=True,
                                             env=dict(os.environ, OS=system, CPU=cpu)).splitlines()
            name = f'git-ez_v0.1.0_{system}_{cpu}.tar.gz'
            assert output == [f'https://github.com/nico97118/git-ez-go/releases/download/v0.1.0/{name}', sums[name]], output
print('Ruby syntax and four Homebrew binary selections passed')
