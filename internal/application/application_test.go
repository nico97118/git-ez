// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"context"
	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/testutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitAt(dir string) string {
	return terminal.Command([]string{"git", "-C", dir})
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func TestWorktreeRequiredBeforeConfigurationAndReporting(t *testing.T) {
	outside := t.TempDir()
	t.Chdir(outside)
	t.Setenv("LC_ALL", "C")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(outside))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "ez.provider")
	t.Setenv("GIT_CONFIG_VALUE_0", "invalid")
	for _, args := range [][]string{
		{"merge", "topic", "--run-id-file", "id"}, {"merge", "topic", "-F", "missing"},
		{"rebase", "main"}, {"revert", "HEAD"},
		{"cherry-pick", "HEAD"}, {"merge", "--continue"}, {"resolve"}, {"stash", "pop"},
		{"audit"}, {"audit", "list", "--format=json"}, {"audit", "export"}, {"audit", "conflicts"},
	} {
		var out, diagnostics bytes.Buffer
		code := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diagnostics}, application.Application{})
		got := diagnostics.String()
		if code != 2 || out.Len() != 0 || !strings.Contains(got, "not a git repository") || strings.Count(got, "\n") != 1 {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out.String(), got)
		}
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatal("unexpected output outside a worktree", entries, err)
	}
}

func TestProductionDispatchUsesNativeConfigurationAndGit(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Repo(t)
	testutil.Commit(t, g, "file", "base", "base")
	testutil.Must(t, g, "checkout", "-b", "feature")
	target := testutil.Commit(t, g, "other", "other", "other")
	testutil.Must(t, g, "checkout", "main")
	testutil.Must(t, g, "config", "ez.model", "deterministic")
	var out, err bytes.Buffer
	t.Chdir(g.Dir)
	code := cli.RunCLI(context.Background(), []string{"merge", "feature"}, "test", cli.Streams{Out: &out, Err: &err}, application.Application{})
	if code != 0 || !bytes.Contains(out.Bytes(), []byte("Fast-forward")) || strings.Contains(err.String(), "git-ez:") || strings.Contains(out.String(), "Status:") || testutil.Must(t, g, "rev-parse", "HEAD") != target {
		t.Fatal(code, out.String(), err.String())
	}
}

func TestMergeFilesAreRelativeToCallingDirectory(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Repo(t)
	testutil.Commit(t, g, "sub/message", "custom title\n", "base")
	testutil.Must(t, g, "checkout", "-b", "feature")
	testutil.Commit(t, g, "other", "other", "other")
	testutil.Must(t, g, "checkout", "main")
	testutil.Must(t, g, "config", "ez.model", "deterministic")
	t.Chdir(filepath.Join(g.Dir, "sub"))
	var out, diagnostics bytes.Buffer
	args := []string{"merge", "feature", "--no-ff", "-F", "message", "--run-id-file", "id"}
	code := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diagnostics}, application.Application{})
	if code != 0 || testutil.Must(t, g, "log", "-1", "--format=%s") != "custom title" {
		t.Fatal(code, out.String(), diagnostics.String())
	}
	id, err := os.ReadFile("id")
	if err != nil {
		t.Fatal(err)
	}
	report := readExecutionReport(t, application.Application{}, strings.TrimSpace(string(id)))
	if report.Worktree != g.Dir {
		t.Fatalf("worktree = %q, want %q", report.Worktree, g.Dir)
	}
}

func TestNativeContinuationDoesNotRequireModelConfiguration(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	g := testutil.Conflicted(t)
	testutil.Write(t, g, "file.txt", "manual\n")
	testutil.Must(t, g, "add", "file.txt")
	var out, err bytes.Buffer
	t.Chdir(g.Dir)
	code := cli.RunCLI(context.Background(), []string{"merge", "--continue"}, "test", cli.Streams{Out: &out, Err: &err}, application.Application{})
	if code != 0 {
		t.Fatal(code, out.String(), err.String())
	}
	if testutil.Must(t, g, "status", "--porcelain") != "" {
		t.Fatal("not completed")
	}
}

func TestRecordConflictReportsFailureAfterNativeMerge(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	g := testutil.Conflicted(t)
	testutil.Write(t, g, "file.txt", "manual\n")
	testutil.Must(t, g, "add", "file.txt")
	hook := []byte("#!/bin/sh\nif test \"$1\" = prepared && test -f .git/reject-finalization && grep -q ' refs/heads/main$'; then\n  exit 1\nfi\n")
	hooks := filepath.Join(g.Dir, ".git", "hooks")
	if err := os.MkdirAll(hooks, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hooks, "reference-transaction"), hook, 0755); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	t.Chdir(g.Dir)
	if err := os.WriteFile(filepath.Join(hooks, "post-commit"), []byte("#!/bin/sh\ntouch .git/reject-finalization\n"), 0755); err != nil {
		t.Fatal(err)
	}
	args := []string{"merge", "--continue", "--record-conflict"}
	code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diagnostics}, application.Application{})
	native := testutil.Must(t, g, "rev-parse", "HEAD")
	want := "Could not record the conflict and resolution commits. Native merge: " + native
	if code != 1 || !strings.Contains(diagnostics.String(), want) || strings.Contains(diagnostics.String(), "Merge completed successfully") {
		t.Fatalf("Expected a finalization failure with the native commit: code=%d\n%s\n%s", code, out.String(), diagnostics.String())
	}
	testutil.Must(t, g, "rev-parse", "--verify", "HEAD^2")
}

