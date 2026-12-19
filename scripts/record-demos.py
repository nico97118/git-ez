#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

"""Record the showcase and presentation demos against a local scripted model."""

import argparse
import codecs
import errno
import fcntl
import json
import os
from pathlib import Path
import pty
import select
import shlex
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Thread

ROOT = Path(__file__).resolve().parents[1]
INTERACTIVE_REBASE = ["git", "ez", "rebase", "main", "--check", "sh ./check-inventory.sh"]
CHAPTERS = {
    "Les branches main et feature": "Main and feature branches",
    "Analyse du conflit": "Conflict analysis",
    "Première proposition et échec du check": "First proposal and failed check",
    "Journaux du check": "Check logs",
    "Diff de inventory.c": "Diff for inventory.c",
    "Retour au même fichier": "Back to the same file",
    "Demande de révision": "Request a revision",
    "Proposition révisée et check réussi": "Revised proposal and passing check",
    "Diff corrigé": "Corrected diff",
    "Acceptation de la proposition": "Accept the whole proposal",
    "Échec du contrôle et révision automatique": "Failed check and automatic revision",
    "Contrôle de la proposition corrigée": "Checking the revised proposal",
    "Contrôle réussi et proposition indexée": "Check passed and proposal staged",
    "Rebase terminé": "Rebase completed",
    "Stock réservé": "Held stock",
    "Minimum de commande": "Wholesale minimum",
    "Stock disponible et minimum atteints": "Exact free stock and minimum",
    "Table des exécutions": "Execution table",
    "Sélection de l’exécution": "Select the saved execution",
    "Résumé de l’exécution": "Execution summary",
    "Retour au même audit": "Return to the same audit",
    "Deux tentatives et un diagnostic": "Two attempts and one diagnostic",
    "Conflits de l’exécution": "Conflicts in this run",
    "Résultats des deux contrôles": "Both check results",
    "Diff de résolution": "Resolution diff",
    "Accès direct aux conflits": "Open conflicts directly",
    "Chronologie du conflit": "Conflict timeline",
    "Retour au sélecteur d’audits": "Return to the audit selector",
}
CASES = (
    ("Stock réservé", (12, 10, 4, 1), 0),
    ("Minimum de commande", (12, 0, 2, 4), 0),
    ("Stock disponible et minimum atteints", (12, 7, 5, 5), 1),
)
CHECK = """set -eu
binary=$(mktemp)
trap 'rm -f "$binary"' EXIT
cc -std=c11 -Wall -Wextra -Werror main.c inventory.c -o "$binary"
check() {
    expected=$1
    shift
    actual=$("$binary" "$@")
    if [ "$actual" != "$expected" ]; then
        printf 'inventory %s: expected %s, got %s\\n' "$*" "$expected" "$actual" >&2
        exit 1
    fi
}
check 0 12 10 4 1
check 0 12 0 2 4
check 1 12 7 5 5
check 0 0 0 1 1
check 0 4 8 1 1
check 0 5 2 0 0
check 0 5 2 4 1
check 1 5 2 1 1
printf '8 inventory cases passed\\n'
"""


# Show short excerpts of the real pager input at each audit bookmark.
DEMO_PAGER = """import os, sys, textwrap
lines = sys.stdin.readlines()
if lines and 'resolution journal' in lines[0]:
    print('… (audit excerpt)')
    for line in lines:
        if '## Recorded manifest' in line:
            break
        if line.startswith(('## Attempt ', 'Status: ', 'Proposed paths:', 'validation_diagnostic:',
                            'inventory 12 ', 'feedback:', 'Validation failed')):
            sys.stdout.write(line)
elif lines and lines[0].startswith('Run ') and any(line.startswith('Attempt ') for line in lines):
    print('… (conflict excerpt)')
    diff = any(line.startswith('diff --git') for line in lines)
    timeline = any(' · direct · ' in line for line in lines)
    if diff and timeline:
        for line in lines:
            if line.startswith(('Attempt ', 'Review check', 'feedback ·', 'inventory 12 ', 'Index verified')):
                print(textwrap.fill(line, width=80, break_on_hyphens=False, break_long_words=False))
    elif diff:
        for line in lines:
            if line.startswith('Attempt '):
                break
            sys.stdout.write(line)
    else:
        sys.stdout.writelines(lines)
else:
    sys.stdout.writelines(lines)
print('Press q to return', flush=True)
with open(os.ttyname(sys.stderr.fileno())) as terminal:
    if terminal.readline().strip() != 'q':
        sys.exit(1)
"""


