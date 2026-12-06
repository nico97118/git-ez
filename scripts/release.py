#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only
"""Build verifiable binary archives and separate complete corresponding source. Never publishes."""
import argparse
import gzip
import hashlib
import io
import json
import os
import pathlib
import re
import shutil
import subprocess
import tarfile
import tempfile
from release_candidate import SHA, manifest_version_at_revision

ROOT = pathlib.Path(__file__).resolve().parents[1]
p = argparse.ArgumentParser()
p.add_argument('--go', default='go')
p.add_argument('--revision', default='HEAD')
p.add_argument('--candidate-tag', help='Build the release manifest version at an exact commit before tagging')
p.add_argument('--snapshot', action='store_true', help='Dry-run the explicitly staged tree; never publishable')
p.add_argument('--output', type=pathlib.Path, required=True)
a = p.parse_args()
if a.candidate_tag and (a.snapshot or not SHA.fullmatch(a.revision)):
    p.error('--candidate-tag requires a full commit SHA and cannot be used with --snapshot')
output = a.output.resolve()
output.mkdir(parents=True, exist_ok=True)
if any(output.iterdir()):
    raise SystemExit('Output directory must be empty')

def command(args, cwd=ROOT, env=None):
    return subprocess.check_output(args, cwd=cwd, env=env, text=True).strip()

def git(*args):
    return command(['git', *args])
if a.snapshot:
    tree = git('write-tree')
    revision = None
    epoch = 0
    version = '0.0.0-snapshot.' + tree[:12]
    tag = None
else:
    revision = git('rev-parse', '--verify', a.revision + '^{commit}')
    tree = git('rev-parse', revision + '^{tree}')
    epoch = int(git('show', '-s', '--format=%ct', revision))
    tags = git('tag', '--points-at', revision).splitlines()
    tags = [t for t in tags if re.fullmatch('v\\d+\\.\\d+\\.\\d+(?:-[0-9A-Za-z.-]+)?', t)]
    tag = tags[0] if len(tags) == 1 else None
    if a.candidate_tag:
        expected = 'v' + manifest_version_at_revision(revision)
        tag_commit = subprocess.run(
            ['git', 'rev-parse', '--verify', '--quiet', f'refs/tags/{expected}^{{commit}}'],
            cwd=ROOT, capture_output=True, text=True, check=False,
        ).stdout.strip()
        if a.candidate_tag != expected or (tag_commit and tag_commit != revision):
            p.error('Candidate tag must match the source manifest and must not point at another commit')
        tag = expected
    version = tag or '0.0.0-dev.' + revision[:12]
assert re.fullmatch('[0-9a-f]{40,64}', tree)
toolchain = command([a.go, 'env', 'GOVERSION'])
source_name = 'git-ez_' + version + '_source.tar.gz'
repository = os.environ.get('GITHUB_REPOSITORY')
source_url = None
if tag and repository and re.fullmatch(r'[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+', repository):
    source_url = f'https://github.com/{repository}/releases/download/{tag}/{source_name}'
provenance = {
    'product': 'git-ez',
    'version': version,
    'source_commit': revision,
    'source_tree': tree,
    'source_kind': 'staged-tree' if a.snapshot else 'commit',
    'tag': tag,
    'publishable': bool(tag and revision),
    'source_date_epoch': epoch,
    'go_version': toolchain,
    'cgo_enabled': False,
    'flags': ['-trimpath', '-buildvcs=false', '-ldflags=-s -w -buildid= -X main.version=' + version],
    'repository': os.environ.get('GITHUB_REPOSITORY'),
    'workflow_run': os.environ.get('GITHUB_RUN_ID'),
    'provenance_signed': False,
    'source_distribution': 'separate-release-asset',
    'source_archive': source_name,
    'source_url': source_url,
}

def dump(path, value):
    path.write_text(json.dumps(value, indent=2, sort_keys=True) + '\n')

def sha(path):
    h = hashlib.sha256()
    with path.open('rb') as f:
        for block in iter(lambda: f.read(1024 * 1024), b''):
            h.update(block)
    return h.hexdigest()

