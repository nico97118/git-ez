// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/options"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestRebaseMultipleStopsAndEmptyResolution(t *testing.T) {
	for _, policy := range []string{"", "drop", "keep", "stop"} {
		t.Run(policy, func(t *testing.T) {
			g, f := fixture(t)
			testutil.Commit(t, g, "file.txt", "second\n", "second")
			if policy != "" {
				text := "main\n"
				f.Edits["file.txt"] = &text
			}
			e := newEngine(t, g, f)
			var progress bytes.Buffer
			e.Report = terminal.New(&progress, terminal.Default, "")
			r, err := e.Run(context.Background(), engine.Request{Operation: "rebase", Target: "main", Rebase: options.Rebase{Empty: policy}})
			if policy == "stop" {
				if err == nil || r.Integrated || len(f.Calls) != 1 {
					t.Fatal(r, err)
				}
				return
			}
			if err != nil || !r.Integrated || len(f.Calls) != 2 {
				t.Fatal(r, err, len(f.Calls))
			}
			if r.ConflictSets != 2 || r.ConflictFiles != 2 || r.ResolutionTime <= 0 || strings.Count(progress.String(), progressPrefix(terminal.Resolved)) != 2 {
				t.Fatal(r, progress.String())
			}
			if policy == "keep" && testutil.Must(t, g, "rev-list", "--count", "main..HEAD") != "2" {
				t.Fatal("empty commits not retained")
			}
			if policy == "drop" && r.ResultOID != testutil.Must(t, g, "rev-parse", "main") {
				t.Fatal("empty commits not dropped")
			}
		})
	}
}
func TestRebaseOntoAndKeepBase(t *testing.T) {
	for _, keep := range []bool{false, true} {
		t.Run(map[bool]string{true: "keep-base", false: "onto"}[keep], func(t *testing.T) {
			g, f := fixture(t)
			base := testutil.Must(t, g, "rev-parse", "main~1")
			testutil.Must(t, g, "checkout", "-b", "old", base)
			old := testutil.Commit(t, g, "old.txt", "old\n", "old")
			testutil.Must(t, g, "checkout", "-b", "topic")
			testutil.Commit(t, g, "topic.txt", "topic\n", "topic")
			q := engine.Request{Operation: "rebase", Target: "old"}
			if keep {
				q.Target = "main"
				q.Rebase.KeepBase = options.Enabled
			} else {
				onto := "main"
				q.Onto = &onto
			}
			r := run(t, newEngine(t, g, f), q)
			if len(f.Calls) > 0 {
				t.Fatal("unexpected conflicts")
			}
			if keep {
				if testutil.Must(t, g, "rev-parse", "HEAD~2") != base {
					t.Fatal("base moved")
				}
			} else {
				if testutil.Must(t, g, "rev-parse", "HEAD^") != testutil.Must(t, g, "rev-parse", "main") {
					t.Fatal("onto")
				}
				if _, err := os.Stat(filepath.Join(g.Dir, "old.txt")); !os.IsNotExist(err) {
					t.Fatal("excluded commit replayed")
				}
			}
			if r.Directory != "" || testutil.Must(t, g, "rev-parse", "old") != old {
				t.Fatal("plan or input ref")
			}
		})
	}
}
func TestInitialEmptyForceAndEquivalentReapply(t *testing.T) {
	for _, kind := range []string{"empty-keep", "empty-drop", "force", "equivalent-drop", "equivalent-keep"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			testutil.Must(t, g, "checkout", "-b", "topic", "main")
			q := engine.Request{Operation: "rebase", Target: "main"}
			switch kind {
			case "empty-keep", "empty-drop":
				testutil.Must(t, g, "commit", "--allow-empty", "-m", "empty")
				q.Rebase.KeepEmpty = options.Enabled
				if kind == "empty-drop" {
					q.Rebase.KeepEmpty = options.Disabled
				}
			case "force":
				testutil.Commit(t, g, "other", "other", "other")
				q.Rebase.ForceRebase = options.Enabled
			case "equivalent-drop", "equivalent-keep":
				testutil.Must(t, g, "checkout", "feature")
				testutil.Must(t, g, "checkout", "main")
				testutil.Commit(t, g, "file.txt", "feature\n", "equivalent")
				testutil.Must(t, g, "checkout", "feature")
				q.Rebase.ReapplyCherryPicks = options.Enabled
				q.Rebase.Empty = "drop"
				if kind == "equivalent-keep" {
					q.Rebase.Empty = "keep"
				}
			}
			if kind == "force" {
				g.Env = testutil.SetEnv(g.Env, "GIT_COMMITTER_DATE", "2001-01-01T00:00:00Z")
			}
			before := testutil.Must(t, g, "rev-parse", "HEAD")
			r := run(t, newEngine(t, g, f), q)
			if len(f.Calls) > 0 {
				t.Fatal("called resolver")
			}
			if kind == "force" && r.ResultOID == before {
				t.Fatal("force did not replay")
			}
			if strings.HasSuffix(kind, "-keep") && testutil.Must(t, g, "rev-list", "--count", "main..HEAD") != "1" {
				t.Fatal("keep failed")
			}
		})
	}
}
func TestAutosquashCapturesNativeSequenceAndIntegrity(t *testing.T) {
	for _, marker := range []string{"fixup! ", "squash! ", "amend! "} {
		t.Run(marker, func(t *testing.T) {
			g, f := fixture(t)
			testutil.Must(t, g, "checkout", "-b", "topic", "main")
			testutil.Commit(t, g, "topic", "one", "subject")
			testutil.Commit(t, g, "topic", "two", marker+"subject")
			testutil.Must(t, g, "config", "rebase.instructionFormat", "%s%nexec false")
			r := run(t, newEngine(t, g, f), engine.Request{Operation: "rebase", Target: "main", Rebase: options.Rebase{Autosquash: options.Enabled}})
			if len(f.Calls) > 0 || testutil.Must(t, g, "rev-list", "--count", "main..HEAD") != "1" {
				t.Fatal("not grouped")
			}
			if r.Directory != "" {
				t.Fatal("native autosquash created a persistent LLM audit")
			}

		})
	}
}
func TestSequenceEvidenceFailureNeverClaimsSuccess(t *testing.T) {
	for _, kind := range []string{"resolver-tamper", "validation-tamper"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			g, f := fixture(t)
			testutil.Commit(t, g, "other", "one", strings.Repeat("x", 300))
			q := engine.Request{Operation: "rebase", Target: "main", Rebase: options.Rebase{Autosquash: options.Enabled}}
			var rr resolver.Resolver = f
			if kind == "resolver-tamper" {
				rr = resolverFunc(func(ctx context.Context, s resolver.Stop) (resolver.Decision, error) {
					d, e := f.Resolve(ctx, s)
					captures, err := filepath.Glob(filepath.Join(os.TempDir(), "git-ez-engine-*", "rebase-todo.txt"))
					if err != nil || len(captures) != 1 {
						t.Fatal(captures, err)
					}
					if er := os.WriteFile(captures[0], []byte("tampered"), 0600); er != nil {
						t.Fatal(er)
					}
					return d, e
				})
			}
			if kind == "validation-tamper" {
				q.Validation = []string{"sh", "-c", `for p in "$TMPDIR"/git-ez-engine-*/rebase-todo.txt.sha256; do printf tampered > "$p"; done`}
			}
			e := newEngine(t, g, rr)
			r, err := e.Run(context.Background(), q)
			if err == nil || r.Status == "succeeded" {
				t.Fatal(r, err)
			}
			if kind == "validation-tamper" && r.Integrated {
				t.Fatal("tampered sequence reached integration")
			}
		})
	}
}
func TestNativeContinuationOwnershipAndTransfer(t *testing.T) {
	for _, backend := range []string{"merge", "apply"} {
		for _, second := range []bool{false, true} {
			t.Run(backend+map[bool]string{true: "-new-stop", false: "-complete"}[second], func(t *testing.T) {
				g, f := fixture(t)
				if second {
					testutil.Commit(t, g, "file.txt", "second\n", "second")
				}
				r, e := g.Run(context.Background(), "rebase", "--"+backend, "main")
				if e != nil || r.ExitCode == 0 {
					t.Fatal(r, e)
				}
				if backend == "merge" && second {
					// Git can record a valid abbreviated commit in the done list.
					short := testutil.Must(t, g, "rev-parse", "--short", "REBASE_HEAD")
					testutil.Write(t, g, ".git/rebase-merge/done", "pick "+short+" feature\n")
				}
				index := testutil.Must(t, g, "ls-files", "--stage")
				en := newEngine(t, g, f)
				var progress bytes.Buffer
				en.Report = terminal.New(&progress, terminal.Default, "")
				pending, e := en.Run(context.Background(), engine.Request{Operation: "rebase", Continue: true})
				if e != nil || pending.NativeStatus == nil || *pending.NativeStatus == 0 || len(f.Calls) > 0 || testutil.Must(t, g, "ls-files", "--stage") != index {
					t.Fatal("adopted manual stop", pending, e)
				}
				testutil.Write(t, g, "file.txt", "manual\n")
				testutil.Must(t, g, "add", "file.txt")
				done, e := en.Run(context.Background(), engine.Request{Operation: "rebase", Continue: true})
				if e != nil {
					t.Fatal(done, e)
				}
				if strings.Contains(progress.String(), progressPrefix(terminal.Resolving)) != second {
					t.Fatal(progress.String())
				}
				if second {
					metrics := summary(t, done)
					if !metrics.Operation.Continuation || metrics.Conflicts.Encountered != 1 || metrics.Conflicts.ResolvedByLLM != 1 {
						t.Fatal(metrics)
					}
					if !done.Integrated || len(f.Calls) != 1 || *f.Calls[0].Conflicts[0].Theirs != "second\n" {
						t.Fatal("new stop not adopted", done, f.Calls)
					}
				} else if done.NativeStatus == nil || *done.NativeStatus != 0 || len(f.Calls) > 0 {
					t.Fatal(done)
				}
			})
		}
	}
}
func TestManualContinuationRejectsUnusedCheckBeforeAdvancingGit(t *testing.T) {
	for _, op := range []string{"merge", "cherry-pick"} {
		t.Run(op, func(t *testing.T) {
			g, f := fixture(t)
			ctx := t.Context()
			before := testutil.Must(t, g, "rev-parse", "HEAD")
			r, err := g.Run(ctx, op, "main")
			if err != nil || r.ExitCode == 0 {
				t.Fatal(r, err)
			}
			testutil.Write(t, g, "file.txt", "manual\n")
			testutil.Must(t, g, "add", "file.txt")
			en := newEngine(t, g, f)
			q := engine.Request{Operation: op, Continue: true, Validation: []string{"false"}}
			if _, err := en.Run(ctx, q); err == nil || testutil.Must(t, g, "rev-parse", "HEAD") != before {
				t.Fatal("invalid continuation advanced Git", err)
			}
			q.Validation = nil
			result, err := en.Run(ctx, q)
			if err != nil || len(f.Calls) != 0 || !result.Integrated || result.NativeStatus == nil || *result.NativeStatus != 0 || testutil.Must(t, g, "show", "HEAD:file.txt") != "manual" {
				t.Fatal(result, err)
			}
		})
	}
}