def sources(held=False, minimum=False, wrong=False):
    names = ["stock", *(["held"] if held else []), "requested", *(["minimum"] if minimum else [])]
    arguments = ", ".join(names)
    available_args = "stock, held" if held else "stock"
    available = (
        "stock - 0 * held" if wrong else "stock > held ? stock - held : 0" if held else "stock"
    )
    condition = "requested > 0"
    if minimum:
        condition += " && requested >= minimum"
    params = ", ".join("int " + name for name in names)
    return {
        "inventory.h": f"int reserve({params});\n",
        "inventory.c": (
            '#include "inventory.h"\n'
            f'static int available({"int stock, int held" if held else "int stock"}) '
            f'{{ return {available}; }}\n'
            f'int reserve({params}) {{\n'
            f'    return {condition} && requested <= available({available_args});\n'
            '}\n'
        ),
        "main.c": (
            '#include <stdio.h>\n#include <stdlib.h>\n#include "inventory.h"\n'
            f'/* Arguments: {arguments}. */\n'
            'int main(int argc, char **argv) {\n'
            f'    if (argc != {len(names) + 1}) return 2;\n'
            f'    printf("%d\\n", reserve({", ".join(f"atoi(argv[{i}])" for i in range(1, len(names) + 1))}));\n'
            '    return 0;\n}\n'
        ),
    }


