#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only
"""Verify flat release assets without extracting or executing payloads."""
import argparse
import hashlib
import json
import pathlib
import re
import tarfile
from packaging.version import is_release_tag
from packaging.packages import FREEBSD_MAJORS, filename, payload, versions

parser = argparse.ArgumentParser()
parser.add_argument('directory', type=pathlib.Path)
parser.add_argument('--publication', action='store_true')
parser.add_argument('--archives-only', action='store_true', help='Intermediate build phase, never publishable')
args = parser.parse_args()
if args.publication and args.archives_only:
    parser.error("Publication requires complete native packages")
root = args.directory


def digest(stream):
    result = hashlib.sha256()
    for chunk in iter(lambda: stream.read(1024 * 1024), b''):
        result.update(chunk)
    return result.hexdigest()


def require(condition, message):
    if not condition:
        raise SystemExit(message)


listed = {}
for line in (root / 'SHA256SUMS').read_text().splitlines():
    match = re.fullmatch(r'([0-9a-f]{64})  ([A-Za-z0-9_.+~-]+)', line)
    require(match is not None, 'Invalid checksum line')
    expected, name = match.groups()
    require(name not in listed, 'Duplicate checksum entry')
    listed[name] = expected
require(set(listed) == {f.name for f in root.iterdir() if f.name != 'SHA256SUMS'},
        'Checksum inventory does not match assets')
for name, expected in listed.items():
    file = root / name
    require(file.is_file() and not file.is_symlink(), 'Invalid asset: ' + name)
    with file.open('rb') as stream:
        require(digest(stream) == expected, 'Checksum mismatch: ' + name)

provenance = json.loads((root / 'provenance.json').read_text())
require(provenance['product'] == 'git-ez', 'Unexpected product')
if args.publication:
    require(provenance['publishable'] and provenance['source_kind'] == 'commit'
            and is_release_tag(provenance['version']) and provenance.get('tag') == provenance['version'],
            'Assets are not eligible for publication')
archives = list(root.glob('*.tar.gz'))
require(len(archives) == 7, 'Expected seven archives')
targets = set()
source_name = 'git-ez_' + provenance['version'] + '_source.tar.gz'
require(source_name in listed, 'Missing source bundle')
require(provenance.get('source_archive') == source_name
        and provenance.get('source_distribution') == 'separate-release-asset',
        'Invalid separate-source association')
if args.publication:
    repository = provenance.get('repository', '')
    require(isinstance(repository, str) and re.fullmatch(r'[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+', repository),
            'Missing publication repository')
    expected_url = f"https://github.com/{repository}/releases/download/{provenance['tag']}/{source_name}"
    require(provenance.get('source_url') == expected_url, 'Wrong source download URL')
