// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"context"
	"fmt"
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
	args := []string{"merge", "--continue", "--record-conflict", "--check", "touch .git/reject-finalization"}
	code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diagnostics}, application.Application{})
	native := testutil.Must(t, g, "rev-parse", "HEAD")
	want := "Could not record the conflict and resolution commits. Native merge: " + native
	if code != 1 || !strings.Contains(diagnostics.String(), want) || strings.Contains(diagnostics.String(), "Merge completed successfully") {
		t.Fatalf("Expected a finalization failure with the native commit: code=%d\n%s\n%s", code, out.String(), diagnostics.String())
	}
	testutil.Must(t, g, "rev-parse", "--verify", "HEAD^2")
}

func TestNativeContinuationPreflightsOnlyLocalCheckSettings(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	for _, tc := range []struct {
		name, timeout string
		wantCode      int
	}{
		{"unrelated invalid model setting", "1", 0},
		{"malformed check timeout", "invalid", 2},
		{"out of range check timeout", "0", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := testutil.Conflicted(t)
			testutil.Write(t, g, "file.txt", "manual\n")
			testutil.Must(t, g, "add", "file.txt")
			testutil.Must(t, g, "config", "ez.modelContextTokens", "invalid")
			testutil.Must(t, g, "config", "ez.timeout", tc.timeout)
			head := testutil.Must(t, g, "rev-parse", "HEAD")
			index := testutil.Must(t, g, "ls-files", "--stage")
			marker := filepath.Join(t.TempDir(), "check-ran")
			var out, diagnostics bytes.Buffer
			t.Chdir(g.Dir)
			args := []string{"merge", "--continue", "--check", "printf checked > " + shellQuote(marker)}
			code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diagnostics}, application.Application{})
			if code != tc.wantCode {
				t.Fatalf("exit %d, want %d: %s %s", code, tc.wantCode, out.String(), diagnostics.String())
			}
			current := testutil.Must(t, g, "rev-parse", "HEAD")
			if tc.wantCode == 0 {
				data, err := os.ReadFile(marker)
				if err != nil || string(data) != "checked" || current == head {
					t.Fatalf("expected a completed merge and a local check: %q, %v", data, err)
				}
				return
			}
			if !strings.Contains(diagnostics.String(), "timeout") || current != head ||
				testutil.Must(t, g, "ls-files", "--stage") != index {
				t.Fatalf("expected configuration failure before native continuation: %s", diagnostics.String())
			}
			testutil.Must(t, g, "rev-parse", "--verify", "MERGE_HEAD")
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("check ran despite invalid local configuration: %v", err)
			}
		})
	}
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
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		for _, interactive := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", op, interactive), func(t *testing.T) {
				g := testutil.Conflicted(t)
				testutil.Must(t, g, "merge", "--abort")
				testutil.Must(t, g, "config", "ez.model", "fixture")
				secret := "synthetic'credential with spaces"
				testutil.Must(t, g, "config", "ez.apiKey", secret)
				t.Chdir(g.Dir)
				args := []string{op, "feature"}
				if !interactive {
					args = append(args, "--assume-yes")
				}
				args = append(args, "--check", "validation-tool --token "+secret)
				var out, diag bytes.Buffer
				code := cli.RunCLI(context.Background(), args, "test", cli.Streams{In: strings.NewReader(""), Out: &out, Err: &diag}, application.Application{Resolver: interruptedResolver{}})
				expected := 1
				if interactive {
					expected = 130
				}
				if code != expected || !strings.Contains(diag.String(), gitAt(g.Dir)+" ez "+op+" --continue") || !strings.Contains(diag.String(), gitAt(g.Dir)+" "+op+" --continue") || strings.Contains(diag.String(), "synthetic") || !strings.Contains(diag.String(), "<redacted>") {
					t.Fatal(code, out.String(), diag.String())
				}
				raw, err := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
				if err != nil {
					t.Fatal(err)
				}
				if string(raw) != "partial proposal\n" || !strings.Contains(diag.String(), "left in their current state") {
					t.Fatal("interruption did not preserve or report the current state", string(raw), diag.String())
				}
			})
		}
	}
}

func TestInterruptedFinalValidationDoesNotRecommendContinuingCompletedGit(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	for _, native := range []bool{false, true} {
		t.Run(fmt.Sprint(native), func(t *testing.T) {
			g := testutil.Conflicted(t)
			testutil.Must(t, g, "config", "ez.model", "fixture")
			text := "combined\n"
			f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Combine intentions", Confidence: .95}}
			args := []string{"merge"}
			if native {
				testutil.Write(t, g, "file.txt", "manual\n")
				testutil.Must(t, g, "add", "file.txt")
				args = append(args, "--continue")
			} else {
				testutil.Must(t, g, "merge", "--abort")
				args = append(args, "feature", "--assume-yes")
			}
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
			expected := 1
			if native {
				expected = 130
			}
			if !<-done || code != expected || !strings.Contains(diag.String(), "Merge completed · Final check interrupted") || strings.Contains(out.String(), "Git integration completed:") || strings.Contains(diag.String(), "ez merge --continue") {
				t.Fatal(code, out.String(), diag.String())
			}
			active, err := g.Active(context.Background())
			if err != nil || active {
				t.Fatal(active, err)
			}
		})
	}
}

func TestModelFreeValidationFailureKeepsDiagnosticsWithoutPersistentAudit(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Repo(t)
	testutil.Commit(t, g, "base", "base", "base")
	testutil.Must(t, g, "checkout", "-b", "feature")
	testutil.Commit(t, g, "new", "new", "new")
	testutil.Must(t, g, "checkout", "main")
	testutil.Must(t, g, "config", "ez.model", "unused")
	testutil.Must(t, g, "config", "ez.apiKey", "diagnostic-secret")
	testutil.Write(t, g, ".git/final-check.sh", `printf '%s\n' 'native check stdout' 'line two' 'line three' 'hidden diagnostic tail'
printf '%s\n' 'native check stderr diagnostic-secret' >&2
exit 7
`)
	var out, diag bytes.Buffer
	t.Chdir(g.Dir)
	args := []string{"merge", "feature", "--quiet", "--check", "sh .git/final-check.sh"}
	code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{})
	diagnostics := diag.String()
	if code != 1 || strings.Contains(out.String(), "Git integration completed:") {
		t.Fatal(code, out.String(), diagnostics)
	}
	for _, want := range []string{"Merge completed · Final check failed", "stdout:\n  native check stdout", "stderr:\n  native check stderr <redacted>"} {
		if !strings.Contains(diagnostics, want) {
			t.Fatal("missing diagnostic", want, diagnostics)
		}
	}
	for _, unwanted := range []string{"hidden diagnostic tail", "diagnostic-secret"} {
		if strings.Contains(diagnostics, unwanted) {
			t.Fatal("unexpected diagnostic", unwanted, diagnostics)
		}
	}
	if entries, err := filepath.Glob(filepath.Join(g.Dir, ".git/ez/audits/*/run.json")); err != nil || len(entries) != 0 {
		t.Fatal("native validation created persistent LLM audit", err)
	}
}
