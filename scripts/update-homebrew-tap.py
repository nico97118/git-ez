#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Open an idempotent tap update PR; requires an explicitly configured GitHub App."""
import argparse
import base64
import json
import os
import pathlib
import re
import subprocess

p = argparse.ArgumentParser()
p.add_argument('--formula', type=pathlib.Path, required=True)
p.add_argument('--tag', required=True)
a = p.parse_args()
if not re.fullmatch(r'v\d+\.\d+\.\d+', a.tag):
    raise SystemExit('Stable tags only')
if not os.environ.get('GH_TOKEN'):
    raise SystemExit('Supply a short-lived GitHub App installation token scoped to homebrew-tap')
repo = 'nico97118/homebrew-tap'
branch = 'git-ez-' + a.tag
formula = a.formula.read_bytes()
if f'  version "{a.tag[1:]}"'.encode() not in formula:
    raise SystemExit('Formula version mismatch')
def api(path, data=None, optional=False):
    command = ['gh', 'api', 'repos/' + repo + ('/' + path if path else '')]
    if data is not None:
        command += ['--method', 'POST', '--input', '-']
    result = subprocess.run(command, input=json.dumps(data) if data is not None else None,
                            text=True, capture_output=True)
    if result.returncode:
        if optional and 'HTTP 404' in result.stderr:
            return None
        raise SystemExit(result.stderr)
    return json.loads(result.stdout) if result.stdout else None
base = api('')['default_branch']
current = api('contents/Formula/git-ez.rb?ref=' + base, optional=True)
if current:
    text = base64.b64decode(current['content']).decode()
    match = re.search(r'^  version "(\d+\.\d+\.\d+)"$', text, re.M)
    if not match:
        raise SystemExit('Cannot identify current formula version; maintainer review required')
    if tuple(map(int, match[1].split('.'))) > tuple(map(int, a.tag[1:].split('.'))):
        raise SystemExit('Refusing to replace a newer stable formula')
    if text.encode() == formula:
        print('Tap formula already current')
        raise SystemExit(0)
if not api('git/ref/heads/' + branch, optional=True):
    head = api('git/ref/heads/' + base)['object']['sha']
    api('git/refs', {'ref': 'refs/heads/' + branch, 'sha': head})
existing = api('contents/Formula/git-ez.rb?ref=' + branch, optional=True)
if not existing or base64.b64decode(existing['content']) != formula:
    data = {'message': 'chore: update git-ez to ' + a.tag, 'branch': branch,
            'content': base64.b64encode(formula).decode()}
    if existing:
        data['sha'] = existing['sha']
    # Contents uses PUT rather than the API helper's POST.
    subprocess.run(['gh', 'api', 'repos/' + repo + '/contents/Formula/git-ez.rb',
                    '--method', 'PUT', '--input', '-'], input=json.dumps(data), text=True, check=True)
prs = api('pulls?state=open&head=nico97118:' + branch)
if not prs:
    result = api('pulls', {'title': 'Update git-ez to ' + a.tag, 'head': branch, 'base': base,
                         'body': 'Install the verified official stable binary archives and manual. No Go compilation.\n\nValidate with brew audit, brew install and brew test before merging.'})
    print(result['html_url'])
else:
    print(prs[0]['html_url'])