func TestProposalCheckStopsBeforeStaging(t *testing.T) {
	for _, kind := range []string{"failure", "dirty", "head", "target", "timeout", "missing", "not-executable", "signal", "child-signal"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			q := engine.Request{Operation: "merge", Target: "main", Validation: []string{"sh", "-c", "exit 17"}}
			switch kind {
			case "dirty":
				q.Validation[2] = "echo changed > file.txt"
			case "head":
				q.Validation = []string{"git", "update-ref", "HEAD", "HEAD^1"}
			case "target":
				q.Validation = []string{"git", "update-ref", "refs/heads/main", "HEAD"}
			case "timeout":
				q.Validation = []string{"sh", "-c", "echo partial; sleep 20"}
			case "missing":
				q.Validation[2] = "./missing-test"
			case "not-executable":
				q.Validation[2] = "./file.txt"
			case "signal":
				q.Validation[2] = "kill -TERM $$"
			case "child-signal":
				q.Validation[2] = "sh -c 'kill -TERM $$' && echo unexpected"
			}
			en := newEngine(t, g, f)
			if kind == "timeout" {
				en.Config.Timeout = .1
			}
			r, e := en.Run(context.Background(), q)
			if e == nil || r.Integrated || view(t, r)["integrated"] == true || testutil.Must(t, g, "ls-files", "-u") == "" {
				t.Fatal("invalid proposal reached staging", r, e)
			}
			if kind != "failure" && len(f.Calls) != 1 {
				t.Fatal("unexpected retry", len(f.Calls))
			}
			if kind == "child-signal" {
				review := view(t, r)["reviews"].([]any)[0].(map[string]any)
				if code := review["validation"].(map[string]any)["returncode"]; code != float64(143) {
					t.Fatal("expected shell status 143", code)
				}
			}
		})
	}
}

