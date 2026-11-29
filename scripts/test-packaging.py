#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Fast package policy tests; native comparisons use the actual package manager."""
import argparse
import subprocess
from packaging.packages import versions, filename

p = argparse.ArgumentParser()
p.add_argument('--native', choices=['deb', 'rpm', 'pkg'])
a = p.parse_args()
tags = ['0.1.0-alpha.1', '0.1.0-alpha.2', '0.1.0-alpha.10', '0.1.0-beta.1',
        '0.1.0-rc.1', '0.1.0', '0.1.1']
assert versions('v0.1.0')['deb'] == '0.1.0'
assert filename('rpm', 'v0.1.0', 'arm64') == 'git-ez-0.1.0-1.aarch64.rpm'
assert filename('pkg', 'v0.1.0', 'amd64') == 'git-ez-0.1.0-freebsd15-amd64.pkg'
for tag in ('v1.0', 'garbage', '1.0.0+meta', '1.0.0-preview.1'):
    try:
        versions(tag)
    except ValueError:
        pass
    else:
        raise AssertionError('Unsupported package version accepted: ' + tag)
if a.native:
    for left, right in zip(tags, tags[1:]):
        left, right = versions(left)[a.native], versions(right)[a.native]
        if a.native == 'deb':
            subprocess.run(['dpkg', '--compare-versions', left, 'lt', right], check=True)
        elif a.native == 'pkg':
            assert subprocess.check_output(['pkg', 'version', '-t', left, right], text=True).strip() == '<'
        else:
            code = 'import rpm; assert rpm.labelCompare(("0", ' + repr(left) + ', "1"), ("0", ' + repr(right) + ', "1")) < 0'
            subprocess.run(['python3', '-c', code], check=True)
print('Package policy checks passed' + (' with native ' + a.native + ' ordering' if a.native else ''))
