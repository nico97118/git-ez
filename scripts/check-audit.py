#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only
"""Exercise offline schema-4 consultation and native pager conventions via a PTY."""
import argparse, hashlib, json, os, pathlib, pty, select, shutil, subprocess, sys, tempfile, time
p=argparse.ArgumentParser();p.add_argument('--binary',type=pathlib.Path,required=True);p.add_argument('--evidence',type=pathlib.Path,required=True);a=p.parse_args();binary=a.binary.resolve();cases=[]
fixture=pathlib.Path(__file__).resolve().parents[1]/'internal/audit/testdata/schema-v4'
with tempfile.TemporaryDirectory(prefix='git-ez-audit-smoke-') as temporary:
 root=pathlib.Path(temporary);repo=root/'repo';repo.mkdir();bin_dir=root/"bin space's";bin_dir.mkdir();shutil.copy2(binary,bin_dir/'git-ez')
 env={k:v for k,v in os.environ.items() if not k.startswith(('GIT_','GENKIT_','OTEL_')) and k not in ('OPENAI_API_KEY','OLLAMA_API_KEY','PAGER','LESS')};env.update(HOME=str(root),PATH=str(bin_dir)+':'+env['PATH'],GIT_CONFIG_NOSYSTEM='1',GIT_CONFIG_GLOBAL='/dev/null',GENKIT_ENV='dev',GENKIT_REFLECTION_SERVER='true')
 def git(*argv):return subprocess.run(['git',*argv],cwd=repo,env=env,capture_output=True,text=True,check=True)
 git('init','-b','main');git('config','ez.provider','invalid-provider');git('config','ez.endpoint','not-an-endpoint')
 destination=repo/'.git/ez/runs/schema-v4';destination.parent.mkdir(parents=True);shutil.copytree(fixture,destination)
 before={str(p.relative_to(destination)):hashlib.sha256(p.read_bytes()).hexdigest() for p in destination.rglob('*') if p.is_file()}
 for argv in [['audit','list'],['audit','show'],['audit','show','schema']]:
  result=subprocess.run([str(binary),*argv],cwd=repo,env=env,capture_output=True,text=True,timeout=15)
  assert 'schema-v4' not in result.stdout and (result.returncode==0)==(argv[-1]=='list'),(argv,result.stdout,result.stderr)
  cases.append(dict(case='shared audit excluded from '+' '.join(argv),exit_code=result.returncode,pager_invocations=0))
 for action in ('show', 'inspect'):
  result=subprocess.run([str(binary),'audit',action,'--path',str(destination)],cwd=repo,env=env,capture_output=True,text=True,timeout=15)
  assert result.returncode==0 and 'schema-v4' in result.stdout and 'synthetic-reference-secret' not in result.stdout,(action,result.stdout,result.stderr)
  if action == 'inspect':assert 'git diff' in result.stdout and 'fixture-message' in result.stdout
  cases.append(dict(case='redirected explicit audit '+action,exit_code=0,pager_invocations=0))
 outside=root/'outside';outside.mkdir();result=subprocess.run([str(binary),'audit','show','--path',str(destination)],cwd=outside,env=env,capture_output=True,text=True,timeout=15);assert result.returncode==0 and '0.95' in result.stdout
 cases.append(dict(case='copied path outside repository without provider configuration',exit_code=0))
 no_git=dict(env,PATH='/nonexistent');result=subprocess.run([str(binary),'audit','show','--path',str(destination)],cwd=outside,env=no_git,capture_output=True,text=True,timeout=15);assert result.returncode==0 and '0.95' in result.stdout;cases.append(dict(case='explicit path without Git executable or provider configuration',exit_code=0))
 result=subprocess.run([str(binary),'audit','conflicts','1','--path',str(destination),'--format=json'],cwd=outside,env=no_git,capture_output=True,text=True,timeout=15,check=True)
 copied=json.loads(result.stdout)
 assert '+combined' in copied['detail']['patch_text'] and copied['detail']['reviews'][0]['assessment_status']=='proposal_only'
 assert not copied['diagnostics'] and '\x1b' not in result.stdout
 cases.append(dict(case='copied conflict without Git, provider, or inferred file score',exit_code=0))
 marker=root/'pager-count';pager=root/'pager.py';pager.write_text('import pathlib,sys,os\np=pathlib.Path(sys.argv[1])\np.write_text(p.read_text()+"x" if p.exists() else "x")\nsys.stdout.write(sys.stdin.read())\n')
 import shlex
 command=shlex.join([sys.executable,str(pager),str(marker)]);git('config','core.pager',command)
 def terminal(argv,expected,pager_count,environment=None,cwd=repo,ansi=None):
  marker.unlink(missing_ok=True);master,slave=pty.openpty();process=subprocess.Popen(argv,cwd=cwd,env=environment or env,stdin=subprocess.DEVNULL,stdout=slave,stderr=subprocess.PIPE);os.close(slave);chunks=[];deadline=time.monotonic()+20
  try:
   while True:
    if time.monotonic()>deadline:process.kill();raise AssertionError('pager timed out')
    if select.select([master],[],[],.1)[0]:
     try:data=os.read(master,65536)
     except OSError:break
     if not data:break
     chunks.append(data)
    elif process.poll() is not None:break
   _, stderr = process.communicate(timeout=5);code=process.returncode
  finally:os.close(master)
  output=b''.join(chunks).decode(errors='replace');assert code==0,(argv,code,output,stderr)
  if expected:assert expected in output,(argv,output)
  else:assert '# git-ez' not in output,'quitting pager replayed report'
  if ansi is not None:
   assert ('\x1b[' in output) == ansi,(argv,output)
  count=len(marker.read_text()) if marker.exists() else 0;assert count==pager_count,(argv,count,output)
  cases.append(dict(case='terminal '+' '.join(argv[1:4]),exit_code=code,pager_invocations=count))
  return output
 for options,count in [([],1),(['--no-pager'],0),(['--paginate'],1)]:terminal(['git',*options,'ez','audit','show','--path',str(destination)],'# git-ez',count)
 conflict_args = [str(binary), 'audit', 'conflicts', '1', '--view', 'diff', '--path', str(destination)]
 colors = dict(env, TERM='xterm-256color', NO_COLOR='')
 diff = terminal(conflict_args, '\x1b[32m+combined\x1b[0m', 1, colors, ansi=True)
 assert '\x1b[31m-ours\x1b[0m' in diff, diff
 terminal(conflict_args, '+combined', 1, dict(colors, NO_COLOR='1'), ansi=False)
 terminal(conflict_args, '+combined', 1, dict(colors, TERM='dumb'), ansi=False)
 terminal(conflict_args, '\x1b[32m+combined\x1b[0m', 0, dict(colors, PATH='/nonexistent'), outside, ansi=True)
 raw = terminal(conflict_args + ['--format=json'], '+combined', 0, colors, ansi=False)
 assert json.loads(raw)['detail']['patch_text'] == copied['detail']['patch_text']
 redirected = subprocess.check_output(conflict_args, cwd=repo, env=colors, text=True)
 assert '+combined' in redirected and '\x1b' not in redirected
 git('config','pager.ez','false');terminal([str(binary),'audit','show','--path',str(destination)],'# git-ez',0)
 override=dict(env,GIT_PAGER=command);terminal([str(binary),'audit','show','--path',str(destination)],'# git-ez',1,override)
 missing=dict(env,GIT_PAGER='git-ez-no-such-pager --options');terminal([str(binary),'audit','show','--path',str(destination)],'# git-ez',0,missing)
 # Force stdin pipe pressure so an early pager exit cannot silently replay the report.
 data=json.loads((destination/'run.json').read_text());data['reviews'][0]['user_feedback']='x'*200000;(destination/'run.json').write_text(json.dumps(data))
 quitting=dict(env,GIT_PAGER='exit 0');terminal([str(binary),'audit','show','--path',str(destination)],None,0,quitting)
 # Consultation itself never rewrote evidence; only this explicit fixture edit differs.
 after={str(p.relative_to(destination)):hashlib.sha256(p.read_bytes()).hexdigest() for p in destination.rglob('*') if p.is_file()};assert all(after[k]==v for k,v in before.items() if k!='run.json')
