#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only
"""Measure a real rebase with one 540 kB text conflict per stop, offline."""

import argparse
import hashlib
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
from pathlib import Path
import statistics
import subprocess
import tempfile
import threading
import time
import zipfile


class Model(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        self.rfile.read(int(self.headers["Content-Length"]))
        number = self.server.calls // 2 + 1
        if number > self.server.stops:
            self.send_error(400)
            return
        if self.server.calls % 2 == 0:
            name = "execute"
            args = {"command": f"sed -i '/^<<<<<<< /,/^>>>>>>> /c timeout={number} retries=3' policy.txt"}
        else:
            name = "finish"
            manifest = next(self.server.audits.glob("*/run.json"))
            conflict = json.loads(manifest.read_bytes())["conflicts"][-1]
            args = {
                "rationale": "Combine both settings",
                "confidence": 0.94,
                "conflicts": [dict(conflict_id=conflict["id"], strategy="combine",
                                   rationale="Keep timeout and retries", confidence=0.77,
                                   risks=["Latency"])],
            }
        self.server.calls += 1
        tool = dict(id="call-" + name, type="function",
                    function=dict(name=name, arguments=json.dumps(args)))
        message = dict(role="assistant", content="", tool_calls=[tool])
        body = json.dumps(dict(
            id="fixture", object="chat.completion", model="fixture",
            choices=[dict(index=0, finish_reason="tool_calls", message=message)],
            usage=dict(prompt_tokens=10, completion_tokens=1)
        )).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def measure(binary, count, root, samples):
    repo = root / "repo"
    repo.mkdir()
    env = dict(PATH=os.environ["PATH"], HOME=str(root), GIT_CONFIG_NOSYSTEM="1",
               GIT_CONFIG_GLOBAL="/dev/null", GIT_EDITOR="true", LC_ALL="C",
               GIT_AUTHOR_DATE="2000-01-01T00:00:00Z", GIT_COMMITTER_DATE="2000-01-01T00:00:00Z",
               OPENAI_API_KEY="fixture-only")

    def run(*cmd):
        result = subprocess.run(cmd, env=env, cwd=repo, capture_output=True, timeout=14400)
        if result.returncode:
            raise RuntimeError(result.stderr[-2000:].decode(errors="replace"))
        return result.stdout

    def git(*args):
        return run("git", *args)

    git("init", "-qb", "main")
    git("config", "user.name", "Example")
    git("config", "user.email", "demo@example.org")
    file = repo / "policy.txt"
    pad = "unchanged configuration entry\n" * 9000

    def commit(value):
        file.write_text(pad + value + "\n" + pad)
        git("add", "policy.txt")
        git("commit", "-qm", value)

    commit("timeout=0")
    git("switch", "-qc", "topic")
    for step in range(1, count + 1):
        commit(f"timeout={step}")
    git("switch", "-q", "main")
    commit("timeout=0 retries=3")
    git("switch", "-q", "topic")
    git("config", "ez.maxFileBytes", "1000000")
    git("config", "ez.maxRounds", str(max(count, 100)))
    audits = repo / ".git/ez/audits"
    # Sample outside the provider so that pending work and atomic replacements
    # are visible too. The observed maxima are lower bounds, not exact peaks.
    done = threading.Event()
    peak = dict(files=0, directories=0, allocated_bytes=0, samples=0)

    def monitor():
        while not done.wait(0.05):
            files = directories = allocated = 0
            try:
                for base, _, names in os.walk(audits):
                    if Path(base) == audits:
                        continue
                    directories += 1
                    allocated += os.stat(base).st_blocks * 512
                    for name in names:
                        allocated += os.stat(os.path.join(base, name)).st_blocks * 512
                        files += 1
            except FileNotFoundError:
                continue  # Concurrent rename or cleanup. Skip this sample.
            peak["samples"] += 1
            peak["files"] = max(peak["files"], files)
            peak["directories"] = max(peak["directories"], directories - 1)
            peak["allocated_bytes"] = max(peak["allocated_bytes"], allocated)

    with HTTPServer(("127.0.0.1", 0), Model) as server:
        server.calls, server.stops, server.audits = 0, count, audits
        endpoint = f"http://127.0.0.1:{server.server_port}/v1/chat/completions"
        for key, value in [("provider", "openai"), ("model", "fixture"), ("endpoint", endpoint)]:
            git("config", "ez." + key, value)
        thread = threading.Thread(target=server.serve_forever)
        thread.start()
        sampler = threading.Thread(target=monitor)
        sampler.start()
        try:
            start = time.monotonic()
            run(binary, "rebase", "main", "--assume-yes")
            elapsed = time.monotonic() - start
        finally:
            done.set()
            sampler.join()
            server.shutdown()
            thread.join()
    assert server.calls == count * 2
    assert file.read_text() == pad + f"timeout={count} retries=3\n" + pad
    view = json.loads(run(binary, "audit", "conflicts", "--format=json"))
    assert len({c["id"] for c in view["conflicts"]}) == count
    assert all(c["integration"] == "advanced" and c["index_verified"] for c in view["conflicts"])
    directory = audits / view["run_id"]
    files = list(directory.rglob("*"))
    archive = root / "result.audit"
    start = time.monotonic()
    run(binary, "audit", "export", "--output", archive)
    export_time = time.monotonic() - start

    compact = directory / "evidence.audit"
    if compact.exists():
        assert {f.name for f in files} == {"report.json", "evidence.audit"}
        assert compact.read_bytes() == archive.read_bytes()
    with zipfile.ZipFile(archive) as snapshot:
        assert snapshot.testzip() is None
        names = snapshot.namelist()
        expanded = sum(entry.file_size for entry in snapshot.infolist())
        event_logs = [name for name in names if name.endswith("events.jsonl")]
        if compact.exists():
            assert event_logs == ["events.jsonl"]
        event_bytes = sum(snapshot.getinfo(name).file_size for name in event_logs)

    def detail(number, *source):
        data = json.loads(run(binary, "audit", "conflicts", str(number), "--format=json", *source))
        assert not data["diagnostics"]
        detail = data["detail"]
        assert f"+timeout={number} retries=3\n" in detail["patch_text"]
        review = detail["reviews"][0]
        assert review["proposal"]["confidence"] == 0.94
        assert review["assessment"]["confidence"] == 0.77
        assert review["assessment"]["conflict_id"] == data["conflicts"][0]["id"]
        assert detail["timeline"][0]["command_result"]["exit_code"] == 0
        return detail

    positions = sorted({1, (count + 1) // 2, count})
    latency, exported = {}, {}
    for number in range(1, count + 1) if count <= 50 else positions:
        current = detail(number)
        assert current == detail(number, "--path", archive)
        if number in positions:
            timings = [[], []]
            for sample in range(samples):
                for index in (sample % 2, 1 - sample % 2):
                    source = ("--path", archive) if index else ()
                    start = time.monotonic()
                    result = detail(number, *source)
                    timings[index].append(1000 * (time.monotonic() - start))
                    assert result == current
            for target, times in zip((latency, exported), timings):
                target[number] = dict(median_ms=statistics.median(times),
                                      p95_ms=sorted(times)[(95 * samples - 1) // 100])
    return dict(stops=count, sampled_peak=peak, storage=view["storage"], directories=sum(f.is_dir() for f in files),
                allocated_bytes=sum(f.stat().st_blocks * 512 for f in [directory] + files),
                archive_bytes=archive.stat().st_size, rebase_seconds=elapsed, export_seconds=export_time,
                reads=latency, archive_reads=exported, samples_per_position=samples,
                compact=compact.exists(), archive_entries=len(names),
                expanded_archive_bytes=expanded, expanded_event_bytes=event_bytes)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--stops", default=50, type=int)
    parser.add_argument("--samples", default=30, type=int)
    args = parser.parse_args()
    if not 1 <= args.stops <= 10000 or args.samples < 1:
        parser.error("Use 1–10000 stops and at least one sample")
    with tempfile.TemporaryDirectory(prefix="git-ez-benchmark-") as tmp:
        result = measure(args.binary.resolve(strict=True), args.stops, Path(tmp), args.samples)
        result["binary_sha256"] = hashlib.sha256(args.binary.read_bytes()).hexdigest()
        print(json.dumps(result, indent=2))