def archive(path, entries):
    with path.open('wb') as raw, gzip.GzipFile(filename='', mode='wb', fileobj=raw, mtime=epoch) as compressed, tarfile.open(fileobj=compressed, mode='w') as tar:
        for name, file in sorted(entries):
            info = tarfile.TarInfo(name)
            info.uid = info.gid = 0
            info.uname = info.gname = ''
            info.mtime = epoch
            info.mode = 0o755 if file.name == 'git-ez' or file.suffix == '.sh' else 0o644
            info.size = file.stat().st_size
            with file.open('rb') as data:
                tar.addfile(info, data)
with tempfile.TemporaryDirectory(prefix='git-ez-release-') as temporary:
    temporary = pathlib.Path(temporary)
    source = temporary / 'source'
    source.mkdir()
    raw = subprocess.check_output(['git', 'archive', tree], cwd=ROOT)
    with tarfile.open(fileobj=io.BytesIO(raw)) as tar:
        tar.extractall(source, filter='data')
    required = (source / '.go-version').read_text().strip()
    if toolchain != 'go' + required:
        raise SystemExit('Release builds require exact Go ' + required)
    env = dict(os.environ, GOTOOLCHAIN='local', GOFLAGS='', GOTELEMETRY='off')
    subprocess.run([a.go, 'mod', 'download'], cwd=source, env=env, check=True)
    subprocess.run([a.go, 'mod', 'verify'], cwd=source, env=env, check=True)
    graph = []
    decoder = json.JSONDecoder()
    text = command([a.go, 'list', '-m', '-json', 'all'], source, env)
    while text.strip():
        module, end = decoder.raw_decode(text.lstrip())
        graph.append({k: module[k] for k in ['Path', 'Version', 'Sum', 'GoModSum', 'GoVersion', 'Indirect'] if k in module})
        text = text.lstrip()[end:]
    subprocess.run([a.go, 'mod', 'vendor'], cwd=source, env=env, check=True)
    builds = temporary / 'builds'
    evidence = temporary / 'metadata'
    evidence.mkdir()
    # Build the selected tree, independently of unrelated working-tree changes.
    subprocess.run(['python3', str(source / 'scripts/build.py'), '--go', a.go, '--output', str(builds), '--evidence', str(evidence / 'builds.json'), '--version', version], cwd=source, env=env, check=True)
    subprocess.run(['python3', str(source / 'scripts/inventory.py'), '--go', a.go, '--builds', str(builds), '--evidence', str(evidence), '--version', version], cwd=source, env=env, check=True)
    dump(evidence / 'dependencies.json', graph)
    dump(evidence / 'provenance.json', provenance)
    # Deliver exact Go runtime/stdlib source alongside vendored module sources.
    goroot = pathlib.Path(command([a.go, 'env', 'GOROOT']))
    stdlib = source / 'toolchain-source'
    stdlib.mkdir()
    shutil.copytree(goroot / 'src', stdlib / 'src')
    for name in ['LICENSE', 'PATENTS', 'VERSION', 'go.env']:
        if (goroot / name).is_file():
            shutil.copy2(goroot / name, stdlib / name)
    (stdlib / 'README.txt').write_text('Exact Go standard-library/runtime sources for ' + toolchain + '. Use the matching Go SDK to rebuild. The Go compiler executable is not bundled.\n')
    shutil.copy2(evidence / 'dependencies.json', source / 'dependencies.json')
    shutil.copy2(evidence / 'provenance.json', source / 'provenance.json')
    files = [f for f in source.rglob('*') if f.is_file()]
    dump(source / 'source-manifest.json', {'source_tree': tree, 'files': {str(f.relative_to(source)): sha(f) for f in sorted(files)}})
    source_archive = output / source_name
    archive(source_archive, [(str(pathlib.Path('git-ez-source') / f.relative_to(source)), f) for f in source.rglob('*') if f.is_file()])
    for system in ['linux', 'freebsd', 'darwin']:
        for arch in ['amd64', 'arm64']:
            staging = temporary / (system + '-' + arch)
            staging.mkdir()
            shutil.copy2(builds / f'git-ez-{system}-{arch}', staging / 'git-ez')
            for name in ['README.md', 'LICENSE', 'NOTICE', 'SECURITY.md']:
                shutil.copy2(source / name, staging / name)
            shutil.copytree(source / 'docs', staging / 'docs')
            # The manual is canonical in the Go tree (embedded in the
            # executable); the archive keeps its documented layout.
            (staging / 'docs/man').mkdir(parents=True, exist_ok=True)
            shutil.copy2(source / 'internal/manual/git-ez.1', staging / 'docs/man/git-ez.1')
            shutil.copytree(source / 'third_party', staging / 'third_party')
            (staging / 'source.txt').write_text(
                'Complete Corresponding Source — GPL-3.0-only section 6(d)\n\n'
                + 'Download ' + source_name + ' from the same GitHub Release Assets\n'
                + 'as this binary archive, with equivalent access at no additional charge.\n'
                + 'For unpublished local packages, use the sibling source archive.\n'
                + 'SHA-256: ' + sha(source_archive) + '\n'
                + 'Version: ' + version + '\nSource tree: ' + tree + '\n'
                + ('Download URL: ' + source_url + '\n' if source_url else '')
                + 'Do not substitute GitHub automatically generated source archives.\n'
                + 'See build.json and docs/installation.md for verification/rebuilding.\n')
            shutil.copy2(evidence / f'{system}-{arch}.cdx.json', staging / 'sbom.cdx.json')
            shutil.copy2(evidence / 'dependencies.json', staging / 'dependencies.json')
            dump(staging / 'build.json', {**provenance, 'target': system + '/' + arch, 'binary_sha256': sha(staging / 'git-ez'), 'source_archive': source_name, 'source_archive_sha256': sha(source_archive), 'build_info': json.loads((evidence / f'{system}-{arch}.buildinfo.json').read_text())})
            installer = (source / 'scripts/packaging/install.sh').read_text()
            for key, value in {'VERSION': version, 'TARGET': system + '/' + arch,
                               'BINARY_SHA256': sha(staging / 'git-ez'),
                               'MANUAL_SHA256': sha(staging / 'docs/man/git-ez.1'),
                               'BUILD_SHA256': sha(staging / 'build.json')}.items():
                installer = installer.replace('@' + key + '@', value)
            (staging / 'install.sh').write_text(installer)
            shutil.copy2(source / 'scripts/packaging/uninstall.sh', staging / 'uninstall.sh')
            prefix = 'git-ez_' + version + '_' + system + '_' + arch
            archive(output / (prefix + '.tar.gz'), [(str(pathlib.Path(prefix) / f.relative_to(staging)), f) for f in staging.rglob('*') if f.is_file()])
    combined = json.loads((evidence / 'linux-amd64.cdx.json').read_text())
    components = {}
    for system in ['linux', 'darwin', 'freebsd']:
        for arch in ['amd64', 'arm64']:
            for component in json.loads((evidence / f'{system}-{arch}.cdx.json').read_text())['components']:
                reference = component['bom-ref']
                assert reference not in components or components[reference] == component
                components[reference] = component
    combined['components'] = [components[key] for key in sorted(components)]
    combined['dependencies'] = [{'ref': 'git-ez-go', 'dependsOn': sorted(components)}]
    combined['metadata']['properties'] = [
        {'name': 'binary.' + system + '.' + arch + '.sha256',
         'value': sha(builds / f'git-ez-{system}-{arch}')}
        for system in ['linux', 'darwin', 'freebsd'] for arch in ['amd64', 'arm64']]
    dump(output / 'sbom.cdx.json', combined)
    shutil.copy2(evidence / 'provenance.json', output / 'provenance.json')
    shutil.copy2(evidence / 'dependencies.json', output / 'dependencies.json')
    (output / 'SHA256SUMS').write_text(''.join((sha(f) + '  ' + f.name + '\n' for f in sorted(output.iterdir()) if f.is_file())))
print(json.dumps({'archives': 7, 'version': version, 'source_tree': tree, 'source_commit': revision, 'publishable': provenance['publishable'], 'published': False}))
