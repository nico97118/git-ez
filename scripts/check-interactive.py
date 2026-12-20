#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only
"""Smoke-test the installed interactive CLI with local scripted native protocols."""
import argparse, errno, fcntl, hashlib, http.server, json, os, pathlib, pty, re, select, shlex, signal, struct, subprocess, sys, tempfile, termios, threading, time, types, zipfile
p=argparse.ArgumentParser();p.add_argument('--binary',type=pathlib.Path,required=True);p.add_argument('--evidence',type=pathlib.Path,required=True);p.add_argument('--vim',help='Use this Vim executable for the edit case');p.add_argument('--context-pager',help='Use this pager command for the conflict context case');a=p.parse_args()
binary=a.binary.resolve();results=[]
sgr = re.compile(rb'\x1b\[([0-9;:]*)m')

def audit_manifest(directory, interrupted=False):
    audits = directory / '.git/ez/audits'
    if interrupted:
        assert not any(audits.glob('*/evidence.audit'))
        manifest, = audits.glob('*/run.json')
        return manifest
    archive, = audits.glob('*/evidence.audit')
    assert {p.name for p in archive.parent.iterdir()} == {'report.json', 'evidence.audit'}
    root = zipfile.Path(archive)
    assert root.root.testzip() is None
    assert not any(name.startswith('analysis-') or '/event-' in name or '/command-' in name
                   for name in root.root.namelist())
    return root / 'run.json'

def section(raw, span):
    start = span['offset']
    value = raw[start:start + span['length']]
    assert value.endswith(b'\n') and hashlib.sha256(value).hexdigest() == span['sha256']
    return value

def packed(directory, entry, stream):
    record = json.loads(section((directory / stream).read_bytes(), entry['record']))
    assert record['id'] == entry['artifacts'] and record['stop_id'] == entry['stop_id']
    return record

def rich_run(argv, directory, env, steps, background=None):
    """Drive the inline forms only after the current prompt has rendered."""
    master, slave = pty.openpty()
    output = bytearray()
    position = 0
    queries = 0

    def read():
        nonlocal queries
        output.extend(os.read(master, 65536))
        requests = output.count(b'\x1b]11;?\x07') + output.count(b'\x1b]11;?\x1b\\')
        while background is not None and queries < requests:
            os.write(master, b'\x1b]11;rgb:' + background + b'\x1b\\')
            queries += 1

    def seen(marker):
        frame = output[position:]
        if isinstance(marker, bytes):
            return marker in sgr.sub(b'', frame)
        return marker.search(frame)

    try:
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 32, 90, 0, 0))
        original = termios.tcgetattr(slave)
        with subprocess.Popen(argv, cwd=directory, env=env, stdin=slave, stdout=slave, stderr=slave) as child:
            try:
                deadline = time.monotonic() + 60
                for marker, keys in steps:
                    while not seen(marker):
                        assert child.poll() is None and time.monotonic() < deadline, (marker, output.decode(errors='replace'))
                        if select.select([master], [], [], .1)[0]:
                            read()
                    position = len(output)
                    # Pace input so it does not race the next form's terminal setup.
                    time.sleep(.6)
                    if callable(keys):
                        keys(child, slave)
                    else:
                        os.write(master, keys)
                while child.poll() is None:
                    assert time.monotonic() < deadline, (argv, output.decode(errors='replace'))
                    if select.select([master], [], [], .1)[0]:
                        read()
                while select.select([master], [], [], 0)[0]:
                    read()
                restored = termios.tcgetattr(slave)
                if sys.platform == 'darwin':
                    # The Darwin tty may mark canonical input pending again.
                    restored[3] &= ~termios.PENDIN
                    original[3] &= ~termios.PENDIN
                assert restored == original, (original, restored)
                return types.SimpleNamespace(returncode=child.returncode,
                                             stdout='', stderr=output.decode(errors='replace'),
                                             background_queries=queries)
            finally:
                if child.poll() is None:
                    child.kill()
    finally:
        os.close(slave)
        os.close(master)

def resize_prompt(child, slave):
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 24, 45, 0, 0))
    child.send_signal(signal.SIGWINCH)