func TestRebaseMetadataIndependentOfFileLimit(t *testing.T) {
	g, f := fixture(t)
	testutil.Commit(t, g, "other", "one", strings.Repeat("x", 300))
	e := newEngine(t, g, f)
	e.Config.MaxFileBytes = 128
	run(t, e, engine.Request{Operation: "rebase", Target: "main", Rebase: options.Rebase{Autosquash: options.Enabled}})
}

func TestRebaseRejectsChangedStopBeforeAssistance(t *testing.T) {
	for _, marker := range []string{"head-name", "orig-head", "onto", "msgnum"} {
		t.Run(marker, func(t *testing.T) {
			g, f := fixture(t)
			before := testutil.Must(t, g, "rev-parse", "feature")
			testutil.Must(t, g, "branch", "peer", before)
			en := newEngine(t, g, f)
			var index, head string
			en.Report = terminal.New(progressMutation{progressPrefix(terminal.Resolving), func() {
				head = testutil.Must(t, g, "rev-parse", "HEAD")
				index = testutil.Must(t, g, "ls-files", "-u")
				changed := map[string]string{"head-name": "refs/heads/peer", "orig-head": head, "onto": before, "msgnum": "2"}
				testutil.Write(t, g, ".git/rebase-merge/"+marker, changed[marker]+"\n")
			}}, terminal.Default, "")
			r, err := en.Run(t.Context(), engine.Request{Operation: "rebase", Target: "main"})
			if err == nil || r.Integrated || len(f.Calls) != 0 || index == "" ||
				testutil.Must(t, g, "ls-files", "-u") != index || testutil.Must(t, g, "rev-parse", "HEAD") != head ||
				testutil.Must(t, g, "rev-parse", "peer") != before || testutil.Must(t, g, "rev-parse", "feature") != before {
				t.Fatal("accepted a different replay stop", err, r.Integrated, len(f.Calls))
			}
		})
	}
}

