// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/locking"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestGitPreflightAdvice(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, tc := range []struct{ state, code, advice string }{
		{"dirty", "dirty_worktree", "untracked files"},
		{"detached", "detached_head", "switch to a local branch"},
		{"rebase", "operation_in_progress", "existing operation"},
		{"unmerged", "unmerged_index", "ez resolve"},
		{"empty", "no_unmerged_entries", "staged changes"},
		{"missing", "no_active_operation", "operation is active"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			g := testutil.Conflicted(t)
			testutil.Must(t, g, "merge", "--abort")
			testutil.Must(t, g, "config", "ez.model", "fixture")
			testutil.Must(t, g, "config", "ez.endpoint", "http://127.0.0.1:1")
			args := []string{"merge", "feature", "--quiet"}
			switch tc.state {
			case "dirty":
				testutil.Write(t, g, "local.txt", "keep me")
			case "detached":
				testutil.Must(t, g, "switch", "--detach")
			case "rebase", "unmerged":
				if r, err := g.Run(t.Context(), "rebase", "feature"); err != nil || r.ExitCode != 1 {
					t.Fatal(r, err)
				}
				if tc.state == "unmerged" {
					testutil.Must(t, g, "rebase", "--quit")
				}
			case "empty":
				args = []string{"resolve"}
			case "missing":
				args = []string{"revert", "--continue"}
			}
			t.Chdir(g.Dir)
			head := testutil.Must(t, g, "rev-parse", "HEAD")
			before := testutil.Must(t, g, "status", "--porcelain")
			index := testutil.Must(t, g, "ls-files", "--stage")
			f := &testutil.FakeResolver{}
			app := application.Application{Resolver: f}
			var out, diag bytes.Buffer
			exit := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diag}, app)
			if exit != 2 || out.Len() != 0 || !strings.Contains(diag.String(), tc.advice) || len(f.Calls) != 0 {
				t.Fatal(exit, out.String(), diag.String())
			}
			if testutil.Must(t, g, "rev-parse", "HEAD") != head || testutil.Must(t, g, "status", "--porcelain") != before || testutil.Must(t, g, "ls-files", "--stage") != index {
				t.Fatal("preflight changed Git state")
			}
			report := readExecutionReport(t, app, "")
			p := report.Summary.Outcome.Failure
			if p == nil || p.Category != "git" || p.Code != tc.code || p.Stage != "preflight" {
				t.Fatal(p)
			}
			diag.Reset()
			if code := cli.RunCLI(t.Context(), []string{"audit", "show"}, "test", cli.Streams{Out: &out, Err: &diag}, app); code != 0 || !strings.Contains(out.String(), tc.advice) {
				t.Fatal(code, out.String(), diag.String())
			}
		})
	}
}

func TestBusyCheckoutDoesNotSuggestTakingOver(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	g := testutil.Conflicted(t)
	t.Chdir(g.Dir)
	lock, err := locking.Acquire(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()

	var diag bytes.Buffer
	code := cli.RunCLI(t.Context(), []string{"merge", "--continue"}, "test", cli.Streams{Err: &diag}, application.Application{})
	if code != 2 || !strings.Contains(diag.String(), "wait before retrying") ||
		strings.Contains(diag.String(), "--continue") || strings.Contains(diag.String(), "--abort") {
		t.Fatal(code, diag.String())
	}
}