source_license_hashes = {}
source_scripts = {}
binary_hashes = {}
manual_hashes = {}
archive_documents = {}
for file in sorted(archives, key=lambda f: f.name != source_name):
    with tarfile.open(file) as tar:
        names = tar.getnames()
        require(len(names) == len(set(names)), 'Duplicate tar member')
        prefix = file.name[:-7] + '/'
        if file.name == source_name:
            prefix = 'git-ez-source/'
        for member in tar:
            path = pathlib.PurePosixPath(member.name)
            require(not path.is_absolute() and '..' not in path.parts
                    and member.isfile() and member.name.startswith(prefix),
                    'Unsafe archive member: ' + member.name)
        if file.name == source_name:
            source_provenance = json.load(tar.extractfile(prefix + 'provenance.json'))
            require(source_provenance == provenance, 'Source provenance mismatch')
            source_dependencies = digest(tar.extractfile(prefix + 'dependencies.json'))
            require(source_dependencies == listed['dependencies.json'], 'Source dependency mismatch')
            manifest = json.load(tar.extractfile(prefix + 'source-manifest.json'))
            require(manifest['source_tree'] == provenance['source_tree'], 'Wrong source tree')
            require(set(names) == {prefix + name for name in manifest['files']}
                    | {prefix + 'source-manifest.json'}, 'Source inventory mismatch')
            for name, expected in manifest['files'].items():
                require(digest(tar.extractfile(prefix + name)) == expected,
                        'Source hash mismatch: ' + name)
            for name in names:
                relative = name[len(prefix):]
                if relative.startswith(('third_party/', 'docs/')) or relative in ('LICENSE', 'NOTICE', 'README.md', 'SECURITY.md'):
                    source_license_hashes[relative] = digest(tar.extractfile(name))
            for script in ('install.sh', 'uninstall.sh'):
                source_scripts[script] = tar.extractfile(prefix + 'scripts/packaging/' + script).read()
            continue
        required = ['install.sh', 'uninstall.sh', 'README.md', 'docs/installation.md', 'git-ez', 'LICENSE', 'NOTICE', 'source.txt', 'build.json',
                    'sbom.cdx.json', 'dependencies.json', 'docs/man/git-ez.1']
        require(all(prefix + name in names for name in required), 'Incomplete archive')
        require(not any(pathlib.PurePosixPath(n).name in {'SOURCE.txt', 'BUILD.json', 'DEPENDENCIES.json', 'SBOM.cdx.json', 'PROVENANCE.json', 'SOURCE-MANIFEST.json'} for n in names), 'Nonconforming metadata name')
        for script in ('install.sh', 'uninstall.sh'):
            require(tar.getmember(prefix + script).mode == 0o755, 'Installer is not executable')
        metadata = json.load(tar.extractfile(prefix + 'build.json'))
        require(all(metadata[key] == value for key, value in provenance.items()),
                'Inconsistent provenance')
        target = metadata['target']
        require(target not in targets, 'Duplicate target')
        targets.add(target)
        binary_hashes[target] = metadata['binary_sha256']
        manual_hashes[target] = digest(tar.extractfile(prefix + 'docs/man/git-ez.1'))
        archive_documents[target] = {n[len(prefix):]: digest(tar.extractfile(n)) for n in names if n != prefix + 'git-ez' and not n.endswith(('install.sh', 'uninstall.sh'))}
        installer = source_scripts['install.sh'].decode()
        for key, value in {'VERSION': provenance['version'], 'TARGET': target,
                           'BINARY_SHA256': metadata['binary_sha256'],
                           'MANUAL_SHA256': manual_hashes[target],
                           'BUILD_SHA256': digest(tar.extractfile(prefix + 'build.json'))}.items():
            installer = installer.replace('@' + key + '@', value)
        require(tar.extractfile(prefix + 'install.sh').read() == installer.encode(), 'Installer source mismatch')
        require(tar.extractfile(prefix + 'uninstall.sh').read() == source_scripts['uninstall.sh'], 'Uninstaller source mismatch')
        require(file.name == 'git-ez_' + provenance['version'] + '_'
                + target.replace('/', '_') + '.tar.gz', 'Wrong target filename')
        require(tar.getmember(prefix + 'git-ez').mode == 0o755, 'Binary is not executable')
        require(digest(tar.extractfile(prefix + 'git-ez')) == metadata['binary_sha256'],
                'Binary hash mismatch')
        require(not any(name.endswith('.tar.gz') for name in names), 'Unexpected embedded source archive')
        require(metadata['source_archive'] == source_name
                and metadata['source_archive_sha256'] == listed[source_name],
                'Corresponding-source mismatch')
        reference = tar.extractfile(prefix + 'source.txt').read().decode()
        require(source_name in reference and listed[source_name] in reference
                and (not args.publication or provenance['source_url'] in reference),
                'Incomplete source directions')
        for name, expected in source_license_hashes.items():
            require(prefix + name in names and digest(tar.extractfile(prefix + name)) == expected,
                    'Missing or modified distribution license/document: ' + name)
        require(digest(tar.extractfile(prefix + 'dependencies.json')) == listed['dependencies.json'],
                'Binary dependency mismatch')
        sbom = json.load(tar.extractfile(prefix + 'sbom.cdx.json'))
        properties = {item['name']: item['value'] for item in sbom['metadata']['properties']}
        require(properties['binary.sha256'] == metadata['binary_sha256']
                and properties['target'] == target, 'SBOM association mismatch')
require(targets == {system + '/' + arch for system in ['linux', 'freebsd', 'darwin']
                    for arch in ['amd64', 'arm64']}, 'Incomplete target matrix')
