// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestAssistedTerminalLevelsAndStreams(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	// Git clears progress lines with terminal escape sequences ("\r\033[K")
	// whenever TERM names a real terminal, even when stderr is not a tty.
	// Pin TERM=dumb so the captured native output is deterministic instead of
	// inheriting the developer's interactive terminal type.
	t.Setenv("TERM", "dumb")
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		for _, mode := range []string{"default", "--quiet", "--verbose"} {
			t.Run(op+"/"+mode, func(t *testing.T) {
				g := testutil.Conflicted(t)
				testutil.Must(t, g, "merge", "--abort")
				testutil.Must(t, g, "config", "ez.model", "fixture")
				testutil.Must(t, g, "config", "ez.apiKey", "presentation-secret")
				text := "combined\n"
				f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Preserve both intentions", Confidence: .95}, InputTokens: 12400, OutputTokens: 5600}
				var out, diag bytes.Buffer
				t.Chdir(g.Dir)
				args := []string{op, "feature", "-y"}
				if mode != "default" {
					args = append(args, mode)
				}
				code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{Resolver: f})
				if code != 0 || len(f.Calls) != 1 || strings.Contains(out.String(), "git-ez:") || strings.Contains(out.String(), "Status:") {
					t.Fatal(code, out.String(), diag.String())
				}
				s := diag.String()
				if mode == "--quiet" && op == "cherry-pick" && strings.Contains(out.String(), "[main ") {
					t.Fatal("commit summary escaped quiet mode", out.String())
				}
				if mode == "--quiet" && strings.Contains(s, "Retained diagnostics") {
					t.Fatal(s)
				}
				if strings.Contains(s, "completed successfully.") != (mode != "--quiet") || strings.Contains(s, "Resolution attempt 1") != (mode != "--quiet") {
					t.Fatal(s)
				}
				if mode != "--quiet" && (!strings.Contains(s, "Model: fixture") || strings.Count(s, "View audit:") != 1) {
					t.Fatal(s)
				}
				for _, detail := range []string{"1 conflict set resolved (1 file occurrence)", "Resolution time:", "Tokens used: 18.0k (input 12.4k, output 5.6k)"} {
					if strings.Contains(s, detail) != (mode == "--verbose") {
						t.Fatal(detail, s)
					}
				}
				if strings.Contains(s, "\x1b") || strings.Contains(s, "presentation-secret") {
					t.Fatal(s)
				}
			})
		}
	}
}

func TestInteractiveTerminalReviewIsOnStderrAndQuietStillReviews(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, choice := range []string{"a\n", "r\npreserve both\na\n", "q\n"} {
		t.Run(strings.TrimSpace(choice), func(t *testing.T) {
			g := testutil.Conflicted(t)
			testutil.Must(t, g, "merge", "--abort")
			testutil.Must(t, g, "config", "ez.model", "fixture")
			text := "combined\n"
			f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Runtime behavior has not been verified.", Confidence: .95}}
			var out, diag bytes.Buffer
			t.Chdir(g.Dir)
			code := cli.RunCLI(context.Background(), []string{"merge", "feature", "--quiet"}, "test", cli.Streams{In: strings.NewReader(choice), Out: &out, Err: &diag}, application.Application{Resolver: f})
			if (code == 0) != (choice != "q\n") {
				t.Fatal(code, diag.String())
			}
			s := diag.String()
			for _, want := range []string{"Review proposed resolution · Conflict set 1", "Runtime behavior has not been verified.", "Model: fixture · Reported confidence: 95%", "Check: not requested", "file.txt  +1 -1", "[v] View diff", "[c] View conflict", "Choice:"} {
				if !strings.Contains(s, want) || strings.Contains(out.String(), want) {
					t.Fatal(want, out.String(), s)
				}
			}
			if strings.Contains(s, "Resolution time:") || strings.Contains(s, "Proposed diff:") {
				t.Fatal(s)
			}
			if strings.HasPrefix(choice, "r") && (!strings.Contains(s, "Attempt 2") || len(f.Calls) != 2) {
				t.Fatal(s)
			}
			if choice == "q\n" {
				if strings.Count(s, "Resolution stopped by user") != 1 {
					t.Fatal(s)
				}
				for _, want := range []string{"left in their current state", gitAt(g.Dir) + " status", gitAt(g.Dir) + " ez merge --continue", gitAt(g.Dir) + " merge --abort"} {
					if !strings.Contains(s, want) {
						t.Fatal(want, s)
					}
				}
			}
		})
	}
}

