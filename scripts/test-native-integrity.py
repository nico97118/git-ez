#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Refuse a nonregular native payload even with a valid container/checksum."""
import io
import pathlib
import subprocess
import tarfile
import tempfile
from packaging.packages import payload

# A minimal standard ar container with a deliberately unsafe Debian data tar.
# This is a parser regression, not a native package installation claim.
with tempfile.TemporaryDirectory() as temporary:
    root = pathlib.Path(temporary)
    with tarfile.open(root / 'data.tar.gz', 'w:gz') as tar:
        regular = tarfile.TarInfo('./usr/bin/git-ez')
        regular.size = 7
        regular.mode = 0o755
        tar.addfile(regular, io.BytesIO(b'fixture'))
        link = tarfile.TarInfo('./etc/unsafe-link')
        link.type = tarfile.SYMTYPE
        link.linkname = '/outside'
        tar.addfile(link)
    (root / 'debian-binary').write_text('2.0\n')
    with tarfile.open(root / 'control.tar.gz', 'w:gz'):
        pass
    subprocess.run(['ar', 'rc', 'unsafe.deb', 'debian-binary', 'control.tar.gz', 'data.tar.gz'], cwd=root, check=True)
    try:
        payload(root / 'unsafe.deb')
    except ValueError as error:
        assert 'Unsafe/duplicate' in str(error)
    else:
        raise AssertionError('Unsafe native symlink accepted')
print('Unsafe native payload refused')
