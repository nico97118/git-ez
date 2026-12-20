// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestResolveLeavesNativeRebaseAtItsCurrentStop(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, tc := range []struct {
		name, input string
	}{
		{"automatic", ""},
		{"accept", "a\n"},
		{"quit", "q\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			g := testutil.Conflicted(t)
			testutil.Must(t, g, "merge", "--abort")
			testutil.Must(t, g, "switch", "feature")
			testutil.Must(t, g, "config", "ez.model", "fixture")
			testutil.Must(t, g, "config", "rerere.enabled", "false")
			stop, err := g.Run(ctx, "rebase", "main")
			if err != nil || stop.ExitCode != 1 {
				t.Fatal(stop, err)
			}
			head := testutil.Must(t, g, "rev-parse", "HEAD")
			feature := testutil.Must(t, g, "rev-parse", "feature")
			replayed := testutil.Must(t, g, "rev-parse", "REBASE_HEAD")
			index := testutil.Must(t, g, "ls-files", "--stage")
			testutil.Write(t, g, "local.txt", "keep me\n")

			text := "combined\n"
			f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Combine both changes", Confidence: .95}}
			var out, diagnostics bytes.Buffer
			t.Chdir(g.Dir)
			args := []string{"resolve", "--check", "grep -qx combined file.txt && git ls-files -u | grep -q file.txt && echo checked >> .git/checks"}
			if tc.input == "" {
				args = append(args, "--assume-yes")
			}
			code := cli.RunCLI(ctx, args, "test", cli.Streams{In: strings.NewReader(tc.input), Out: &out, Err: &diagnostics}, application.Application{Resolver: f})
			if data, err := os.ReadFile(".git/checks"); err != nil || string(data) != "checked\n" {
				t.Fatal(string(data), err, diagnostics.String())
			}
			if len(f.Calls) != 1 || f.Calls[0].HeadOID != head || f.Calls[0].Branch != "feature" {
				t.Fatal(f.Calls, diagnostics.String())
			}
			if testutil.Must(t, g, "rev-parse", "HEAD") != head ||
				testutil.Must(t, g, "rev-parse", "feature") != feature ||
				testutil.Must(t, g, "rev-parse", "REBASE_HEAD") != replayed ||
				testutil.Must(t, g, "ls-files", "--others", "--exclude-standard") != "local.txt" {
				t.Fatal("resolve changed the rebase position or unrelated file")
			}
			if tc.input != "" && (!strings.Contains(diagnostics.String(), "[a] Stage 1 file") ||
				!strings.Contains(diagnostics.String(), "Git will not continue automatically.")) {
				t.Fatal(diagnostics.String())
			}
			if tc.name == "quit" {
				raw, err := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
				if err != nil || string(raw) != text || code == 0 || testutil.Must(t, g, "ls-files", "--stage") != index {
					t.Fatal(code, diagnostics.String())
				}
				return
			}
			if code != 0 || testutil.Must(t, g, "ls-files", "--unmerged") != "" ||
				testutil.Must(t, g, "show", ":file.txt") != "combined" ||
				!strings.Contains(diagnostics.String(), "Resolutions staged.") ||
				!strings.Contains(diagnostics.String(), gitAt(g.Dir)+" rebase --continue") {
				t.Fatal(code, diagnostics.String())
			}

			testutil.Write(t, g, "file.txt", "reviewed by the caller\n")
			testutil.Must(t, g, "add", "file.txt")
			testutil.Must(t, g, "rebase", "--continue")
			if testutil.Must(t, g, "symbolic-ref", "--short", "HEAD") != "feature" ||
				testutil.Must(t, g, "show", "HEAD:file.txt") != "reviewed by the caller" ||
				testutil.Must(t, g, "show", "-s", "--format=%B", "HEAD") != "feature" {
				t.Fatal("native Git did not retain the caller's final resolution and message")
			}
		})
	}
}

func TestResolveSuggestsOnlyThePausedNativeOperation(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, op := range []string{"merge", "am", "rebase", "cherry-pick", "revert", "none"} {
		t.Run(op, func(t *testing.T) {
			g := testutil.Conflicted(t)
			if op == "none" {
				testutil.Must(t, g, "merge", "--quit")
			} else if op != "merge" {
				testutil.Must(t, g, "merge", "--abort")
				args := []string{op, "feature"}
				if op == "rebase" {
					args = []string{"rebase", "--apply", "feature"}
				} else if op == "am" {
					patch := testutil.Must(t, g, "format-patch", "-1", "--output-directory", t.TempDir(), "feature")
					args = []string{"am", "--3way", patch}
				}
				if r, err := g.Run(t.Context(), args...); err != nil || r.ExitCode == 0 || testutil.Must(t, g, "ls-files", "-u") == "" {
					t.Fatal(r, err)
				}
			}
			t.Chdir(g.Dir)
			testutil.Must(t, g, "config", "ez.model", "fixture")
			testutil.Must(t, g, "config", "ez.endpoint", "http://127.0.0.1:1")
			head := testutil.Must(t, g, "rev-parse", "HEAD")
			text := "combined\n"
			f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Combine both changes", Confidence: .95}}
			var out, diag bytes.Buffer
			code := cli.RunCLI(t.Context(), []string{"resolve", "-y"}, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{Resolver: f})
			if code != 0 || testutil.Must(t, g, "rev-parse", "HEAD") != head || testutil.Must(t, g, "show", ":file.txt") != "combined" {
				t.Fatal(code, diag.String())
			}
			if op == "none" {
				if strings.Contains(diag.String(), "--continue") {
					t.Fatal(diag.String())
				}
				return
			}
			review := strings.Index(diag.String(), gitAt(g.Dir)+" diff --cached")
			resume := strings.Index(diag.String(), gitAt(g.Dir)+" "+op+" --continue")
			if review < 0 || resume < review || strings.Count(diag.String(), "--continue") != 1 {
				t.Fatal(diag.String())
			}
		})
	}
}

func TestResolveWithoutConflictsDoesNotRequireModelConfiguration(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Repo(t)
	testutil.Must(t, g, "config", "ez.timeout", "invalid")
	var diagnostics bytes.Buffer
	t.Chdir(g.Dir)
	code := cli.RunCLI(context.Background(), []string{"resolve"}, "test", cli.Streams{Err: &diagnostics}, application.Application{})
	if code != 2 || !strings.Contains(diagnostics.String(), "No unmerged index entries") {
		t.Fatal(code, diagnostics.String())
	}
}