class Fixture(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        messages = request["messages"]
        system = " ".join(
            str(message["content"]) for message in messages if message["role"] == "system"
        )
        if "submit_analysis" in system:
            name = "submit_analysis"
            args = {
                "summary": "Git stopped on three C files.",
                "intent": "Main subtracts held stock; feature adds a wholesale minimum.",
                "strategy": "Preserve both rules and update the CLI arguments.",
                "uncertainties": "",
            }
            self.server.analyzed = True
        else:
            number = self.server.proposal_step
            wrong = self.server.proposals == 0
            proposal = sources(held=True, minimum=True, wrong=wrong)
            # A revision keeps the header and caller from the first attempt.
            paths = list(proposal) if wrong else ["inventory.c"]
            if not wrong and number == 0 and not self.server.analyzed:
                self.server.received_failure = any(
                    "Previous check failed" in str(message["content"])
                    and "inventory 12 10 4 1: expected 0, got 1" in str(message["content"])
                    for message in messages
                )
            if number < 2 * len(paths):
                path = paths[number // 2]
                name, args = "read_file", {"filePath": path}
                if number % 2:
                    name, args = "write_file", {"filePath": path, "content": proposal[path]}
                self.server.proposal_step += 1
            else:
                name, args = "finish", {
                    "rationale": (
                        "Enforce the wholesale minimum and update the CLI to accept held stock."
                        if wrong else "Enforce the wholesale minimum and subtract held stock from availability."
                    ),
                    "confidence": 0.81 if wrong else 0.95,
                }
                if not self.server.analyzed:
                    mission = next(line for line in system.splitlines() if line.startswith("{") and '"conflict_ids"' in line)
                    ids = json.loads(mission)["conflict_ids"]
                    assessments = {
                        "inventory.c": (
                            ("Enforce the minimum order.", 0.81) if wrong else
                            ("Subtract held stock and enforce the minimum order.", 0.94)
                        ),
                        "inventory.h": ("Expose both held stock and minimum order in the API.", 0.98),
                        "main.c": ("Pass both quantities from the CLI to the inventory check.", 0.96),
                    }
                    args["conflicts"] = [
                        {"conflict_id": ids[path], "strategy": "combine", "rationale": reason,
                         "confidence": score, "risks": []}
                        for path, (reason, score) in assessments.items()
                    ]
                self.server.proposal_step = 0
                self.server.proposals += 1
        self.server.requests += 1
        payload = json.dumps({
            "id": "demo", "object": "chat.completion", "model": "demo-fixture",
            "choices": [{"index": 0, "finish_reason": "tool_calls", "message": {
                "role": "assistant", "content": "", "tool_calls": [{
                    "id": f"call-{self.server.requests}", "type": "function",
                    "function": {"name": name, "arguments": json.dumps(args)},
                }],
            }}],
            "usage": {"prompt_tokens": 100, "completion_tokens": 20},
        }).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)


def setup(worktree, env, endpoint, *, interactive=False):
    worktree.mkdir()

    def git(*args):
        subprocess.run(["git", *args], cwd=worktree, env=env, check=True, stdout=subprocess.DEVNULL)

    def write(files):
        for name, content in files.items():
            (worktree / name).write_text(content, encoding="utf-8")

    git("init", "--quiet", "--initial-branch=main", "--template=")
    for key, value in {
        "user.name": "Demo", "user.email": "demo@example.invalid", "commit.gpgSign": "false",
        "color.ui": "always", "ez.model": "demo-fixture", "ez.provider": "openai",
        "ez.endpoint": endpoint,
    }.items():
        git("config", key, value)
    if interactive:
        git("config", "ez.validationAttempts", "1")
    write(sources() | {"check-inventory.sh": CHECK})
    git("add", ".")
    git("commit", "--quiet", "-m", "Initial inventory service")
    git("branch", "feature")
    write(sources(held=True))
    git("commit", "--quiet", "-am", "Subtract held inventory")
    git("checkout", "--quiet", "feature")
    write(sources(minimum=True))
    git("commit", "--quiet", "-am", "Add wholesale batch minimum")


class Recording:
    def __init__(self, worktree, env):
        self.worktree = worktree
        self.env = env
        self.started = time.monotonic()
        self.events = []

    def add(self, kind, value):
        value = value.replace(str(self.worktree), "/demo/inventory")
        self.events.append([round(time.monotonic() - self.started, 3), kind, value])

    def mark(self, chapter):
        if chapter:
            self.add("m", chapter)

    def run(self, args, *, steps=(), chapter=None, expected=None):
        self.add("o", "\r\n$ " + shlex.join(args) + "\r\n")
        master, slave = pty.openpty()
        try:
            fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 90, 0, 0))
            with subprocess.Popen(
                args, cwd=self.worktree, env=self.env, stdin=slave, stdout=slave, stderr=slave,
                start_new_session=True,
            ) as child:
                deadline = time.monotonic() + 50
                output = bytearray()
                decoder = codecs.getincrementaldecoder("utf-8")()
                offset = 0
                background_queries = 0

                def read(timeout):
                    nonlocal background_queries
                    if select.select([master], [], [], timeout)[0]:
                        try:
                            chunk = os.read(master, 65536)
                        except OSError as error:
                            if error.errno == errno.EIO:
                                return False
                            raise
                        output.extend(chunk)
                        queries = output.count(b"\x1b]11;?\x07") + output.count(b"\x1b]11;?\x1b\\")
                        while background_queries < queries:
                            os.write(master, b"\x1b]11;rgb:0d0d/1111/1717\x1b\\")
                            background_queries += 1
                        text = decoder.decode(chunk)
                        if text:
                            self.add("o", text)
                        return bool(chunk)
                    return False

                try:
                    for marker, chapter_name, keys in steps:
                        while marker not in output[offset:]:
                            if child.poll() is not None or time.monotonic() >= deadline:
                                raise RuntimeError(f"Missing prompt {marker!r}:\n{output.decode(errors='replace')}")
                            read(0.1)
                        if keys is None:
                            self.mark(chapter_name)
                            offset = len(output)
                            continue
                        # Capture the end of the frame before bookmarking or sending input.
                        while read(0.04):
                            pass
                        self.mark(chapter_name)
                        # Leave time to read the diagnostic even with marker pauses disabled.
                        time.sleep(4 if chapter_name == "Journaux du check" else 0.6)
                        offset = len(output)
                        os.write(master, keys)
                    while child.poll() is None:
                        if time.monotonic() >= deadline:
                            raise TimeoutError(shlex.join(args))
                        read(0.1)
                    while read(0):
                        pass
                    if child.returncode or (expected is not None and bytes(output).strip() != expected):
                        raise RuntimeError(f"{shlex.join(args)}: {child.returncode}\n{output.decode(errors='replace')}")
                finally:
                    if child.poll() is None:
                        try:
                            os.killpg(child.pid, signal.SIGKILL)
                        except ProcessLookupError:
                            pass
                self.mark(chapter)
        finally:
            os.close(slave)
            os.close(master)