func TestNativeContinuationIgnoresUnusedCheckSettings(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	g := testutil.Conflicted(t)
	testutil.Write(t, g, "file.txt", "manual\n")
	testutil.Must(t, g, "add", "file.txt")
	testutil.Must(t, g, "config", "ez.modelContextTokens", "invalid")
	testutil.Must(t, g, "config", "ez.timeout", "invalid")
	t.Chdir(g.Dir)
	var diagnostics bytes.Buffer
	args := []string{"merge", "--continue"}
	if code := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &diagnostics, Err: &diagnostics}, application.Application{}); code != 0 {
		t.Fatalf("exit %d: %s", code, diagnostics.String())
	}
	testutil.Must(t, g, "rev-parse", "--verify", "HEAD^2")
}

func TestUnavailableServicesAndMissingResolverFailExplicitly(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--abort")
	testutil.Must(t, g, "config", "ez.model", "deterministic")
	var out, err bytes.Buffer
	c := config.Defaults()
	c.Model = "deterministic"
	en, e := engine.New(context.Background(), g, c, nil)
	if e != nil {
		t.Fatal(e)
	}
	result, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "feature"})
	if e == nil || result.Integrated || testutil.Must(t, g, "ls-files", "--unmerged") == "" {
		t.Fatal(result, e)
	}
	out.Reset()
	err.Reset()
	t.Chdir(t.TempDir())
	code := cli.RunCLI(context.Background(), []string{"audit", "list"}, "test", cli.Streams{Out: &out, Err: &err}, application.Application{})
	if code != 2 {
		t.Fatal(code)
	}
}

func TestInterruptedMergeOmitsCommandsForUnsafeWorktreePath(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--abort")
	testutil.Must(t, g, "config", "ez.model", "fixture")
	linked := filepath.Join(t.TempDir(), "tab\tproject")
	testutil.Must(t, g, "worktree", "add", "-b", "linked", linked)
	t.Chdir(linked)
	var diag bytes.Buffer
	app := application.Application{Resolver: interruptedResolver{}}
	args := []string{"merge", "feature", "-y", "--run-id-file", "run-id"}
	code := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &bytes.Buffer{}, Err: &diag}, app)
	id, err := os.ReadFile("run-id")
	if err != nil || code != 1 || !strings.Contains(diag.String(), "merge is still in progress") ||
		!strings.Contains(diag.String(), "Audit ID in the affected worktree: "+strings.TrimSpace(string(id))) ||
		strings.Contains(diag.String(), "git -C") || strings.Contains(diag.String(), "--abort") {
		t.Fatal(code, err, diag.String())
	}
}

type interruptedResolver struct{}

