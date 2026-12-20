#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only
"""Qualify direct and actual Git-extension cancellation using synthetic validation."""
from http.server import ThreadingHTTPServer
from threading import Thread
import runpy
import argparse,fcntl,hashlib,json,os,pathlib,pty,select,shlex,signal,subprocess,sys,tempfile,termios,time
p=argparse.ArgumentParser();p.add_argument('--binary',type=pathlib.Path,required=True);p.add_argument('--evidence',type=pathlib.Path,required=True);a=p.parse_args();binary=a.binary.resolve();cases=[]
# Reuse the scripted conflict and local tool calls from the automatic demo.
fixture = runpy.run_path(str(pathlib.Path(__file__).with_name("record-demos.py")))


def verify_recovery(repo, git, report_path, report):
    # The interrupted check was evaluating a deliberately incorrect proposal.
    proposed = fixture["sources"](held=True, minimum=True, wrong=True)
    assert set(git("diff", "--name-only", "--diff-filter=U").stdout.splitlines()) == set(proposed)
    assert git("rev-parse", "MERGE_HEAD").stdout == git("rev-parse", "main").stdout
    for name, content in proposed.items():
        assert (repo / name).read_text() == content, name

    # Finish manually with the provider offline and verify the exact staged tree.
    corrected = fixture["sources"](held=True, minimum=True)
    for name, content in corrected.items():
        (repo / name).write_text(content)
    git("add", "--", *corrected)
    tree = git("write-tree").stdout
    git("-c", "core.editor=true", "ez", "merge", "--continue")
    assert git("rev-parse", "HEAD^{tree}").stdout == tree
    assert not git("status", "--porcelain").stdout
    resumed = json.loads(git("ez", "audit", "show", "--format=json").stdout)
    summary = resumed["execution_summary"]
    assert summary["execution_id"] != report["execution_summary"]["execution_id"]
    assert summary["operation"]["continuation"] and summary["outcome"]["integration_completed"]
    assert resumed["audit_path"] is None and summary["validation"]["executions"] == 0
    assert json.loads(report_path.read_text()) == report


with tempfile.TemporaryDirectory(prefix='git-ez-signal-')as temporary:
 root=pathlib.Path(temporary);bindir=root/'bin';bindir.mkdir();(bindir/'git-ez').symlink_to(binary)
 env={k:v for k,v in os.environ.items()if not k.startswith(('GIT_','GENKIT_','OTEL_'))and not k.endswith(('API_KEY','API_TOKEN'))};env.update(HOME=str(root),PATH=str(bindir)+':'+env['PATH'],GIT_CONFIG_NOSYSTEM='1',GIT_CONFIG_GLOBAL='/dev/null',GENKIT_ENV='prod',TERM='xterm',NO_COLOR='1')
 for mode in ['direct','direct-term','git-parent','git-terminal']:
  direct = mode in ('direct', 'direct-term')
  repo=root/mode
  def git(*args):return subprocess.run(['git',*args],cwd=repo,env=env,capture_output=True,text=True,check=True,timeout=30)
  server=ThreadingHTTPServer(("127.0.0.1",0),fixture["Fixture"])
  server.analyzed=False
  server.requests=server.proposals=server.proposal_step=0
  thread=Thread(target=server.serve_forever,daemon=True)
  fixture["setup"](repo,env,f"http://127.0.0.1:{server.server_port}/v1/chat/completions")
  git('config','color.ui','never')
  before=git("rev-parse","HEAD").stdout
  ready=root/(mode+'-ready');late=root/(mode+'-late');helper='import pathlib,time;pathlib.Path('+repr(str(ready))+').write_text("ready");time.sleep(1.5);pathlib.Path('+repr(str(late))+').write_text("late")'
  args=([str(binary)] if direct else ['git','ez'])+['merge','main','--assume-yes','--check','exec '+shlex.quote(sys.executable)+' -B -c '+shlex.quote(helper)]
  master=slave=None
  if mode=='git-terminal':
   master,slave=pty.openpty();original_terminal=termios.tcgetattr(master)
   def control_terminal():os.setsid();fcntl.ioctl(0,termios.TIOCSCTTY,0)
   child=subprocess.Popen(args,cwd=repo,env=env,stdin=slave,stdout=slave,stderr=slave,preexec_fn=control_terminal);os.close(slave)
  else:child=subprocess.Popen(args,cwd=repo,env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,start_new_session=True)
  # Start serving after the PTY child has forked and acquired its terminal.
  thread.start()
  output=bytearray()
  for _ in range(750):
   if ready.exists():break
   if child.poll()is not None:raise RuntimeError((mode,'early exit'))
   if master is not None and select.select([master],[],[],.02)[0]:output.extend(os.read(master,65536))
   else:time.sleep(.02)
  assert ready.exists() and server.proposals==1,(mode,server.proposals,output)
  if master is None:
   child.send_signal(signal.SIGTERM if mode == 'direct-term' else signal.SIGINT)
   stdout,stderr=child.communicate(timeout=15)
  else:
   os.write(master,b'\x03');deadline=time.monotonic()+15
   while time.monotonic()<deadline:
    available,_,_=select.select([master],[],[],.1)
    if available:
     try:data=os.read(master,65536)
     except OSError:break
     if not data:break
     output.extend(data)
    elif child.poll()is not None:break
   child.wait(timeout=2)
   assert termios.tcgetattr(master)==original_terminal,'terminal attributes changed'
   os.close(master);stdout=output.decode(errors='replace');stderr=''
   assert '\x1b[2K' in stdout and '\x1b[3' not in stdout,(mode,stdout)
  server.shutdown();thread.join();server.server_close()
  time.sleep(1.7);unmerged=bool(git('ls-files','-u').stdout);stopped=not late.exists();audit=subprocess.run([str(binary),'audit','list'],cwd=repo,env=env,capture_output=True,text=True)
  assert stopped and unmerged and git("rev-parse","HEAD").stdout==before,(mode,stdout,stderr);assert child.returncode!=0,(mode,stdout,stderr)
  if direct:assert child.returncode==1,(stdout,stderr)
  else:assert child.returncode==-signal.SIGINT,(mode,child.returncode,stdout,stderr)
  assert 'waitpid' not in stdout+stderr,(mode,stdout,stderr)
  if master is None:assert 'Check in progress' in stderr and 'git-ez:' not in stdout and '\x1b' not in stderr,(mode,stdout,stderr)
  assert 'completed successfully' not in stdout+stderr,(mode,stdout,stderr)
  assert audit.returncode==0 and not audit.stderr,audit
  report_path,=(repo/'.git/ez/audits').glob('*/report.json')
  report=json.loads(report_path.read_text())
  summary=report['execution_summary']
  assert summary['execution_id'] in audit.stdout and summary['validation']['interrupted']==1,report
  assert report['audit_path'] and not summary['outcome']['integration_completed'],report
  assert summary['outcome']['status'] == 'interrupted', summary
  verify_recovery(repo, git, report_path, report)
  cases.append(dict(mode=mode,manual_continuation=True,exit_code=child.returncode,stdout=stdout,stderr=stderr,managed_child_stopped=stopped,unmerged=unmerged,persistent_audit=True))
a.evidence.parent.mkdir(parents=True,exist_ok=True);a.evidence.write_text(json.dumps(dict(binary_sha256=hashlib.sha256(binary.read_bytes()).hexdigest(),git=subprocess.check_output(['git','--version'],text=True).strip(),cases=cases,real_model_requests=0),indent=2)+'\n');print(json.dumps(cases))