func TestTerminalFailuresReportActualGitState(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, kind := range []string{"invalid-proposal", "proposal-check"} {
		t.Run(kind, func(t *testing.T) {
			g := testutil.Conflicted(t)
			testutil.Must(t, g, "merge", "--abort")
			testutil.Must(t, g, "config", "ez.model", "fixture")
			text := "combined\n"
			if kind == "invalid-proposal" {
				text = "<<<<<<< unresolved\n"
			}
			f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Unverified model claim", Confidence: .95}}
			t.Chdir(g.Dir)
			args := []string{"merge", "feature", "--quiet", "-y"}
			if kind == "proposal-check" {
				args = append(args, "--check", "printf retained-check-diagnostic >&2; exit 7")
			}
			var out, diag bytes.Buffer
			code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{Resolver: f})
			if code != 1 {
				t.Fatal(code, diag.String())
			}
			s := diag.String()
			active, err := g.IntegrationActive(context.Background(), "merge")
			if err != nil {
				t.Fatal(err)
			}
			if kind == "invalid-proposal" {
				if !active || !strings.Contains(s, "Unable to resolve conflicts") || !strings.Contains(s, "merge is still in progress") || !strings.Contains(s, gitAt(g.Dir)+" ez merge --continue --quiet") {
					t.Fatal(s)
				}
			} else {
				if !active || !strings.Contains(s, "ez merge --continue") {
					t.Fatal(s)
				}
				for _, want := range []string{"Unable to resolve conflicts", "Exit code: 7", "retained-check-diagnostic"} {
					if !strings.Contains(s, want) {
						t.Fatal(want, s)
					}
				}
			}
			if strings.Count(s, "View audit:") != 1 || strings.Contains(out.String(), "Status:") {
				t.Fatal(out.String(), s)
			}
		})
	}
}

func TestNativeSuccessIsTransparentForEachOperation(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		t.Run(op, func(t *testing.T) {
			g := testutil.Repo(t)
			testutil.Commit(t, g, "base", "base\n", "base")
			testutil.Must(t, g, "checkout", "-b", "feature")
			testutil.Commit(t, g, "new", "new\n", "new")
			testutil.Must(t, g, "checkout", "main")
			testutil.Must(t, g, "config", "ez.model", "unused")
			f := &testutil.FakeResolver{}
			var out, diag bytes.Buffer
			t.Chdir(g.Dir)
			code := cli.RunCLI(context.Background(), []string{op, "feature"}, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{Resolver: f})
			if code != 0 || len(f.Calls) != 0 || strings.Contains(out.String()+diag.String(), "git-ez:") || out.Len()+diag.Len() == 0 {
				t.Fatal(code, out.String(), diag.String())
			}
			if detailed, err := filepath.Glob(filepath.Join(g.Dir, ".git/ez/audits/*/run.json")); err != nil || len(detailed) != 0 {
				t.Fatal(detailed, err)
			}
		})
	}
}

func TestCheckCommandRedactsCredentialsBeforeQuoting(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--abort")
	text := "combined\n"
	f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Combine", Confidence: .95}}
	testutil.Must(t, g, "config", "ez.model", "unused")
	secret := "credential'with spaces"
	testutil.Must(t, g, "config", "ez.apiKey", secret)
	var out, diag bytes.Buffer
	t.Chdir(g.Dir)
	code := cli.RunCLI(context.Background(), []string{"merge", "feature", "-y", "--verbose", "--check", "printf '%s' " + ("\"" + secret + "\"") + " >&2; exit 7"}, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{Resolver: f})
	if code != 1 || strings.Contains(diag.String(), "credential") || !strings.Contains(diag.String(), "<redacted>") {
		t.Fatal(code, out.String(), diag.String())
	}
}