func TestNativeContinuationRejectsReplacedReplayPosition(t *testing.T) {
	g, f := fixture(t)
	second := testutil.Commit(t, g, "file.txt", "second\n", "second")
	if result, err := g.Run(t.Context(), "rebase", "--merge", "main"); err != nil || result.ExitCode != 1 {
		t.Fatal(result, err)
	}
	testutil.Write(t, g, "file.txt", "manual\n")
	testutil.Must(t, g, "add", "file.txt")
	en := newEngine(t, g, f)
	// Configuration is published after native continuation identified
	// the second stop, before the engine starts resolving it.
	en.OnConfig = func(config.Config) {
		testutil.Write(t, g, ".git/rebase-merge/msgnum", "3\n")
	}
	r, err := en.Run(t.Context(), engine.Request{Operation: "rebase", Continue: true})
	if err == nil || r.Integrated || len(f.Calls) != 0 || testutil.Must(t, g, "rev-parse", "REBASE_HEAD") != second ||
		testutil.Must(t, g, "show", "HEAD:file.txt") != "manual" || testutil.Must(t, g, "ls-files", "-u") == "" {
		t.Fatal("continued a different rebase step", err, r.Integrated, len(f.Calls))
	}
}

func TestRebaseRejectsRedirectedBranchBeforeFirstStop(t *testing.T) {
	g, f := fixture(t)
	before := testutil.Must(t, g, "rev-parse", "feature")
	testutil.Must(t, g, "branch", "peer", before)
	// Detaching HEAD can run a hook before the engine sees its first stop.
	hook := ".git/hooks/post-checkout"
	testutil.Write(t, g, hook, "#!/bin/sh\necho refs/heads/peer > .git/rebase-merge/head-name\n")
	if err := os.Chmod(filepath.Join(g.Dir, hook), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := newEngine(t, g, f).Run(t.Context(), engine.Request{Operation: "rebase", Target: "main"})
	if err == nil || !strings.Contains(err.Error(), "Rebase branch") || len(f.Calls) != 0 || r.Integrated ||
		testutil.Must(t, g, "rev-parse", "peer") != before || testutil.Must(t, g, "rev-parse", "feature") != before ||
		testutil.Must(t, g, "ls-files", "-u") == "" {
		t.Fatal("accepted a redirected rebase", err, r.Integrated, len(f.Calls))
	}
}
