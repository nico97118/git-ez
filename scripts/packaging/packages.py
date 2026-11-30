# SPDX-License-Identifier: GPL-3.0-only
"""Release package policy shared by generation and verification (no compilation)."""
import hashlib
import pathlib
import platform
import re
import shutil
import subprocess
import tarfile

NFPM_VERSION = '2.49.0'
FREEBSD_MAJORS = (14, 15)


def versions(tag):
    value = tag.removeprefix('v')
    match = re.fullmatch(r'(\d+\.\d+\.\d+)(?:-((?:alpha|beta|rc)\.\d+|(?:dev|snapshot)\.[0-9a-f]+))?', value)
    if not match:
        raise ValueError('Native packages require X.Y.Z[-alpha.N|-beta.N|-rc.N] or a local dev/snapshot version')
    base, pre = match.groups()
    return {'deb': base + ('~' + pre if pre else ''),
            'rpm': base + ('~' + pre if pre else ''),
            'pkg': base + (pre.replace('.', '', 1) if pre else '')}


def native_freebsd_major():
    """Use the running released/stable kernel, never an ABI environment override."""
    match = re.fullmatch(r'(14|15)\.\d+-(?:RELEASE|STABLE)(?:[-+].*)?', platform.release())
    if platform.system() != 'FreeBSD' or not match:
        raise ValueError('Use a native FreeBSD 14/15 RELEASE or STABLE host; CURRENT is not supported')
    return int(match[1])


def filename(kind, tag, arch, freebsd_major=None):
    # GitHub replaces tilde in asset names. Package metadata uses versions() directly.
    version = versions(tag)[kind].replace('~', '.')
    if kind == 'deb':
        return f'git-ez_{version}_{arch}.deb'
    if kind == 'rpm':
        cpu = {'amd64': 'x86_64', 'arm64': 'aarch64'}[arch]
        return f'git-ez-{version}-1.{cpu}.rpm'
    if kind != 'pkg' or freebsd_major not in FREEBSD_MAJORS:
        raise ValueError('Select an explicit supported FreeBSD major ABI for pkg')
    return f'git-ez-{version}-freebsd{freebsd_major}-{arch}.pkg'


def sha(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def checksums(directory):
    (directory / 'SHA256SUMS').write_text(''.join(
        sha(f) + '  ' + f.name + '\n' for f in sorted(directory.iterdir())
        if f.is_file() and f.name != 'SHA256SUMS'))


def payload(package):
    """Read package files without installing. libarchive bsdtar supports RPM/pkg."""
    if package.suffix == '.deb':
        # ar is standard on the release builder; data compression is pinned gzip.
        data = subprocess.check_output(['ar', 'p', str(package), 'data.tar.gz'])
        import io
        result = {}
        with tarfile.open(fileobj=io.BytesIO(data)) as tar:
            for member in tar:
                if member.isdir():
                    continue
                name = member.name.removeprefix('./').lstrip('/')
                if not member.isfile() or '..' in pathlib.PurePosixPath(name).parts or name in result:
                    raise ValueError('Unsafe/duplicate Debian package file')
                result[name] = (member.mode, tar.extractfile(member).read())
        return result
    tar = 'bsdtar' if shutil.which('bsdtar') else 'tar'
    details = subprocess.check_output([tar, '-tvf', str(package)], text=True).splitlines()
    listing = subprocess.check_output([tar, '-tf', str(package)], text=True).splitlines()
    # Never extract to the filesystem: special entries and traversal cannot write.
    result = {}
    for name, detail in zip(listing, details, strict=True):
        if detail.startswith("d"):
            continue
        if not detail.startswith("-"):
            raise ValueError("Non-regular native package file")
        if name.endswith('/'):
            continue
        normalized = name.removeprefix('./').lstrip('/')
        if '..' in pathlib.PurePosixPath(normalized).parts or normalized in result:
            raise ValueError('Unsafe/duplicate native package path')
        data = subprocess.check_output([tar, '-xOf', str(package), name])
        permissions = detail[:10]
        mode = sum(bit for char, bit in zip(permissions[1:], (256, 128, 64, 32, 16, 8, 4, 2, 1)) if char != "-")
        if any(char in permissions for char in "sStT"):
            raise ValueError("Special native package permissions")
        result[normalized] = (mode, data)
    return result