with tempfile.TemporaryDirectory(prefix='git-ez-interactive-smoke-') as temporary:
 root=pathlib.Path(temporary)
 bin_dir=root/'bin';bin_dir.mkdir();(bin_dir/'git-ez').symlink_to(binary)
 env={k:v for k,v in os.environ.items() if not k.startswith(('GIT_','GENKIT_','OTEL_')) and k not in ('OPENAI_API_KEY','OLLAMA_API_KEY','LOCAL_MODEL_API_KEY','OPENROUTER_API_KEY','NO_COLOR')}
 # Exercise actual terminal echo and restoration, not just captured text.
 for mode in ('plain', 'rich'):
    config = root / ('setup-' + mode + '.gitconfig')
    setup_env = dict(env, TERM='xterm-256color', GIT_CONFIG_GLOBAL=str(config), GIT_CONFIG_NOSYSTEM='1')
    key = b'fixture-setup-secret'
    argv = [str(binary), 'setup', '--global', '--ui=' + mode]
    edit = (b'Save these settings', b'\x1b[A\r' if mode == 'rich' else b'e\r')
    steps = [
        (b'Ollama', b'\r'), (b'Model ID', b'fixture\r'), edit,
        (b'What would you like to change', b'\x1b[B\x1b[B\r' if mode == 'rich' else b'a\r'),
        (b'Environment variable (recommended)', b'\x1b[B\r' if mode == 'rich' else b'g\r'),
    ]
    interrupted = rich_run(argv, root, setup_env, steps + [
        (b'API key (hidden input', lambda child, _: child.send_signal(signal.SIGINT)),
    ])
    assert interrupted.returncode == 130 and not config.exists()
    results.append({'action': 'setup-interrupt-' + mode, 'exit_code': 130, 'result': 'passed'})
    result = rich_run(argv, root, setup_env, steps + [
        (b'API key (hidden input', key + b'\r'),
        edit,
        (b'What would you like to change', b'\x1b[B\x1b[B\x1b[B\r' if mode == 'rich' else b'o\r'),
        (b'Context window [', b'32768\r'),
        (b'Max output tokens [', b'32768\r'),
        (b'between 1 and 32767', b'4096\r'),
        (b'Reasoning', b'\x1b[B\r' if mode == 'rich' else b'y\r'),
        (b'Save these settings', b'\x1b[A\x1b[A\r' if mode == 'rich' else b's\r'),
        (b'live probe', b'\r'),
    ])
    assert result.returncode == 0 and key.decode() not in result.stderr
    assert key in config.read_bytes()
    def setting(name):
        return subprocess.check_output(['git', 'config', '--file', str(config), '--get', name],
                                       cwd=root, env=setup_env, text=True).strip()
    assert setting('ez.modelContextTokens') == '32768'
    assert setting('ez.modelMaxOutputTokens') == '4096'
    assert json.loads(setting('ez.requestOptions')) == {'reasoning': True}
    results.append({'action': 'setup-masked-' + mode, 'exit_code': 0, 'result': 'passed'})
 pager_fixture = root / 'pager-fixture.py'
 pager_fixture.write_text("""import os, sys
diff = sys.stdin.read()
if sys.argv[1] == 'logs':
    sys.stdout.write(diff)
    if diff.startswith('Check logs'):
        assert os.environ['LESS'] == 'R'
        print('Reading check logs', flush=True)
        with open(os.ttyname(sys.stderr.fileno())) as terminal:
            assert terminal.readline().strip() == 'q'
    sys.exit(0)
if sys.argv[1] == 'plain-views':
    if 'Git conflict context' in diff:
        for name in ('file.txt', 'shipping.txt'):
            for side in ('ours', 'theirs'):
                assert f'diff --git a/base/{name} b/{side}/{name}' in diff, diff
        scope = 'all conflicts'
    else:
        assert '+combined' in diff and '+delivery rule 096' in diff and '+shipping policy' in diff, diff
        scope = 'all files'
else:
    assert (chr(27) + '[32m+combined' in diff) == (sys.argv[1] == 'color'), diff
    assert chr(92) + 'u001b' not in diff, diff
    assert '+combined' in diff and '+delivery rule 096' in diff, diff
    scope = 'all files' if '+shipping policy' in diff else 'one file'
    if scope == 'one file':
        assert 'shipping.txt' not in diff, diff
print('Pager received ' + scope, flush=True)
with open(os.ttyname(sys.stderr.fileno())) as terminal:
    assert terminal.readline().strip() == 'q'
if scope == 'one file':
    sys.exit(7)
""")
 context_pager = root / 'context-pager.py'
 context_pager.write_text("""import os, sys
patch = sys.stdin.read()
for side, content in [('ours', 'main'), ('theirs', 'feature')]:
    assert f'b/{side}/file.txt' in patch and f'+{content}' in patch, patch
    if sys.argv[1] == 'add-add':
        assert 'This file is absent from the base.' in patch and '--- /dev/null' in patch, patch
    else:
        assert f'diff --git a/base/file.txt b/{side}/file.txt' in patch and '-base' in patch, patch
print('Conflict context rendered', flush=True)
with open(os.ttyname(sys.stderr.fileno())) as terminal:
    assert terminal.readline().strip() == 'q'
""")
 editor_fixture = root / 'editor-fixture.py'
 editor_fixture.write_text("""import pathlib, sys
path = pathlib.Path(sys.argv[1])
assert path.name == 'shipping.txt' and path.parent.name.startswith('git-ez-edit-'), path
print('Editor ready', flush=True)
command = input().strip()
if command:
    path.write_text(command + chr(10))
""")
 long_proposal = 'combined\n' + ''.join(f'delivery rule {n:03}\n' for n in range(1, 97))
 env.update(HOME=str(root),GIT_CONFIG_GLOBAL='/dev/null',GIT_CONFIG_NOSYSTEM='1',GIT_EDITOR='true',GENKIT_ENV='prod',TERM='xterm-256color',PATH=str(bin_dir)+':'+env['PATH'])
 for provider in ('openai','ollama'):
  plain_cases = ('accept','quit','revise','eof','validation','interrupt','arbitration','arbitration-eof','arbitration-answer','analysis-arbitration-answer','analysis-arbitration-quit', 'plain-views')
  theme_cases = ('rich-theme-light', 'rich-theme-dark', 'rich-theme-no-color') if provider == 'openai' else ()
  fallback_cases = ('auto-dumb', 'auto-unset', 'auto-stderr') if provider == 'openai' else ()
  for case in (*plain_cases, 'plain-logs', *fallback_cases, 'rich-arbitration-answer', 'rich-quit', 'rich-interrupt', 'rich-inspect', 'rich-edit', 'rich-context', 'rich-failed', 'rich-low-confidence', *theme_cases):
   action = case.removeprefix('rich-')
   piped_validation = case == 'validation' and provider == 'ollama'
   directory=root/(provider+'-'+case);directory.mkdir();requests=[]
   class Model(http.server.BaseHTTPRequestHandler):
    def log_message(self,*args):pass
    def do_POST(self):
     request=json.loads(self.rfile.read(int(self.headers['Content-Length'])));requests.append(request);number=len(requests)
     if number==1:
      name='submit_analysis'
      arguments={
       'summary':'Both branches changed file.txt.',
       'intent':'Each branch supplies a different message.',
       'strategy':'Combine both messages.',
       'uncertainties':'',
      }
      if action.startswith('analysis-arbitration'):
       del arguments['strategy']
       arguments['arbitration']={'kind':'undetermined_intent','ours_intent':'Reject excess orders.','theirs_intent':'Policy unspecified.','reason':'The policy requires clarification.','question':'Should excess orders be accepted?'}
     elif action.startswith('arbitration') and number==4:
      name='request_arbitration'
      arguments={'kind':'conflicting_intents','ours_intent':'Reject backorders.','theirs_intent':'Allow backorders.','reason':'These policies are mutually exclusive.','question':'Should backorders be allowed?'}
      if case == 'rich-arbitration-answer':
       arguments['options'] = [{'label':'Reject excess orders', 'instruction':'Keep strict inventory.', 'consequence':'Orders beyond stock will be rejected.'}]
     elif action.startswith('arbitration') and number in (2,3):
      name='read_file' if number==2 else 'write_file'
      arguments={'filePath':'file.txt'}
      if number==3:arguments['content']='partial proposal\n'
     elif action=='arbitration-answer' and number==5:
      name='finish'
      arguments={'rationale':'Applied the terminal decision.','confidence':.95}
     elif action=='accept' and number in (2,3):
      name='execute'
      arguments={'command':('git status --short' if number==2 else "printf 'private diagnostic payload'; printf 'diagnostic stderr' >&2; exit 7")}
     elif action in ('inspect', 'edit', 'plain-views') and number in (4, 5):
      name = 'read_file' if number == 4 else 'write_file'
      arguments = {'filePath': 'shipping.txt'}
      if number == 5:
       arguments['content'] = 'shipping policy\n'
     else:
      start = 4 if action == 'accept' or (action in ('inspect', 'edit', 'plain-views') and number >= 6) else 2
      proposal,phase=divmod(number-start,3)
      name=('read_file','write_file','finish')[phase];arguments={'filePath':'file.txt'}
      if phase==1:
       arguments['content'] = long_proposal if action in ('inspect', 'edit', 'plain-views') else 'bad\n' if action in ('validation', 'revise') and proposal==0 else 'combined\n'
      if phase==2:arguments={'rationale':'Preserve both branch intents; independent checks requested where configured.','confidence':.95}
     if provider=='ollama':response={'model':'fixture','done':True,'done_reason':'stop','message':{'role':'assistant','content':'','tool_calls':[{'function':{'name':name,'arguments':arguments}}]},'prompt_eval_count':10,'eval_count':1}
     else:response={'id':'fixture','object':'chat.completion','model':'fixture','choices':[{'index':0,'finish_reason':'tool_calls','message':{'role':'assistant','content':'','tool_calls':[{'id':'call-'+str(number),'type':'function','function':{'name':name,'arguments':json.dumps(arguments)}}]}}],'usage':{'prompt_tokens':10,'completion_tokens':1}}
     payload=json.dumps(response).encode();self.send_response(200);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(payload)));self.end_headers();self.wfile.write(payload)
   server=http.server.HTTPServer(('127.0.0.1',0),Model);thread=threading.Thread(target=server.serve_forever,daemon=True);thread.start()
   def git(*argv,check=True):return subprocess.run(['git',*argv],cwd=directory,env=env,capture_output=True,text=True,check=check).stdout.strip()
   try:
    git('init','-b','main');git('config','user.name','Test');git('config','user.email','test@example.invalid');git('config','commit.gpgSign','false')
    file = directory / 'file.txt'
    add_add = action == 'context' and provider == 'ollama'
    initial = directory / 'unrelated.txt' if add_add else file
    initial.write_text('base\n')
    git('add', initial.name)
    if action == 'plain-views':
     shipping = directory / 'shipping.txt'
     shipping.write_text('base shipping\n')
     git('add', shipping.name)
    git('commit', '-m', 'base')
    git('checkout', '-b', 'feature')
    file.write_text('feature\n')
    git('add', file.name)
    if action == 'plain-views':
     shipping.write_text('feature shipping\n')
     git('add', shipping.name)
    git('commit', '-m', 'feature')
    git('checkout', 'main')
    file.write_text('main\n')
    git('add', file.name)
    if action == 'plain-views':
     shipping.write_text('main shipping\n')
     git('add', shipping.name)
    git('commit', '-m', 'main')
    if action in ('inspect', 'edit'):
     shipping = directory / 'shipping.txt'
     shipping.write_text('old policy\n')
     git('add', 'shipping.txt')
     git('commit', '-m', 'shipping policy')
    git('-c','merge.conflictStyle=diff3','merge','--no-autostash','--no-edit',git('rev-parse','feature'),check=False);index=git('ls-files','--stage','-z');git('merge','--abort')
    git('config','ez.model','fixture');git('config','ez.provider',provider);suffix='/v1/chat/completions' if provider=='openai' else '/api/chat';git('config','ez.endpoint',f'http://127.0.0.1:{server.server_port}'+suffix)
    answers='\n'+{'accept':'a\n','quit':'q\n','revise':'r\nkeep both intents\na\n','eof':'','validation':'l\nr\nfix the proposal\na\n','arbitration':'q\n','arbitration-eof':'','arbitration-answer':'g\nKeep strict inventory\na\n','analysis-arbitration-answer':'g\nKeep strict inventory\na\n','analysis-arbitration-quit':'q\n'}.get(action, '')
    handoff=root/(provider+'-'+case+'.id')
    argv=[str(binary),'merge','feature','--run-id-file',str(handoff)]
    if action=='validation':
     git('config','ez.validationAttempts','1')
     argv+=['--check','printf check-feedback && grep -qx combined file.txt']
    elif action == 'inspect':
     git('config', 'color.pager', 'false')
     git('config', 'color.diff', 'auto' if provider == 'openai' else 'always')
     argv += ['--check', 'true']
    elif action == 'edit':
     argv += ['--check', 'grep -q policy shipping.txt']
     if provider == 'ollama':
      git('config', 'ez.minConfidence', '0.99')
    elif action in ('failed', 'plain-logs'):
     git('config', 'ez.validationAttempts', '1')
     argv += ['--check', "printf 'Inventory test failed\\n'; seq 30; exit 1"]
    elif action == 'low-confidence' or case in theme_cases:
     git('config', 'ez.minConfidence', '0.99')
    if case in fallback_cases:
     if case == 'auto-stderr':
      master, slave = pty.openpty()
      try:
       os.write(master, b'q\n')
       result = subprocess.run(argv, cwd=directory, env=env, stdin=slave, capture_output=True, text=True, timeout=60)
      finally:
       os.close(slave)
       os.close(master)
     else:
      fallback_env = dict(env, TERM='dumb')
      if case == 'auto-unset':
       del fallback_env['TERM']
      result = rich_run(argv, directory, fallback_env, [(b'Choice:', b'q\r')])
     assert result.returncode == 1 and len(requests) == 1, result.stderr
     assert '[q] Stop assistance' in result.stderr and 'Next step' not in result.stderr, result.stderr
     assert git('ls-files', '--stage', '-z') == index
     results.append({'provider':provider,'action':case,'exit_code':1,'actual_scripted_model_requests':1,'proposals':0,'result':'passed','current_conflict_state_preserved':True})
     continue
    if case.startswith('rich-'):
     steps = [(b'Generate proposal', b'\r')]
     if action == 'arbitration-answer':
      steps += [
       (b'Enter an instruction', b'\x1b[A\r'),
       (b'Instruction (empty to return):', '\x1b[200~Keep strict inventory — café\nRespect both intents\x1b[201~'.encode()),
       (b'Respect both intents', b'\r'),
       (b'Tab actions', b'a'),
      ]
     elif action == 'inspect':
      steps += [
       (b'Tab actions', b'\r'),
       (b'Pager received all files', b'q\r'),
       (b'Tab actions', b'\x1b[Bv'),
       (b'Pager received one file', b'q\r'),
       (b'Tab actions', b'\t'),
       ('❯ [a] Accept both files'.encode(), b'\r'),
      ]
     elif action == 'context':
      rendered = b'theirs/file.txt' if a.context_pager else b'Conflict context rendered'
      quit_pager = b'q' if a.context_pager else b'q\r'
      steps += [
       (b'Tab actions', b'\x1b[Bc'),
       (rendered, quit_pager),
       (b'Proposed files', b'c'),
       (rendered, quit_pager),
       (b'Tab actions', b'a'),
      ]
     elif action == 'edit':
      editor_ready = b'Editor ready'
      discard, invalid, valid = b'\r', b'blocked\r', b'revised policy\r'
      if a.vim:
       discard = b':q!\r'
       invalid = b'ccblocked\x1b:wq\r'
       valid = b'ccrevised policy\x1b:wq\r'
      steps += [
       (b'Tab actions', b'\x1b[B\x1b[Be'),
       (editor_ready, discard),
       (b'Tab actions', b'e'),
       (editor_ready, invalid),
       (b'Tab actions', b'e'),
       (editor_ready, valid),
       (b'Tab actions', b'a'),
      ]
     elif action == 'failed':
      steps += [
       (b'l Check logs', b'\r'),
       (b'l Check logs', b'l'),
       # A key dismissing inline output must never reach the approval menu.
       (b'End of check logs', b'a') if provider == 'openai' else (b'Reading check logs', b'q\r'),
       (b'l Check logs', b'\t'),
       ('❯ [r] Revise with feedback'.encode(), b'a'),
      ]
     elif action == 'low-confidence' or case in theme_cases:
      steps += [
       (b'Tab actions', b'\t'),
       ('❯ [r] Revise with feedback'.encode(), b'a'),
      ]
     elif action == 'interrupt':
      steps.append((b'Accept 1 file', lambda child, _: child.send_signal(signal.SIGINT)))
     else:
      steps += [(b'Accept 1 file', resize_prompt), (b'Accept 1 file', b'\x04')]
     rich_env = dict(env, NO_COLOR='1')
     if action == 'inspect':
      rich_env['GIT_PAGER'] = shlex.join([sys.executable, str(pager_fixture), 'plain' if provider == 'openai' else 'color'])
     if action == 'failed':
      rich_env.pop('LESS', None)
      rich_env['GIT_PAGER'] = 'cat' if provider == 'openai' else shlex.join([sys.executable, str(pager_fixture), 'logs'])
     if action == 'context':
      rich_env['GIT_PAGER'] = a.context_pager or shlex.join([
       sys.executable, str(context_pager), 'add-add' if add_add else 'shared-base'])
      rich_env['LESS'] = '-R'
      rich_env['LESSHISTFILE'] = '-'
      rich_env['DELTA_PAGER'] = 'less -R'
     if action == 'edit':
      editor = [a.vim, '-Nu', 'NONE', '-i', 'NONE', '-n', '-c', 'echo "Editor ready"'] if a.vim else [sys.executable, str(editor_fixture)]
      rich_env['GIT_EDITOR'] = shlex.join(editor)
     background = None
     if case in theme_cases:
      background = b'ffff/ffff/ffff' if action == 'theme-light' else b'1010/1010/1010'
      rich_env['COLORTERM'] = 'truecolor'
      if action != 'theme-no-color':
       rich_env.pop('NO_COLOR')
       rgb = b'0;104;121' if action == 'theme-light' else b'101;213;232'
       accent = rb'\x1b\[[0-9;]*38;2;' + rgb + rb'(?:;[0-9]+)*m'
       focused_accent = accent + '❯ '.encode() + rb'(?:\x1b\[[0-9;]*m)*'
       steps[0] = (re.compile(focused_accent + b'Generate proposal'), b'\r')
       steps[1] = (re.compile(focused_accent + b'All files'), b'\t')
      git('config', 'color.ui', 'false')
     # Exercise the default through inspection, cancellation and editing as well as explicit modes.
     if case in theme_cases:
      argv.append('--ui=auto')
     elif provider == 'ollama':
      argv.append('--ui=rich')
     result = rich_run(argv, directory, rich_env, steps, background)
    elif action == 'plain-logs':
     pager = 'cat' if provider == 'openai' else 'git-ez-missing-pager'
     result = rich_run([*argv, '--ui=plain'], directory, dict(env, NO_COLOR='1', GIT_PAGER=pager), [
      (b'Choice:', b'\r'),
      (b'[l] Check logs', b'l\r'),
      (b'Press Enter to return to review.', b'\r'),
      (b'[l] Check logs', b'q\r'),
     ])
     assert result.returncode == 1 and len(requests) == 4, result.stderr
     assert result.stderr.index('30\r\n') < result.stderr.index('End of check logs'), result.stderr
     assert git('ls-files', '--stage', '-z') == index
     results.append({'provider':provider,'action':case,'exit_code':1,'actual_scripted_model_requests':4,'proposals':1,'result':'passed','current_conflict_state_preserved':True})
     continue
    elif action == 'plain-views':
     plain_env = dict(env, NO_COLOR='1',
                      GIT_PAGER=shlex.join([sys.executable, str(pager_fixture), 'plain-views']))
     steps = [
      (b'Choice:', b'\r'),
      (b'[c] View conflict', b'v\r'),
      (b'Pager received all files', b'q\r'),
      (b'[c] View conflict', b'c\r'),
      (b'Pager received all conflicts', b'q\r'),
      (b'[c] View conflict', b'a\r'),
     ]
     result = rich_run([*argv, '--ui=plain'], directory, plain_env, steps)
    elif action=='interrupt':
     child=subprocess.Popen(['git','ez',*argv[1:]],cwd=directory,env=env,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,start_new_session=True)
     output=bytearray();deadline=time.monotonic()+60
     child.stdin.write(b'\n');child.stdin.flush()
     while (b'Review proposed resolution' not in output or output.count(b'Choice:\n') < 2) and time.monotonic()<deadline:
      readable,_,_=select.select([child.stdout],[],[],.1)
      if readable:
       data=os.read(child.stdout.fileno(),65536)
       if not data:break
       output.extend(data)
     assert b'Review proposed resolution' in output and output.count(b'Choice:\n') >= 2,(provider,output)
     child.send_signal(signal.SIGINT);child.wait(timeout=15);tail,_=child.communicate();output.extend(tail)
     result=types.SimpleNamespace(returncode=child.returncode,stdout=output.decode(errors='replace'),stderr='')
    elif action == 'accept' or piped_validation:
     # Attach stderr only: Git stdout and scripted answers still use pipes.
     master, slave = pty.openpty()
     chunks = []
     def drain():
      while True:
       try:
        data = os.read(master, 65536)
       except OSError as error:
        if error.errno == errno.EIO:
         return
        raise
       if not data:
        return
       chunks.append(data)
     run_env = dict(env)
     if piped_validation:
      # Detect a pager launch without waiting for input from the controlling terminal.
      run_env['GIT_PAGER'] = 'echo unexpected-pager; cat'
     if provider=='ollama':
      run_env['NO_COLOR']='1'
     try:
      if provider == 'ollama':
       argv.append('--ui=rich')
      with subprocess.Popen(argv,cwd=directory,env=run_env,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=slave,text=True) as child:
       os.close(slave)
       slave = None
       reader = threading.Thread(target=drain, daemon=True)
       reader.start()
       try:
        stdout, _ = child.communicate(answers, timeout=60)
       except subprocess.TimeoutExpired:
        child.kill()
        child.communicate()
        raise
       finally:
        reader.join(timeout=5)
       assert not reader.is_alive(), provider
      result=types.SimpleNamespace(returncode=child.returncode,stdout=stdout,stderr=b''.join(chunks).decode().replace('\r\n','\n'))
     finally:
      if slave is not None:
       os.close(slave)
      os.close(master)
    else:result=subprocess.run(argv,cwd=directory,env=env,input=answers,text=True,capture_output=True,timeout=60)
    if case in theme_cases:
     raw = result.stderr.encode()
     presentation = sgr.sub(b'', raw).decode()
     assert result.returncode == 0 and len(requests) == 4, presentation
     assert file.read_text() == 'combined\n' and git('status', '--porcelain') == '', presentation
     assert '❯ All files' in presentation and '❯ [r] Revise with feedback' in presentation, presentation
     assert 'below 99% auto threshold' in presentation, presentation
     if action == 'theme-no-color':
      assert result.background_queries == 0, raw
      assert not re.search(rb'(?:^|;)(?:[34][0-8]|9[0-7]|10[0-7])(?:;|:|$)', b';'.join(sgr.findall(raw))), raw
      assert b'\x1b[1mProposed files' in raw, raw
     else:
      assert result.background_queries >= 2, raw
      # Only the current selection uses the adaptive cyan accent.
      for title in (b'Next step', b'Proposed files', b'Review actions'):
       assert b'\x1b[1m' + title in raw, (title, raw)
       assert not re.search(accent + re.escape(title), raw), (title, raw)
      for focused in (b'Generate proposal', b'All files', b'[r] Revise with feedback'):
       assert re.search(focused_accent + re.escape(focused), raw), (focused, raw)
     results.append({'provider':provider,'action':case,'exit_code':0,'actual_scripted_model_requests':len(requests),'proposals':1,'result':'passed','current_conflict_state_preserved':False})
     continue
    if case.startswith('rich-'):
     result.stderr = sgr.sub(b'', result.stderr.encode()).decode()
    if case == 'plain-views':
     presentation = result.stderr
     assert result.returncode == 0 and len(requests) == 6, presentation
     assert file.read_text() == long_proposal and shipping.read_text() == 'shipping policy\n', presentation
     assert git('status', '--porcelain') == '', presentation
     assert 'file.txt  +97 -1' in presentation and 'shipping.txt  +1 -1' in presentation, presentation
     assert presentation.count('[c] View conflict') == 3, presentation
     assert presentation.count('2 conflicted files · Check: not requested') == 2, presentation
     assert presentation.count('[a] Accept both files') == 3, presentation
     assert presentation.index('file.txt  +97 -1') < presentation.index('Pager received all files'), presentation
     assert presentation.index('Pager received all files') < presentation.index('Pager received all conflicts'), presentation
     assert presentation.count('Review proposed resolution') == 1, presentation
     assert presentation.count('Model: fixture · Reported confidence: 95%') == 1, presentation
     assert presentation.index('Check: not requested') < presentation.index('file.txt  +97 -1'), presentation
     assert presentation.count('Model summary') == 1 and 'How should git-ez proceed?' not in presentation.split('Review proposed resolution', 1)[1], presentation
     assert 'Proposed diff:' not in presentation, presentation
     results.append({'provider':provider,'action':case,'exit_code':0,'actual_scripted_model_requests':len(requests),'proposals':1,'result':'passed','current_conflict_state_preserved':False})
     continue
    if case == 'rich-context':
     presentation = result.stderr
     assert result.returncode == 0 and len(requests) == 4, presentation
     assert file.read_text() == 'combined\n' and git('status', '--porcelain') == '', presentation
     assert presentation.count('❯ file.txt') >= 2, presentation
     if a.context_pager:
      assert 'ours/file.txt' in presentation and 'theirs/file.txt' in presentation, presentation
      assert ('This file is absent from the base.' in presentation) == add_add, presentation
     else:
      assert presentation.count('Conflict context rendered') == 2, presentation
     results.append({'provider':provider,'action':case,'exit_code':0,'actual_scripted_model_requests':len(requests),'proposals':1,'result':'passed','current_conflict_state_preserved':False})
     continue
    if case == 'rich-edit':
     presentation = result.stderr
     assert result.returncode == 0 and len(requests) == 6, presentation
     assert shipping.read_text() == 'revised policy\n' and git('status', '--porcelain') == '', presentation
     assert presentation.count('Check passed') == 2, presentation
     assert presentation.count('Check failed (exit 1)') == 1, presentation
     assert presentation.count('Model summary') == 1, presentation
     assert 'Review revision 2 · shipping.txt' in presentation and 'Review revision 3 · shipping.txt' in presentation, presentation
     warning = 'Before edits · Model: fixture · Reported confidence: 95% · below 99% auto threshold'
     assert presentation.count(warning) == (2 if provider == 'ollama' else 0), presentation
     manifest = audit_manifest(directory)
     records = json.loads(manifest.read_text())['reviews']
     assert [record['application'] for record in records] == ['not_staged', 'not_staged', 'staged'], records
     for i, contents in enumerate(('shipping policy', 'blocked', 'revised policy')):
      record = records[i]
      base = manifest.parent
      proposal = packed(base, record, 'proposals.jsonl')
      files = proposal['files']['files.json']
      assert not (base / record['artifacts']).exists()
      def patch_text(ref):
       path = base / ref['file'] if ref['scope']=='run' else base / 'artifacts' / proposal['blobs'][ref['file']]
       raw = path.read_bytes()
       assert hashlib.sha256(raw).hexdigest() == ref['sha256']
       return raw.decode()
      patch = ''.join(patch_text(f['patch']) for f in files)
      assert '+' + contents + '\n' in patch, patch
      if i:
       assert record['parent_review_id'] == records[i-1]['id'] and 'resolution' not in record, records
       edit = proposal['files']['decision.json']
       assert edit['parent_review_id'] == records[i-1]['id'] and 'confidence' not in edit, edit
       assert record['origin'] == 'user_edit' and record['parent_artifacts'] == records[i-1]['artifacts'], records
     results.append({'provider':provider,'action':case,'exit_code':0,'actual_scripted_model_requests':len(requests),'proposals':len(records),'result':'passed','current_conflict_state_preserved':False})
     continue
    if case == 'rich-inspect':
     presentation = result.stderr
     assert result.returncode == 0 and len(requests) == 6, presentation
     assert file.read_text() == long_proposal and git('status','--porcelain') == '', presentation
     summary = presentation.index('Model summary')
     validation = presentation.index('Check passed')
     check_command = presentation.index('/bin/sh -c true', validation)
     confidence = presentation.index('Model: fixture · Reported confidence: 95%')
     inspect = presentation.index('Proposed files')
     single = presentation.index('Pager received one file')
     assert 'Cannot display proposal diff: Pager exited with status 7' in presentation[single:], presentation
     complete = presentation.index('Pager received all files')
     assert validation < check_command < confidence < summary < inspect < complete < single < presentation.rindex('Proposed files'), presentation
     assert '❯ All files' in presentation[:complete], presentation
     assert '❯ [a] Accept both files' in presentation, presentation
     assert 'file.txt  +97 -1  conflict' in presentation and 'shipping.txt  +1 -1  supporting' in presentation, presentation
     assert presentation.count('Pager received ') == 2, presentation
     assert 'Proposed diff:' not in presentation[:inspect], presentation
     results.append({'provider':provider,'action':case,'exit_code':0,'actual_scripted_model_requests':len(requests),'proposals':1,'result':'passed','current_conflict_state_preserved':False})
     continue
    if case == 'rich-low-confidence':
     presentation = result.stderr
     assert result.returncode == 0 and len(requests) == 4, presentation
     warning = 'Model: fixture · Reported confidence: 95% · below 99% auto threshold'
     assert presentation.index(warning) < presentation.index('Accept 1 file'), presentation
     assert '❯ All files' in presentation and '❯ [r] Revise with feedback' in presentation, presentation
     assert file.read_text() == 'combined\n' and git('status', '--porcelain') == '', presentation
     results.append({'provider':provider,'action':case,'exit_code':0,'actual_scripted_model_requests':len(requests),'proposals':1,'result':'passed','current_conflict_state_preserved':False})
     continue
    if case == 'rich-failed':
     presentation = result.stderr
     assert presentation.count('End of check logs') == (1 if provider == 'openai' else 0), presentation
     assert presentation.count('Reading check logs') == (1 if provider == 'ollama' else 0), presentation
     assert result.returncode == 0 and len(requests) == 4, presentation
     assert file.read_text() == 'combined\n' and git('status', '--porcelain') == '', presentation
     assert 'Check failed (exit 1)' in presentation and 'Inventory test failed' in presentation, presentation
     assert '❯ All files' in presentation and 'Accept 1 file despite failed check' in presentation, presentation
     assert '❯ [r] Revise with feedback' in presentation, presentation
     assert presentation.index('❯ All files') < presentation.index('diff --git a/file.txt b/file.txt'), presentation
     assert presentation.replace('\r\n', '\n').index('diff --git a/file.txt b/file.txt') < presentation.replace('\r\n', '\n').index('Check logs\n  Command:'), presentation
     assert 'Merge completed successfully.' in presentation, presentation
     assert presentation.splitlines().count('30') == 1, presentation
     results.append({'provider':provider,'action':case,'exit_code':result.returncode,'actual_scripted_model_requests':len(requests),'proposals':1,'result':'passed','current_conflict_state_preserved':False})
     continue
    if case in ('rich-quit', 'rich-interrupt'):
     assert result.returncode == (130 if action == 'interrupt' else 1), result.stderr
     assert len(requests) == 4 and git('ls-files','--stage','-z') == index, result.stderr
     if action == 'quit':
      manifest = audit_manifest(directory, interrupted=True)
      assert json.loads(manifest.read_text())['status'] == 'interrupted'
      assert 'Resolution stopped by user' in result.stderr, result.stderr
      assert result.stderr.index('Check: not requested') < result.stderr.index('Accept 1 file'), result.stderr
      assert 'Proposal ready for review' not in result.stderr, result.stderr
     results.append({'provider':provider,'action':case,'exit_code':result.returncode,'actual_scripted_model_requests':len(requests),'proposals':1,'result':'passed','current_conflict_state_preserved':True})
     continue
    if action.startswith('analysis-arbitration'):
     presentation=result.stdout+result.stderr
     success=action=='analysis-arbitration-answer'
     assert result.returncode==(0 if success else 1) and len(requests)==(4 if success else 1),(provider,result)
     assert 'Should excess orders be accepted?' in presentation,presentation
     assert ('Review proposed resolution' in presentation)==success,presentation
     if success:
      assert 'Keep strict inventory' in json.dumps(requests[1]['messages']),requests[1]
      assert file.read_bytes()==b'combined\n' and git('status','--porcelain')=='',(provider,presentation)
     else:
      assert git('ls-files','--stage','-z')==index,(provider,presentation)
     manifest = audit_manifest(directory, interrupted=not success)
     run = json.loads(manifest.read_text())
     if not success:
      assert run['status'] == 'interrupted', run
     assert len(run['arbitrations'])==1 and run['arbitrations'][0]['origin']=='analysis',run
     assert run['arbitrations'][0]['disposition']==('answered' if success else 'abandoned'),run
     results.append({'provider':provider,'action':case,'exit_code':result.returncode,'actual_scripted_model_requests':len(requests),'proposals':int(success),'result':'passed','current_conflict_state_preserved':not success})
     continue
    if action in ('arbitration','arbitration-eof'):
     presentation=result.stdout+result.stderr
     assert result.returncode==1 and len(requests)==4,(provider,result)
     assert 'Should backorders be allowed?' in presentation,presentation
     assert 'Review proposed resolution' not in presentation,presentation
     assert file.read_bytes()==b'partial proposal\n' and git('ls-files','--stage','-z')==index,(provider,presentation)
     assert git('rev-parse','MERGE_HEAD')==git('rev-parse','feature')
     report=json.loads(git('ez','audit',handoff.read_text().strip(),'show','--format=json'))
     assert report['execution_summary']['outcome']['status']=='interrupted',report
     results.append({'provider':provider,'action':case,'exit_code':result.returncode,'actual_scripted_model_requests':len(requests),'proposals':0,'result':'passed','current_conflict_state_preserved':True})
     continue
    if action=='arbitration-answer':
     presentation=result.stdout+result.stderr
     assert result.returncode==0 and len(requests)==5,(provider,result)
     assert 'Should backorders be allowed?' in presentation and 'Review proposed resolution' in presentation,presentation
     if case == 'rich-arbitration-answer':
      assert 'Reject excess orders' in presentation and 'Orders beyond stock will be rejected.' in presentation, presentation
      assert '[1] Reject excess orders' not in presentation and 'Decision required:' not in presentation, presentation
     expected = 'Keep strict inventory — café\nRespect both intents' if case.startswith('rich-') else 'Keep strict inventory'
     tool_responses = [json.loads(message['content']) for message in requests[-1]['messages'] if message['role'] == 'tool']
     assert {'terminal_user_instruction': expected} in tool_responses, tool_responses
     assert file.read_bytes()==b'partial proposal\n' and git('status','--porcelain')=='',(provider,presentation)
     report=json.loads(git('ez','audit',handoff.read_text().strip(),'show','--format=json'))
     assert report['execution_summary']['outcome']['status']=='success',report
     results.append({'provider':provider,'action':case,'exit_code':result.returncode,'actual_scripted_model_requests':len(requests),'proposals':1,'result':'passed','current_conflict_state_preserved':False})
     continue
    if action == 'accept' and provider == 'openai':
     assert '\x1b[1mModel analysis\x1b[0m' in result.stderr, result.stderr
     assert '\x1b[33mConflict detected' in result.stderr, result.stderr
     assert 'file.txt  \x1b[32m+1\x1b[0m \x1b[31m-1\x1b[0m' in result.stderr, result.stderr
    else:
     assert all(code not in result.stderr for code in ('\x1b[0m','\x1b[1m','\x1b[31m','\x1b[32m','\x1b[33m')), result.stderr
    presentation=result.stdout+result.stderr
    assert '[v] View diff' in presentation and 'Proposed diff:' not in presentation, presentation
    assert f'Model: fixture ({provider})' in presentation, presentation
    assert 'Preparing conflict analysis' in presentation and 'Resolution attempt 1 · Preparing proposal' in presentation, presentation
    for activity in (
     f'Model for conflict analysis: fixture ({provider})',
     'Checked the submitted conflict analysis',
     f'Model for resolution proposal: fixture ({provider})',
     'Read "file.txt"',
     'Edited "file.txt"',
     'Checked the submitted resolution',
    ):
     assert activity not in presentation,(provider,action,activity,presentation)
    if action=='accept':
     assert '\x1b[2K  Waiting for model response · request 1 (0s)' in result.stderr, result.stderr
     assert 'Git status finished (exit 0)' in presentation
     assert 'Diagnostic command finished (exit 7)' in presentation
     assert 'private diagnostic payload' not in presentation
    elif not piped_validation:
     assert 'Waiting for model response' not in presentation
    assert 'Applying or investigating resolution' not in presentation
    assert 'filePath' not in presentation and 'read_file' not in presentation
    assert 'Agent confidence:' not in presentation,(provider,action,presentation)
    analysis_title='Model analysis'
    review_title='Review proposed resolution'
    assert analysis_title in presentation and review_title in presentation,(provider,action,presentation)
    assert presentation.index(analysis_title)<presentation.index(review_title),(provider,action,presentation)
    if action!='interrupt':assert analysis_title not in result.stdout and review_title not in result.stdout and 'Choice:\n' in result.stderr,(provider,action,result.stdout,result.stderr)
    if action=='validation':
     assert 'unexpected-pager' not in presentation and 'End of check logs' not in presentation, presentation
     first_review=presentation.split(review_title,2)[1]
     assert 'Check failed (exit 1)\n  check-feedback' in first_review, first_review
     assert 'git-ez: Validation failed.' not in presentation and 'Validating resolution' not in presentation, presentation
     assert first_review.index('Check failed') < first_review.index('file.txt  +1 -1') < first_review.index('Accept 1 file'), first_review
     assert '[a] Accept 1 file despite failed check' in first_review and '[r] Revise  [q] Stop' in first_review
     assert '[l] Check logs' in first_review and 'Check logs\n  Command:' in first_review
    success=action in ('accept','revise','validation');assert result.returncode==(-signal.SIGINT if action=='interrupt' else 0 if success else 1),(provider,action,result.stdout,result.stderr)
    assert len(requests)==(7 if action in ('revise','validation') else 6 if action=='accept' else 4),(provider,action,len(requests))
    if success:assert git('status','--porcelain')=='' and file.read_text()=='combined\n'
    else:
     assert file.read_text()=='combined\n' and git('ls-files','--stage','-z')==index,(provider,action,file.read_bytes(),index,git('ls-files','--stage','-z'),result.stdout,result.stderr)
     assert 'left in their current state' in presentation,presentation
    manifest = audit_manifest(directory, interrupted=action in ('interrupt', 'quit'))
    run = json.loads(manifest.read_text())
    reviews = run['reviews']
    assert len(reviews) == (2 if action in ('revise', 'validation') else 1)
    if action!='interrupt':
     run_id=handoff.read_text().strip();assert run_id==run['id']
     report=json.loads(git('ez','audit',run_id,'show','--format=json'));summary=report['execution_summary']
     if action == 'quit':
      assert run['status'] == reviews[-1]['status'] == summary['outcome']['status'] == 'interrupted'
     expected_path = manifest if action == 'quit' else pathlib.Path(manifest.root.filename)
     assert pathlib.Path(report['audit_path']).resolve() == expected_path.resolve(), report
     assert summary['execution_id']==run_id and summary['outcome']['exit_code']==result.returncode,report
     assert summary['outcome']['integration_completed']==success and summary['conflicts']['resolved_by_llm']==int(success),report
     assert summary['llm']['model_calls']==len(requests),report
     assert json.loads(git('ez','audit','show','--format=json'))['execution_summary']['execution_id']==run_id
    audit_dir=manifest.parent
    sessions=run['sessions'];assert len(sessions)==len(reviews)+1
    for session in sessions:
     if 'record' in session:
      entry=packed(audit_dir,session,'sessions.jsonl')
      raw=section((audit_dir/'events.jsonl').read_bytes(),entry['events'])
      assert not (audit_dir/entry['id']).exists()
      assert all(json.loads(line)['session_id']==entry['id'] for line in raw.splitlines())
     else:
      assert action=='interrupt', (action,session,result.stderr)
      raw=(audit_dir/session['artifacts']/'events.jsonl').read_bytes();assert raw.endswith(b'\n')
     events=[json.loads(line) for line in raw.split(b'\n')[:-1]]
     assert [event['sequence'] for event in events]==list(range(1,len(events)+1))
     if action=='interrupt':assert not list(audit_dir.rglob('event-*.json')) and not list(audit_dir.rglob('command-*.std*'))
    if action=='accept':
     archive=root/(provider+'.audit')
     git('ez','audit',run_id,'export','--output',str(archive))
     offline=subprocess.run([str(binary),'audit','show','--path',str(archive),'--format=json'],cwd=root,env=env,capture_output=True,text=True,check=True)
     assert json.loads(offline.stdout)['execution_summary']['execution_id']==run_id
     detail=subprocess.run([str(binary),'audit','conflicts','1','--path',str(archive),'--format=json'],cwd=root,env=env,capture_output=True,text=True,check=True)
     assert json.loads(detail.stdout)['detail']['analyses'],detail.stdout
     assert (audit_dir/'analysis.jsonl').is_file()
     assert archive.read_bytes()==pathlib.Path(report['audit_path']).read_bytes()
     with zipfile.ZipFile(archive) as exported:
      captured=[]
      for session in sessions:
       entry=packed(audit_dir,session,'sessions.jsonl')
       assert exported.read('events.jsonl')==(audit_dir/'events.jsonl').read_bytes()
       event_bytes=section(exported.read('events.jsonl'),entry['events'])
       commands=[event['data'] for event in map(json.loads,event_bytes.splitlines()) if event['event']=='command_finished']
       if commands:
        assert len(commands)==2 and 'stderr' not in commands[0]
        stderr=commands[1]['stderr'];assert stderr=={'file':'stderr','offset':0,'length':len(b'diagnostic stderr')}
        err_path='artifacts/'+entry['blobs']['stderr']
        assert exported.read(err_path)==(audit_dir/err_path).read_bytes()==b'diagnostic stderr'
        out_path='artifacts/'+entry['blobs']['stdout']
        output=exported.read(out_path);assert output==(audit_dir/out_path).read_bytes()
        position=0
        for command in commands:
         span=command['stdout'];assert span['file']=='stdout' and span['offset']==position
         position+=span['length'];captured.append(output[span['offset']:position])
        assert position==len(output)
      assert len(captured)==2 and b'file.txt' in captured[0] and captured[1]==b'private diagnostic payload'
    results.append({'provider':provider,'action':case,'exit_code':result.returncode,'actual_scripted_model_requests':len(requests),'proposals':len(reviews),'result':'passed','current_conflict_state_preserved':not success})
   finally:server.shutdown();server.server_close();thread.join()
 # Reuse a completed assisted run and create a newer native-only report.
 directory = root / 'openai-accept'
 assisted_id = (root / 'openai-accept.id').read_text().strip()
 native_id_file = root / 'audit-native.id'
 subprocess.run([str(binary), 'merge', 'feature', '--run-id-file', str(native_id_file)],
                cwd=directory, env=env, capture_output=True, check=True)
 native_id = native_id_file.read_text().strip()
 audit_pager = root / 'audit-pager.py'
 audit_pager.write_text("""import os, sys
report = sys.stdin.read()
ids = [value for value in sys.argv[1:] if value in report]
assert len(ids) == 1, report
view = 'summary' if 'Audit ID:' in report else 'details'
print('Audit pager received ' + view + ' ' + ids[0], flush=True)
with open(os.ttyname(sys.stderr.fileno())) as terminal:
    assert terminal.readline().strip() == 'q'
""")
 pager = shlex.join([sys.executable, str(audit_pager), assisted_id, native_id])
 with_pager = dict(env, GIT_PAGER=pager, NO_COLOR='1')
 assisted_marker = ('Audit pager received summary ' + assisted_id).encode()
 native_marker = ('Audit pager received summary ' + native_id).encode()
 details_marker = ('Audit pager received details ' + assisted_id).encode()
 listing=json.loads(subprocess.check_output([str(binary),'audit','list','--format=json'],cwd=directory,env=env))
 assert [(r['id'],r['has_journal'],r['conflict_count']) for r in listing['runs']]==[(native_id,False,0),(assisted_id,True,1)],listing
 result = rich_run([str(binary), 'audit'], directory, with_pager, [
     (assisted_id[:8].encode(), b'i\x1b[Bi'),
     (details_marker, b'q\r'),
     (b'Select an audit', b'\r'),
     (assisted_marker, b'q\r'),
     (b'Select an audit', b'\x1b[A\r'),
     (native_marker, b'q\r'),
     (b'Select an audit', b'q'),
 ])
 assert result.returncode == 0 and result.stderr.count(assisted_marker.decode()) == 1 and result.stderr.count(details_marker.decode()) == 1, result.stderr
 assert result.stderr.count(native_marker.decode()) == 1, result.stderr
 results.append({'action': 'audit-browse', 'exit_code': 0, 'result': 'passed'})
 result = rich_run([str(binary), 'audit'], directory, with_pager, [
     (assisted_id[:8].encode(), b'\x1b[Bc'),
     (b'Select a conflict', b'd'),
     (details_marker, b'q\r'),
     (b'Select a conflict', b't'),
     (details_marker, b'q\r'),
     (b'Select a conflict', b'\x1b'),
     (b'Select an audit', b'q'),
 ])
 assert result.returncode == 0 and result.stderr.count(details_marker.decode()) == 2, result.stderr
 results.append({'action':'audit-conflicts-back','exit_code':0,'result':'passed'})
 conflicts = [str(binary), 'audit', assisted_id[:8], 'conflicts']
 result = rich_run(conflicts, directory, with_pager, [
     (b'Select a conflict', b'\r'), (details_marker, b'q\r'), (b'Select a conflict', b'q'),
 ])
 assert result.returncode == 0 and result.stderr.count(details_marker.decode()) == 1, result.stderr
 results.append({'action':'audit-conflicts-direct','exit_code':0,'result':'passed'})
 direct = dict(with_pager, GIT_PAGER='cat')
 for args, settings in [(['--ui=plain'], direct), (['--ui=rich'], dict(direct, TERM='dumb'))]:
    result = rich_run(conflicts + args, directory, settings, [])
    assert result.returncode == 0 and '#1  file.txt' in result.stderr and 'Select a conflict' not in result.stderr, result.stderr
 listing = subprocess.check_output(conflicts + ['--ui=rich'], cwd=directory, env=with_pager, text=True)
 assert '#1  file.txt' in listing and '\x1b' not in listing, listing
 result = rich_run(conflicts + ['--format=json'], directory, with_pager, [])
 assert result.returncode == 0 and json.loads(result.stderr)['run_id'] == assisted_id, result.stderr
 results.append({'action':'audit-conflicts-noninteractive','exit_code':0,'result':'passed'})
 result = rich_run([str(binary), 'audit', 'list'], directory, dict(with_pager, GIT_PAGER='cat'), [])
 assert result.returncode == 0 and assisted_id in result.stderr and 'Select an audit' not in result.stderr, result.stderr
 results.append({'action': 'audit-list', 'exit_code': 0, 'result': 'passed'})
 for argv, label in ((['audit', 'list', '--ui=plain'], 'ID'),
                     (['audit', 'list', '--ui=rich'], 'ID'),
                     (['audit'], 'Audit ID:')):
    text = subprocess.check_output([str(binary), *argv], cwd=directory, env=env, text=True)
    assert label in text and 'Select an audit' not in text, text
 result = rich_run([str(binary), 'audit'], directory, dict(env, NO_COLOR='1'), [
     (b'Select an audit', b'\x04'),
 ])
 assert result.returncode == 0 and 'Audit ID:' not in result.stderr, result.stderr
 results.append({'action': 'audit-quit', 'exit_code': 0, 'result': 'passed'})
a.evidence.parent.mkdir(parents=True,exist_ok=True);a.evidence.write_text(json.dumps({'binary_sha256':hashlib.sha256(binary.read_bytes()).hexdigest(),'real_model_requests':0,'cases':results},indent=2)+'\n');print(json.dumps({'installed_interactive_cases':len(results),'failures':0}))
