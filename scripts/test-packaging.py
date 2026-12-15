#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Fast package policy tests; native comparisons use the actual package manager."""
import argparse
import subprocess
from unittest.mock import patch
from packaging.packages import versions, filename, native_freebsd_major

p = argparse.ArgumentParser()
p.add_argument('--native', choices=['deb', 'rpm', 'pkg'])
a = p.parse_args()
tags = ['0.1.0-alpha.1', '0.1.0-alpha.2', '0.1.0-alpha.10', '0.1.0-beta.1',
        '0.1.0-rc.1', '0.1.0', '0.1.1']
assert versions('0.0.0-dev.a12')['deb'] == '0.0.0~dev.a12'
assert versions('0.0.0-snapshot.123abc')['rpm'] == '0.0.0~snapshot.123abc'
assert versions('v0.1.0')['deb'] == '0.1.0'
assert filename('rpm', 'v0.1.0', 'arm64') == 'git-ez-0.1.0-1.aarch64.rpm'
for kind, expected in (
    ('deb', 'git-ez_0.1.0.alpha.2_amd64.deb'),
    ('rpm', 'git-ez-0.1.0.alpha.2-1.x86_64.rpm'),
):
    assert versions('v0.1.0-alpha.2')[kind] == '0.1.0~alpha.2'
    assert filename(kind, 'v0.1.0-alpha.2', 'amd64') == expected
for major in (14, 15):
    for arch in ('amd64', 'arm64'):
        assert filename('pkg', 'v0.1.0', arch, major) == f'git-ez-0.1.0-freebsd{major}-{arch}.pkg'
    with patch('packaging.packages.platform.system', return_value='FreeBSD'), patch('packaging.packages.platform.release', return_value=f'{major}.1-RELEASE-p1'):
        assert native_freebsd_major() == major
for system, release in [('Darwin', '15.1-RELEASE'), ('FreeBSD', '16.0-CURRENT'), ('FreeBSD', '15.0-CURRENT'), ('FreeBSD', '13.5-RELEASE')]:
    with patch('packaging.packages.platform.system', return_value=system), patch('packaging.packages.platform.release', return_value=release):
        try:
            native_freebsd_major()
        except ValueError:
            pass
        else:
            raise AssertionError('Unsupported native ABI admitted')
try:
    filename('pkg', 'v0.1.0', 'amd64')
except ValueError:
    pass
else:
    raise AssertionError('Implicit pkg ABI accepted')
for tag in ('v1.0', 'garbage', '1.0.0+meta', '1.0.0-preview.1', '1.0.0-rc.0', '01.0.0'):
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