def record_rebase(rec, interactive):
    rec.add("o", "Inventory reservation CLI (C) · scripted model fixture\r\n")
    rec.run(["git", "--no-pager", "log", "--graph", "--oneline", "--all"], chapter="Les branches main et feature")
    if interactive:
        rec.run(
            INTERACTIVE_REBASE,
            steps=(
                (b"Generate proposal", "Analyse du conflit", b"\r"),
                (b"l Check logs", "Première proposition et échec du check", b"l"),
                (b"Press q to return", "Journaux du check", b"q\r"),
                (b"Tab actions", None, b"\x1b[Bv"),
                (b"Press q to return", "Diff de inventory.c", b"q\r"),
                (b"Tab actions", "Retour au même fichier", b"r"),
                (b"Revision feedback:", None, b"\x1b[200~Subtract held stock from available inventory.\x1b[201~"),
                (b"Subtract held stock from available inventory.", "Demande de révision", b"\r"),
                (b"Tab actions", "Proposition révisée et check réussi", b"\x1b[Bv"),
                (b"Press q to return", "Diff corrigé", b"q\r"),
                (b"Tab actions", "Acceptation de la proposition", b"a"),
            ),
            chapter="Rebase terminé",
        )
    else:
        rec.run(
            ["git", "ez", "rebase", "main", "--assume-yes", "--check", "sh ./check-inventory.sh"],
            steps=(
                (b"Check failed", "Échec du contrôle et révision automatique", None),
                (b"Check in progress", "Contrôle de la proposition corrigée", None),
                (b"Conflict set resolved", "Contrôle réussi et proposition indexée", None),
            ),
            chapter="Rebase terminé",
        )
    output = "".join(text for _, kind, text in rec.events if kind == "o")
    if output.count("CONFLICT (content):") != 3:
        raise RuntimeError("The demo requires three native content conflicts")
    if interactive and not all(
        line in output for line in ("Check failed (exit 1)", "expected 0, got 1", "Check passed")
    ):
        raise RuntimeError("The interactive check must fail once and pass after revision")
    for path, content in sources(held=True, minimum=True).items():
        if (rec.worktree / path).read_text() != content:
            raise RuntimeError(f"Unexpected resolution in {path}")
    rec.run(["cc", "-std=c11", "-Wall", "-Wextra", "-Werror", "main.c", "inventory.c", "-o", "inventory"])
    for label, inputs, outcome in CASES:
        rec.run(["./inventory", *map(str, inputs)], chapter=label, expected=str(outcome).encode())


def record_audit(rec):
    rec.add("o", "Audit of the automated inventory rebase\r\n")
    rec.run(["git", "--no-pager", "ez", "audit", "list"], chapter="Table des exécutions")
    rec.run(["git", "ez", "audit"], steps=(
        (b"Select an audit", "Sélection de l’exécution", b"\r"),
        (b"Press q to return", "Résumé de l’exécution", b"q\r"),
        (b"Select an audit", "Retour au même audit", b"i"),
        (b"Press q to return", "Deux tentatives et un diagnostic", b"q\r"),
        (b"Select an audit", None, b"c"),
        (b"Select a conflict", "Conflits de l’exécution", b"\r"),
        (b"Press q to return", "Résultats des deux contrôles", b"q\r"),
        (b"Select a conflict", None, b"d"),
        (b"Press q to return", "Diff de résolution", b"q\r"),
        (b"Select a conflict", None, b"\x1b"),
        (b"Select an audit", "Retour au sélecteur d’audits", b"q"),
    ))
    rec.run(["git", "ez", "audit", "conflicts"], steps=(
        (b"Select a conflict", "Accès direct aux conflits", b"t"),
        (b"Press q to return", "Chronologie du conflit", b"q\r"),
        (b"Select a conflict", None, b"q"),
    ))

    output = "".join(text for _, kind, text in rec.events if kind == "o")
    for expected in (
        "Proposal checks: 2 started, 1 passed, 1 failed",
        "Attempt 1 · automatic_retry · not_staged", '"status":"failed"',
        "inventory 12 10 4 1: expected 0, got 1",
        "Attempt 2 · automatic_accept · staged", '"status":"passed"',
    ):
        if expected not in output:
            raise RuntimeError(f"Missing audit evidence: {expected}")