print(json.dumps({'checksums_verified': len(listed), 'archives_verified': len(archives),
                  'publishable': provenance['publishable']}))

combined = json.loads((root / 'sbom.cdx.json').read_text())
properties = {p['name']: p['value'] for p in combined['metadata']['properties']}
require(properties == {'binary.' + target.replace('/', '.') + '.sha256': value
                       for target, value in binary_hashes.items()}, 'Release SBOM mismatch')
package_specs = [(kind, arch, None) for kind in ('deb', 'rpm') for arch in ('amd64', 'arm64')]
package_specs += [('pkg', arch, major) for major in FREEBSD_MAJORS for arch in ('amd64', 'arm64')]
expected_packages = {filename(kind, provenance['version'], arch, major) for kind, arch, major in package_specs}
present_packages = {f.name for f in root.iterdir() if f.suffix in ('.deb', '.rpm', '.pkg')}
require(present_packages <= expected_packages, 'Unexpected native package filename')
if not args.archives_only:
    require(present_packages == expected_packages, 'Incomplete native package inventory')
if not args.archives_only:
    require(set(listed) == expected_packages | {f.name for f in archives} | {'provenance.json', 'dependencies.json', 'sbom.cdx.json', 'distribution-inventory.json'}, 'Unexpected release asset')
for kind, arch, major in package_specs:
    name = filename(kind, provenance['version'], arch, major)
    if name not in present_packages:
        continue
    files = payload(root / name)
    prefix = 'usr/local' if kind == 'pkg' else 'usr'
    target = ('freebsd' if kind == 'pkg' else 'linux') + '/' + arch
    if kind == 'pkg':
        expected_abi = f'FreeBSD:{major}:' + ('amd64' if arch == 'amd64' else 'aarch64')
        for manifest_name in ('+MANIFEST', '+COMPACT_MANIFEST'):
            require(manifest_name in files, 'Missing pkg manifest')
            manifest = json.loads(files[manifest_name][1])
            require(manifest.get('abi') == expected_abi, 'Wrong FreeBSD ABI')
            require(manifest.get('name') == 'git-ez' and manifest.get('version') == versions(provenance['version'])['pkg'] and not manifest.get('scripts'), 'Unexpected pkg identity/scripts')
    binary = files.get(prefix + '/bin/git-ez')
    require(binary and hashlib.sha256(binary[1]).hexdigest() == binary_hashes[target],
            'Native binary differs from tarball: ' + name)
    if binary[0] is not None:
        require(binary[0] == 0o755, 'Native binary permissions mismatch')
    manual = files.get(prefix + '/share/man/man1/git-ez.1')
    require(manual and hashlib.sha256(manual[1]).hexdigest() == manual_hashes[target],
            'Native manual differs from tarball: ' + name)
    expected_paths = {prefix + '/bin/git-ez', prefix + '/share/man/man1/git-ez.1'}
    for document, expected in archive_documents[target].items():
        dest = prefix + '/share/doc/git-ez/' + document
        if kind == 'rpm' and document == 'LICENSE':
            dest = 'usr/share/licenses/git-ez/LICENSE'
        if kind == 'deb' and document == 'LICENSE':
            dest = 'usr/share/doc/git-ez/copyright'
        expected_paths.add(dest)
        require(dest in files and hashlib.sha256(files[dest][1]).hexdigest() == expected,
                'Native license/metadata/document mismatch: ' + name + ': ' + document)
    require(set(files) == expected_paths | ({'+MANIFEST', '+COMPACT_MANIFEST'} if kind == 'pkg' else set()), 'Unexpected native package file')
    require(all(mode == (0o755 if name.endswith('/bin/git-ez') else 0o644) for name, (mode, data) in files.items() if not name.startswith('+')), 'Unexpected native permissions')
if not args.archives_only:
    require('distribution-inventory.json' in listed, 'Missing distribution inventory')
    inventory = json.loads((root / 'distribution-inventory.json').read_text())
    require(inventory == {name: listed[name] for name in sorted(listed)
                          if name != 'distribution-inventory.json'}, 'Distribution inventory mismatch')
    print(json.dumps({'native_packages_verified': len(expected_packages)}))