with tempfile.TemporaryDirectory(prefix='git-ez-audit-ci-') as temporary:
    root = pathlib.Path(temporary)
    repo = root / 'repo'
    repo.mkdir()
    env['HOME'] = str(root)
    env['PATH'] = str(binary.parent) + ':' + os.environ['PATH']

    def run(cwd, *argv, code=0):
        result = subprocess.run(['git', *argv], cwd=cwd, env=env, capture_output=True, text=True, timeout=30)
        assert result.returncode == code, (argv, result.returncode, result.stdout, result.stderr)
        return result.stdout.strip()

    def report(cwd, *args):
        selector = list(args)
        selector.insert(1 if args and not args[0].startswith('-') else 0, 'show')
        return json.loads(run(cwd, 'ez', 'audit', *selector, '--format=json'))

    def invocation(cwd, operation, label, *extra, code=0):
        handoff = root / label
        run(cwd, 'ez', operation, 'feature', '--run-id-file', str(handoff), *extra, code=code)
        run_id = handoff.read_text().strip()
        saved = report(cwd, run_id)
        summary = saved['execution_summary']
        assert summary['execution_id'] == run_id and summary['outcome']['exit_code'] == code, saved
        assert summary['outcome']['integration_completed'], saved
        assert saved['audit_path'] is None and summary['llm']['usage']['total_tokens']['value'] == 0, saved
        assert report(cwd)['execution_summary']['execution_id'] == run_id
        cases.append(dict(case=label, exit_code=code, run_id=run_id))
        return saved

    run(repo, 'init', '-b', 'main')
    run(repo, 'config', 'user.name', 'Test')
    run(repo, 'config', 'user.email', 'test@example.invalid')
    run(repo, 'config', 'commit.gpgSign', 'false')
    run(repo, 'config', 'ez.model', 'unused-fixture')
    run(repo, 'commit', '--allow-empty', '-m', 'base')
    base = run(repo, 'rev-parse', 'HEAD')
    run(repo, 'checkout', '-b', 'feature')
    (repo / 'feature.txt').write_text('feature\n')
    run(repo, 'add', 'feature.txt')
    run(repo, 'commit', '-m', 'feature')
    run(repo, 'checkout', 'main')
    for operation in ('merge', 'rebase', 'cherry-pick'):
        run(repo, 'reset', '--hard', base)
        main = invocation(repo, operation, 'native-' + operation)
        assert main['schema_version'] == 2 and 'final_validation' not in main
    linked = root / 'linked'
    run(repo, 'worktree', 'add', '-b', 'linked', str(linked), base)
    clean = invocation(linked, 'merge', 'unused-proposal-check', '--check', 'false')
    assert clean['execution_summary']['validation']['executions'] == 0 and clean['unmerged_paths'] == 0, clean
    linked_id = clean['execution_summary']['execution_id']
    main_id = main['execution_summary']['execution_id']
    assert report(repo)['execution_summary']['execution_id'] == main_id
    assert json.loads(run(repo, '-C', str(linked), 'ez', 'audit', 'show', '--format=json'))['execution_summary']['execution_id'] == linked_id
    assert linked_id in run(linked, 'ez', 'audit', 'show', '--format=text')
    assert linked_id in run(linked, 'ez', 'audit')
    assert report(linked, linked_id[:8]) == report(linked, linked_id)
    assert json.loads(run(linked, 'ez', 'audit', linked_id[:8], '--format=json')) == report(linked)
    runs = json.loads(run(linked, 'ez', 'audit', 'list', '--format=json'))
    assert runs['schema_version'] == 1 and len(runs['runs']) == 1
    row = runs['runs'][0]
    assert row['id'] == linked_id and row['conflict_count'] == 0 and not row['has_journal']
    assert json.loads(run(linked, 'ez', 'audit', linked_id[:8], 'conflicts', '--format=json'))['conflicts'] == []
    cases.append(dict(case='JSON list, abbreviated ID and native empty conflicts'))
    listing = run(linked, 'ez', 'audit', 'list')
    assert linked_id in listing and main_id not in listing, listing
    run(linked, 'ez', 'audit', main_id, 'show', '--format=json', code=2)
    cases.append(dict(case='linked worktrees isolate latest and exact lookups'))
    moved = root / 'moved'
    run(repo, 'worktree', 'move', str(linked), str(moved))
    assert report(moved)['execution_summary']['execution_id'] == linked_id
    cases.append(dict(case='latest survives a worktree move'))
    handoff = root / 'unused-proposal-check'
    run(moved, 'ez', 'merge', 'feature', '--run-id-file', str(handoff), code=2)
    assert handoff.read_text().strip() == linked_id
    cases.append(dict(case='handoff refuses to replace an existing ID'))
    archive = root / 'native.audit'
    assert run(moved, 'ez', 'audit', 'export', '--output', str(archive)) == str(archive)
    exported = report(root, '--path', str(archive))
    assert exported['execution_summary']['execution_id'] == linked_id and exported['audit_path'] is None
    run(moved, 'ez', 'audit', linked_id, 'export', '--output', str(archive), code=2)
    cases.append(dict(case='compressed native audit opens offline and export protects existing files'))
    color_env = {**env, 'TERM': 'xterm-256color', 'NO_COLOR': '', 'GIT_PAGER': 'cat'}
    list_args = [str(binary), 'audit', 'list']
    show_args = [str(binary), 'audit', 'show']
    status = '\x1b[32msuccess\x1b[0m'
    table = terminal(list_args, status, 0, color_env, moved, ansi=True)
    plain_table = table.replace('\x1b[1m', '').replace('\x1b[32m', '').replace('\x1b[0m', '')
    header, row = plain_table.splitlines()
    assert row.startswith(linked_id) and header.index('Status') == row.index('success'), plain_table
    assert header.index('Checkout') == row.index(str(linked.resolve())), plain_table
    terminal(show_args, status, 0, color_env, moved, ansi=True)
    terminal(list_args, linked_id, 0, dict(color_env, NO_COLOR='1'), moved, ansi=False)
    terminal(list_args, linked_id, 0, dict(color_env, TERM='dumb'), moved, ansi=False)
    terminal(list_args, linked_id, 0, dict(color_env, TERM=''), moved, ansi=False)
    marker = root / 'pager-count'
    pager_env = dict(color_env, GIT_PAGER=f'printf x >> {shlex.quote(str(marker))}; cat')
    terminal(list_args, status, 1, pager_env, moved, ansi=True)
    raw = terminal(list_args + ['--format=json'], linked_id, 0, pager_env, moved, ansi=False)
    assert json.loads(raw)['runs'][0]['id'] == linked_id
    redirected = subprocess.run(list_args, cwd=moved, env=color_env, capture_output=True, text=True, check=True)
    assert linked_id in redirected.stdout and '\x1b' not in redirected.stdout
    tty_archive = root / 'tty.audit'
    export = terminal([str(binary), 'audit', 'export', '--output', str(tty_archive)], str(tty_archive),
                      0, color_env, moved, ansi=False)
    assert export.strip() == str(tty_archive)
    open_args = show_args + ['--path', str(tty_archive)]
    terminal(open_args, status, 0, color_env, root, ansi=True)
    tty_json = terminal(open_args + ['--format=json'], linked_id, 0, color_env, root, ansi=False)
    assert json.loads(tty_json)['execution_summary']['execution_id'] == linked_id
    terminal([str(binary), '--help'], '\x1b[1musage:', 0, color_env, root, ansi=True)
a.evidence.parent.mkdir(parents=True,exist_ok=True);a.evidence.write_text(json.dumps(dict(binary_sha256=hashlib.sha256(binary.read_bytes()).hexdigest(),real_model_requests=0,cases=cases),indent=2)+'\n');print(json.dumps(dict(audit_cases=len(cases),failures=0)))