def live_rebase(worktree, env, mode):
    """Run the interactive scenario with the user's terminal instead of recording it."""
    print("Inventory demo · temporary repository · scripted model", flush=True)
    subprocess.run(["git", "--no-pager", "log", "--graph", "--oneline", "--all"], cwd=worktree, env=env, check=True)
    args = INTERACTIVE_REBASE.copy()
    if mode != "auto":
        args.append("--ui=" + mode)
    print("\n$ " + shlex.join(args), flush=True)
    result = subprocess.run(args, cwd=worktree, env=env)
    if result.returncode == 0:
        result = subprocess.run(["sh", "./check-inventory.sh"], cwd=worktree, env=env)
    subprocess.run(["git", "status", "--short", "--branch"], cwd=worktree, env=env, check=True)
    return result.returncode


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--output", type=Path, default=ROOT / "docs/assets/casts.js")
    mode.add_argument("--live", nargs="?", const="auto", choices=("auto", "rich", "plain"),
                      help="Try the interactive rebase in a temporary repository without writing recordings")
    args = parser.parse_args()
    recordings = []
    with tempfile.TemporaryDirectory(prefix="git-ez-demo-") as directory:
        root = Path(directory).resolve()
        tools = root / "bin"
        tools.mkdir()
        (tools / "git-ez").symlink_to(args.binary.resolve(strict=True))
        env = {
            k: v for k, v in os.environ.items()
            if not k.startswith(("GIT_", "EZ_", "GENKIT_", "OTEL_"))
            and k not in ("OPENAI_API_KEY", "OLLAMA_API_KEY")
        }
        env.update({
            "PATH": str(tools) + os.pathsep + env["PATH"],
            "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_AUTHOR_DATE": "2000-01-01T00:00:00Z", "GIT_COMMITTER_DATE": "2000-01-01T00:00:00Z",
            "LC_ALL": "C.UTF-8",
        })
        if args.live:
            for key in ("GIT_EDITOR", "GIT_PAGER"):
                if key in os.environ:
                    env[key] = os.environ[key]
            if not any(env.get(key) for key in ("GIT_EDITOR", "VISUAL", "EDITOR")):
                env["GIT_EDITOR"] = "vim"
        else:
            pager = root / "pager.py"
            pager.write_text(DEMO_PAGER, encoding="utf-8")
            env.pop("NO_COLOR", None)
            env.update(TERM="xterm-256color", COLORTERM="truecolor", GIT_EDITOR="true",
                       GIT_PAGER=shlex.join([sys.executable, str(pager)]))
        server = ThreadingHTTPServer(("127.0.0.1", 0), Fixture)
        thread = Thread(target=server.serve_forever)
        thread.start()
        try:
            endpoint = f"http://127.0.0.1:{server.server_port}/v1/chat/completions"
            for interactive in ((True,) if args.live else (False, True)):
                server.analyzed = server.received_failure = False
                server.requests = server.proposals = server.proposal_step = 0
                worktree = root / ("interactive" if interactive else "automatic")
                setup(worktree, env, endpoint, interactive=interactive)
                if args.live:
                    return live_rebase(worktree, env, args.live)
                rec = Recording(worktree, env)
                record_rebase(rec, interactive)
                if not interactive and not server.received_failure:
                    raise RuntimeError("The second attempt did not receive the failed inventory check")
                if server.proposals != 2:
                    raise RuntimeError("Unexpected number of proposals in this demo")
                recordings.append(rec.events)
            rec = Recording(root / "automatic", env)
            record_audit(rec)
            recordings.append(rec.events)
        finally:
            server.shutdown()
            server.server_close()
            thread.join()
    header = "// Generated by scripts/record-demos.py. Shared by both pages.\n"
    chapters = json.dumps(CHAPTERS, ensure_ascii=False, indent=2)
    casts = ",\n".join(
        "  [\n" + ",\n".join("    " + json.dumps(event, ensure_ascii=False) for event in events) + "\n  ]"
        for events in recordings
    )
    args.output.write_text(f"{header}const castChapters = {chapters};\nconst casts = [\n{casts}\n];\n", encoding="utf-8")


if __name__ == "__main__":
    sys.exit(main())
