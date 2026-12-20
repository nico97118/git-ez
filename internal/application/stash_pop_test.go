// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestStashPop(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")

	for _, scenario := range []string{"clean", "conflict", "failed-check", "rejected", "interrupted", "untracked-collision"} {
		t.Run(scenario, func(t *testing.T) {
			g := testutil.Repo(t)
			testutil.Commit(t, g, "file.txt", "base\n", "base")
			testutil.Must(t, g, "config", "ez.model", "deterministic")
			testutil.Write(t, g, "file.txt", "stashed\n")
			testutil.Write(t, g, "extra.txt", "stashed untracked\n")
			push := func() {
				t.Helper()
				cmd := exec.Command("git", "stash", "push", "--include-untracked")
				cmd.Dir, cmd.Env = g.Dir, g.Env
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git stash push: %v: %s", err, output)
				}
			}
			push()
			target := testutil.Must(t, g, "rev-parse", "refs/stash@{0}")
			args := []string{"stash", "pop"}
			var newest string
			if scenario != "clean" {
				testutil.Write(t, g, "newest.txt", "newest\n")
				push()
				newest = testutil.Must(t, g, "rev-parse", "refs/stash@{0}")
				args = append(args, "stash@{1}")
				testutil.Commit(t, g, "file.txt", "current\n", "later change")
				if scenario == "untracked-collision" {
					testutil.Commit(t, g, "extra.txt", "now tracked\n", "track an overlapping path")
				}
			}

			before := testutil.Must(t, g, "rev-parse", "HEAD")
			testutil.Must(t, g, "tag", "stash")
			merged := "resolved\n"
			fake := &testutil.FakeResolver{
				Edits:    map[string]*string{"file.txt": &merged},
				Decision: resolver.Decision{Rationale: "Review both sides", Confidence: .95},
			}
			if scenario == "rejected" {
				fake.Decision.Confidence = .01
			}
			var out, diagnostics bytes.Buffer
			streams := cli.Streams{Out: &out, Err: &diagnostics}
			app := application.Application{Resolver: fake}
			if scenario == "interrupted" {
				app.Resolver = interruptedResolver{}
			}
			t.Chdir(g.Dir)
			if scenario == "failed-check" || scenario == "clean" {
				args = append(args, "--check", "false")
			}
			code := cli.RunCLI(context.Background(), append(args, "-y"), "test", streams, app)
			if scenario == "interrupted" {
				stopped := readExecutionReport(t, app, "")
				if code != 1 || stopped.Summary.Outcome.Status != "interrupted" ||
					testutil.Must(t, g, "ls-files", "-u") == "" ||
					!strings.Contains(testutil.Must(t, g, "diff", "--", "file.txt"), "partial proposal") ||
					testutil.Must(t, g, "stash", "list", "--format=%H") != newest+"\n"+target ||
					!strings.Contains(diagnostics.String(), gitAt(g.Dir)+" stash list") ||
					strings.Contains(diagnostics.String(), "--continue") || strings.Contains(diagnostics.String(), "--abort") {
					t.Fatal(code, stopped.Summary.Outcome, diagnostics.String())
				}
				diagnostics.Reset()
				app.Resolver = fake
				code = cli.RunCLI(t.Context(), []string{"resolve", "-y"}, "test", streams, app)
				finished := readExecutionReport(t, app, "")
				if finished.Summary.ExecutionID == stopped.Summary.ExecutionID || finished.Summary.Outcome.IntegrationCompleted {
					t.Fatal("resolve must record a separate staging-only execution", finished.Summary.Outcome)
				}
				if data, err := os.ReadFile("extra.txt"); err != nil || string(data) != "stashed untracked\n" {
					t.Fatal("lost restored untracked content", string(data), err)
				}
			}
			if testutil.Must(t, g, "rev-parse", "HEAD") != before {
				t.Fatal("stash pop changed HEAD")
			}
			if scenario == "clean" {
				if code != 0 || len(fake.Calls) != 0 || testutil.Must(t, g, "stash", "list") != "" ||
					!strings.Contains(testutil.Must(t, g, "diff", "--", "file.txt"), "+stashed") {
					t.Fatalf("clean pop did not apply and drop the selected stash: %d %s %s", code, &out, &diagnostics)
				}
				return
			}
			if testutil.Must(t, g, "rev-parse", "refs/stash@{0}") != newest ||
				testutil.Must(t, g, "rev-parse", "refs/stash@{1}") != target {
				t.Fatal("stash list changed after a conflict")
			}
			if scenario == "failed-check" && len(fake.Calls) != 3 {
				t.Fatal(len(fake.Calls), diagnostics.String())
			}
			if scenario == "failed-check" || scenario == "rejected" || scenario == "untracked-collision" {
				if !strings.Contains(diagnostics.String(), gitAt(g.Dir)+" stash list") ||
					!strings.Contains(diagnostics.String(), "1 unmerged path") ||
					strings.Contains(diagnostics.String(), "--continue") || strings.Contains(diagnostics.String(), "--abort") {
					t.Fatal(diagnostics.String())
				}
				if code == 0 || testutil.Must(t, g, "ls-files", "--unmerged") == "" {
					t.Fatalf("native failure lost its unresolved state: %d %s %s", code, &out, &diagnostics)
				}
				if scenario == "untracked-collision" && (len(fake.Calls) != 0 ||
					!strings.Contains(diagnostics.String(), "untracked files from") ||
					testutil.Must(t, g, "show", ":extra.txt") != "now tracked") {
					t.Fatalf("untracked restore failure was not preserved: %s", &diagnostics)
				}
				return
			}
			if code != 0 || testutil.Must(t, g, "ls-files", "--unmerged") != "" ||
				testutil.Must(t, g, "show", ":file.txt") != strings.TrimSpace(merged) ||
				testutil.Must(t, g, "ls-files", "--others") != "extra.txt" {
				t.Fatalf("stash resolution did not stage the proposal or restore the untracked file: %d %s %s", code, &out, &diagnostics)
			}
			if len(fake.Calls) != 1 || len(fake.Calls[0].Conflicts) != 1 {
				t.Fatalf("unexpected resolver input: %+v", fake.Calls)
			}
			if scenario == "interrupted" {
				if fake.Calls[0].Operation != "resolve" {
					t.Fatal(fake.Calls[0].Operation)
				}
			} else if fake.Calls[0].Operation != "stash-pop" || fake.Calls[0].Target.OID != target {
				t.Fatalf("unexpected resolver input: %+v", fake.Calls)
			}
			c := fake.Calls[0].Conflicts[0]
			if c.Base == nil || *c.Base != "base\n" || c.Ours == nil || *c.Ours != "current\n" || c.Theirs == nil || *c.Theirs != "stashed\n" {
				t.Fatalf("unexpected stash conflict stages: %+v", c)
			}
		})
	}
}