func (interruptedResolver) Resolve(_ context.Context, s resolver.Stop) (resolver.Decision, error) {
	if err := os.WriteFile(filepath.Join(s.Worktree, "file.txt"), []byte("partial proposal\n"), 0600); err != nil {
		return resolver.Decision{}, err
	}
	return resolver.Decision{}, context.Canceled
}
func TestCLIInterruptedIntegrationPreservesReferenceExitAndRecoveryPolicy(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	for _, op := range []string{"merge", "rebase", "cherry-pick", "revert"} {
		for _, scenario := range []string{"automatic-continue", "interactive-abort"} {
			t.Run(op+"/"+scenario, func(t *testing.T) {
				g := testutil.Conflicted(t)
				testutil.Must(t, g, "merge", "--abort")
				before := testutil.Must(t, g, "rev-parse", "HEAD")
				testutil.Must(t, g, "config", "ez.model", "fixture")
				secret := "synthetic'credential with spaces"
				testutil.Must(t, g, "config", "ez.apiKey", secret)
				t.Chdir(g.Dir)
				args := []string{op, "feature"}
				expected := 130
				if scenario == "automatic-continue" {
					args = append(args, "--assume-yes")
					expected = 1
				}
				args = append(args, "--check", "validation-tool --token "+secret)
				var out, diag bytes.Buffer
				app := application.Application{Resolver: interruptedResolver{}}
				code := cli.RunCLI(t.Context(), args, "test", cli.Streams{In: strings.NewReader(""), Out: &out, Err: &diag}, app)
				hints := diag.String()
				if code != expected || !strings.Contains(hints, "1 unmerged path. Inspect with "+gitAt(g.Dir)+" status") ||
					!strings.Contains(hints, gitAt(g.Dir)+" ez "+op+" --continue") ||
					!strings.Contains(hints, gitAt(g.Dir)+" "+op+" --continue") || strings.Contains(hints, "synthetic") ||
					strings.Contains(hints, "--check=") != (op == "rebase") || (op == "rebase" && !strings.Contains(hints, "<redacted>")) {
					t.Fatal(code, out.String(), diag.String())
				}
				raw, err := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
				if err != nil {
					t.Fatal(err)
				}
				if string(raw) != "partial proposal\n" || !strings.Contains(diag.String(), "left in their current state") {
					t.Fatal("interruption did not preserve or report the current state", string(raw), diag.String())
				}
				stopped := readExecutionReport(t, app, "")
				if stopped.Summary.Outcome.Status != "interrupted" || stopped.Summary.Outcome.ExitCode != code ||
					stopped.Summary.Outcome.IntegrationCompleted || testutil.Must(t, g, "ls-files", "-u") == "" {
					t.Fatal(stopped.Summary.Outcome)
				}
				if scenario == "interactive-abort" {
					testutil.Must(t, g, op, "--abort")
					if testutil.Must(t, g, "rev-parse", "HEAD") != before {
						t.Fatal("abort did not restore the original commit")
					}
				} else {
					testutil.Write(t, g, "file.txt", "reviewed manually\n")
					testutil.Must(t, g, "add", "file.txt")
					diag.Reset()
					resumed := cli.RunCLI(t.Context(), []string{op, "--continue"}, "test", cli.Streams{Out: &out, Err: &diag}, app)
					if resumed != 0 || testutil.Must(t, g, "show", "HEAD:file.txt") != "reviewed manually" {
						t.Fatal(resumed, diag.String())
					}
					finished := readExecutionReport(t, app, "")
					if !finished.Summary.Outcome.IntegrationCompleted || !finished.Summary.Operation.Continuation ||
						finished.AuditPath != nil || finished.Summary.ExecutionID == stopped.Summary.ExecutionID {
						t.Fatal(finished.Summary)
					}
				}
				if active, err := g.Active(t.Context()); err != nil || active || testutil.Must(t, g, "status", "--porcelain") != "" ||
					testutil.Must(t, g, "symbolic-ref", "--short", "HEAD") != "main" {
					t.Fatal("recovery left the checkout in an unexpected state", active, err)
				}
				saved := readExecutionReport(t, app, stopped.Summary.ExecutionID)
				if saved.Summary.Outcome.Status != "interrupted" || saved.UnmergedPaths == nil || *saved.UnmergedPaths != 1 {
					t.Fatal("recovery changed the interrupted execution report", saved.Summary.Outcome)
				}
			})
		}
	}
}

func TestInterruptedProposalCheckLeavesConflictUnstaged(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "config", "ez.model", "fixture")
	text := "combined\n"
	f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Combine intentions", Confidence: .95}}
	testutil.Must(t, g, "merge", "--abort")
	args := []string{"merge", "feature", "--assume-yes"}
	marker := filepath.Join(t.TempDir(), "validation-started")
	t.Chdir(g.Dir)
	args = append(args, "--check", "printf started > "+shellQuote(marker)+"; exec sleep 20")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan bool, 1)
	go func() {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(marker); err == nil {
				cancel()
				done <- true
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
		done <- false
	}()
	var out, diag bytes.Buffer
	code := cli.RunCLI(ctx, args, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{Resolver: f})
	if !<-done || code == 0 || len(f.Calls) != 1 || testutil.Must(t, g, "ls-files", "-u") == "" {
		t.Fatal(code, out.String(), diag.String())
	}
	if active, err := g.Active(t.Context()); !active || err != nil {
		t.Fatal(active, err)
	}
}

func TestModelFreeMergeSkipsCheckWithoutPersistentAudit(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Repo(t)
	testutil.Commit(t, g, "base", "base", "base")
	testutil.Must(t, g, "checkout", "-b", "feature")
	testutil.Commit(t, g, "new", "new", "new")
	testutil.Must(t, g, "checkout", "main")
	testutil.Must(t, g, "config", "ez.model", "unused")
	var out, diag bytes.Buffer
	t.Chdir(g.Dir)
	args := []string{"merge", "feature", "--quiet", "--check", "touch .git/unexpected-check; exit 7"}
	code := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{})
	if _, err := os.Stat(".git/unexpected-check"); !os.IsNotExist(err) || code != 0 || diag.Len() != 0 {
		t.Fatal(code, out.String(), diag.String(), err)
	}
	if entries, err := filepath.Glob(filepath.Join(g.Dir, ".git/ez/audits/*/run.json")); err != nil || len(entries) != 0 {
		t.Fatal("native validation created persistent LLM audit", err)
	}
}