func TestQuietUsesNativeFlagsOnSuccessfulMergeAndRebase(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, op := range []string{"merge", "rebase"} {
		for _, quiet := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", op, quiet), func(t *testing.T) {
				g := testutil.Repo(t)
				testutil.Commit(t, g, "base", "base\n", "base")
				testutil.Must(t, g, "checkout", "-b", "feature")
				target := testutil.Commit(t, g, "new", "new\n", "new")
				testutil.Must(t, g, "checkout", "main")
				testutil.Must(t, g, "config", "ez.model", "unused")
				t.Chdir(g.Dir)
				args := []string{op, "feature", "-y"}
				if quiet {
					args = append(args, "--quiet")
				}
				var out, diag bytes.Buffer
				f := &testutil.FakeResolver{}
				code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{Resolver: f})
				if code != 0 || len(f.Calls) != 0 || testutil.Must(t, g, "rev-parse", "HEAD") != target {
					t.Fatal(code, out.String(), diag.String())
				}
				if quiet && (out.Len() != 0 || diag.Len() != 0) {
					t.Fatal("native quiet not applied", out.String(), diag.String())
				}
				if !quiet && out.Len()+diag.Len() == 0 {
					t.Fatal("default native output disappeared")
				}
			})
		}
	}
}

func TestQuietNativeContinuationPreservesNativeGrammar(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		t.Run(op, func(t *testing.T) {
			g := testutil.Conflicted(t)
			if op != "merge" {
				testutil.Must(t, g, "merge", "--abort")
				r, err := g.Run(context.Background(), op, "feature")
				if err != nil || r.ExitCode != 1 {
					t.Fatal(r, err)
				}
			}
			testutil.Write(t, g, "file.txt", "manual\n")
			testutil.Must(t, g, "add", "file.txt")
			var out, diag bytes.Buffer
			f := &testutil.FakeResolver{}
			t.Chdir(g.Dir)
			code := cli.RunCLI(context.Background(), []string{op, "--continue", "--quiet"}, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{Resolver: f})
			if code != 0 || len(f.Calls) != 0 || testutil.Must(t, g, "status", "--porcelain") != "" {
				t.Fatal(code, out.String(), diag.String())
			}
		})
	}
}

func TestQuietAssistedMergeDirectCommitKeepsSignoff(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--abort")
	testutil.Must(t, g, "config", "ez.model", "fixture")
	text := "combined\n"
	f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Preserve both intentions", Confidence: .95}}
	var out, diag bytes.Buffer
	t.Chdir(g.Dir)
	code := cli.RunCLI(context.Background(), []string{"merge", "feature", "--quiet", "-y", "--signoff"}, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{Resolver: f})
	if code != 0 || len(f.Calls) != 1 || strings.Contains(out.String(), "[main ") || !strings.Contains(testutil.Must(t, g, "log", "-1", "--format=%B"), "Signed-off-by:") {
		t.Fatal(code, out.String(), diag.String())
	}
}

func TestMissingModelShowsDiagnosticBeforeAudit(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Repo(t)
	testutil.Commit(t, g, "base", "base\n", "base")
	t.Chdir(g.Dir)
	var diagnostics bytes.Buffer
	code := cli.RunCLI(context.Background(), []string{"rebase", "main"}, "test",
		cli.Streams{Out: io.Discard, Err: &diagnostics}, application.Application{})
	before, _, ok := strings.Cut(diagnostics.String(), "git-ez: View audit:")
	if code != 2 || !ok || !strings.Contains(before, "Git operation did not start.") ||
		!strings.Contains(before, "ez.model is required") || !strings.Contains(before, "git config --local ez.model MODEL_ID") ||
		!strings.Contains(before, "git ez probe --help") || strings.Count(diagnostics.String(), "View audit:") != 1 {
		t.Fatal(code, diagnostics.String())
	}
}
