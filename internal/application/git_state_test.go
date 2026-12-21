// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/locking"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestGitPreflightAdvice(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("LC_ALL", "C")
	for _, tc := range []struct{ state, code, advice string }{
		{"dirty", "dirty_worktree", "untracked files"},
		{"detached", "detached_head", "switch to a local branch"},
		{"rebase", "operation_in_progress", "existing operation"},
		{"unmerged", "unmerged_index", "ez resolve"},
		{"empty", "no_unmerged_entries", "staged changes"},
		{"missing", "no_active_operation", "operation is active"},
		{"revision", "invalid_revision", "Check the revision name"},
		{"onto", "invalid_revision", "Check the revision name"},
		{"reflog", "invalid_revision", "Check the revision name"},
		{"upstream", "invalid_revision", "Check the revision name"},
		{"secret", "invalid_revision", "Check the revision name"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			g := testutil.Conflicted(t)
			testutil.Must(t, g, "merge", "--abort")
			testutil.Must(t, g, "config", "ez.model", "fixture")
			testutil.Must(t, g, "config", "ez.endpoint", "http://127.0.0.1:1")
			args := []string{"merge", "feature", "--quiet"}
			var invalidRevision, cause string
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
			case "revision":
				invalidRevision = "missing-topic"
				args = []string{"merge", invalidRevision, "--quiet"}
			case "onto":
				invalidRevision = "HEAD^{tree}"
				args = []string{"rebase", "--onto", invalidRevision, "feature"}
			case "reflog":
				invalidRevision, cause = "HEAD@{300}", "log for 'HEAD' only has"
				args = []string{"merge", invalidRevision}
			case "upstream":
				invalidRevision, cause = "@{upstream}", "no upstream configured"
				args = []string{"merge", invalidRevision}
			case "secret":
				testutil.Must(t, g, "config", "ez.apiKey", "fixture-key")
				invalidRevision = "<redacted>^{tree}"
				testutil.Must(t, g, "branch", "fixture-key")
				args = []string{"merge", "fixture-key^{tree}"}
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
			if !strings.Contains(diag.String(), invalidRevision) || !strings.Contains(diag.String(), cause) {
				t.Fatal("missing revision or Git diagnostic", diag.String())
			}
			if strings.Contains(diag.String(), "fixture-key") {
				t.Fatal("diagnostic exposed the configured key")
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

func TestAssistedMergeReportsStagedChangesAfterHookFailure(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--abort")
	testutil.Must(t, g, "config", "ez.model", "fixture")
	testutil.Must(t, g, "config", "ez.endpoint", "http://127.0.0.1:1")
	head := testutil.Must(t, g, "rev-parse", "HEAD")
	rejectCommit(t, g.Dir)
	t.Chdir(g.Dir)
	merged := "merged\n"
	f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &merged}, Decision: resolver.Decision{Rationale: "Combine both changes", Confidence: .95}}
	var out, diag bytes.Buffer
	app := application.Application{Resolver: f}
	streams := cli.Streams{Out: &out, Err: &diag}
	code := cli.RunCLI(t.Context(), []string{"merge", "feature", "-y", "--quiet"}, "test", streams, app)
	if code != 1 || len(f.Calls) != 1 || testutil.Must(t, g, "show", ":file.txt") != "merged" || testutil.Must(t, g, "rev-parse", "HEAD") != head {
		t.Fatal(code, out.String(), diag.String())
	}
	if !strings.Contains(diag.String(), gitAt(g.Dir)+" diff --cached") || !strings.Contains(diag.String(), "hook-refused") ||
		strings.Contains(diag.String(), "Unable to resolve conflicts") || strings.Contains(diag.String(), " ez resolve") {
		t.Fatal(diag.String())
	}

	tree := testutil.Must(t, g, "write-tree")
	target := testutil.Must(t, g, "rev-parse", "feature")
	if err := os.WriteFile(filepath.Join(g.Dir, ".git", "hooks", "pre-commit"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	diag.Reset()
	code = cli.RunCLI(t.Context(), []string{"merge", "--continue", "--quiet"}, "test", streams, app)
	if code != 0 || len(f.Calls) != 1 || testutil.Must(t, g, "rev-parse", "HEAD^{tree}") != tree ||
		testutil.Must(t, g, "log", "-1", "--format=%P") != head+" "+target ||
		testutil.Must(t, g, "status", "--porcelain") != "" {
		t.Fatal("failed to commit the staged merge on retry", code, diag.String())
	}
	report := readExecutionReport(t, app, "")
	if !report.Summary.Operation.Continuation || !report.Summary.Outcome.IntegrationCompleted || report.AuditPath != nil {
		t.Fatal(report.Summary)
	}
}

func rejectCommit(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, ".git", "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho hook-refused >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestFailedNativeContinuationReportsObservedIndex(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")
	for _, state := range []string{"unmerged", "hook", "missing evidence", "detached"} {
		t.Run(state, func(t *testing.T) {
			g := testutil.Conflicted(t)
			t.Chdir(g.Dir)
			testutil.Must(t, g, "config", "ez.timeout", "invalid")
			args := []string{"merge", "--continue", "--quiet"}
			want := gitAt(g.Dir) + " ez resolve"
			if state == "detached" {
				testutil.Must(t, g, "merge", "--abort")
				testutil.Must(t, g, "switch", "--detach")
				if r, err := g.Run(t.Context(), "merge", "feature"); err != nil || r.ExitCode != 1 {
					t.Fatal(r, err)
				}
			} else if state != "unmerged" {
				testutil.Write(t, g, "file.txt", "manual\n")
				testutil.Must(t, g, "add", "file.txt")
				if state == "hook" {
					rejectCommit(t, g.Dir)
					want = gitAt(g.Dir) + " diff --cached"
				} else {
					testutil.Must(t, g, "update-index", "--clear-resolve-undo")
				}
			}
			head := testutil.Must(t, g, "rev-parse", "HEAD")
			index := testutil.Must(t, g, "ls-files", "--stage")
			exit := 2
			if state == "missing evidence" || state == "detached" {
				args = append(args, "--record-conflict")
				want = gitAt(g.Dir) + " merge --continue"
			} else {
				native, err := g.Run(t.Context(), "merge", "--continue")
				if err != nil || native.ExitCode == 0 {
					t.Fatal(native, err)
				}
				exit = native.ExitCode
			}
			var out, diag bytes.Buffer
			f := &testutil.FakeResolver{}
			app := application.Application{Resolver: f}
			code := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diag}, app)
			if code != exit || len(f.Calls) != 0 || !strings.Contains(diag.String(), want) || strings.Contains(diag.String(), "ez merge --continue") ||
				strings.Contains(diag.String(), " ez resolve") != (state == "unmerged") || (state == "hook" && !strings.Contains(diag.String(), "hook-refused")) {
				t.Fatal(code, exit, out.String(), diag.String())
			}
			if testutil.Must(t, g, "rev-parse", "HEAD") != head || testutil.Must(t, g, "ls-files", "--stage") != index {
				t.Fatal("continuation changed the rejected state")
			}
			if report := readExecutionReport(t, app, ""); report.Summary.Outcome.ExitCode != exit || report.Summary.Outcome.IntegrationCompleted {
				t.Fatal(report.Summary.Outcome)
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

func TestRecordConflictFallback(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_EDITOR", "true")
	for _, tc := range []struct{ name, reason string }{
		{"annotated tag", "MERGE_HEAD to name a single commit directly"},
		{"missing tree", "requires the native AUTO_MERGE tree"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := testutil.Conflicted(t)
			t.Chdir(g.Dir)
			if tc.name == "annotated tag" {
				testutil.Must(t, g, "merge", "--abort")
				testutil.Must(t, g, "tag", "-a", "release", "-m", "Annotated release", "feature")
				if r, err := g.Run(t.Context(), "merge", "--no-ff", "release"); err != nil || r.ExitCode != 1 {
					t.Fatal(r, err)
				}
				if testutil.Must(t, g, "cat-file", "-t", "MERGE_HEAD") != "tag" {
					t.Fatal("expected Git to retain the tag object in MERGE_HEAD")
				}
				testutil.Must(t, g, "rev-parse", "--verify", "AUTO_MERGE^{tree}")
			} else {
				testutil.Must(t, g, "update-ref", "-d", "AUTO_MERGE")
			}
			testutil.Write(t, g, "file.txt", "resolved\n")
			testutil.Must(t, g, "add", "file.txt")
			head := testutil.Must(t, g, "rev-parse", "HEAD")
			target := testutil.Must(t, g, "rev-parse", "MERGE_HEAD")
			tree := testutil.Must(t, g, "write-tree")

			var diag bytes.Buffer
			f := &testutil.FakeResolver{}
			code := cli.RunCLI(t.Context(), []string{"merge", "--continue", "--record-conflict"}, "test", cli.Streams{Err: &diag}, application.Application{Resolver: f})
			if code != 2 || len(f.Calls) != 0 || !strings.Contains(diag.String(), tc.reason) ||
				!strings.Contains(diag.String(), gitAt(g.Dir)+" merge --continue") || strings.Contains(diag.String(), "ez merge --continue") {
				t.Fatal(code, diag.String())
			}
			if testutil.Must(t, g, "rev-parse", "HEAD") != head || testutil.Must(t, g, "rev-parse", "MERGE_HEAD") != target ||
				testutil.Must(t, g, "write-tree") != tree {
				t.Fatal("refusal changed the pending merge")
			}
			testutil.Must(t, g, "-c", "core.editor=true", "merge", "--continue")
			if testutil.Must(t, g, "rev-parse", "HEAD^{tree}") != tree {
				t.Fatal("native continuation lost the staged resolution")
			}
		})
	}
}
