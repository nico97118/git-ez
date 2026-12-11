// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestRevert(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_EDITOR", "true")

	for _, scenario := range []string{"clean", "conflict", "rejected"} {
		t.Run(scenario, func(t *testing.T) {
			g := testutil.Repo(t)
			testutil.Commit(t, g, "file.txt", "base\n", "base")
			target := testutil.Commit(t, g, "file.txt", "reverted\n", "change to revert")
			testutil.Must(t, g, "config", "ez.model", "deterministic")
			if scenario != "clean" {
				testutil.Commit(t, g, "file.txt", "current\n", "later change")
			}
			before := testutil.Must(t, g, "rev-parse", "HEAD")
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
			code := cli.RunCLI(context.Background(), []string{"revert", target, "--repo", g.Dir, "-y"}, "test", streams, app)
			want := "base"
			switch scenario {
			case "clean":
				if len(fake.Calls) != 0 {
					t.Fatal("model called for a clean revert")
				}
			case "conflict":
				want = strings.TrimSpace(merged)
				if len(fake.Calls) != 1 || fake.Calls[0].Operation != "revert" || fake.Calls[0].Target.OID != target || len(fake.Calls[0].Conflicts) != 1 {
					t.Fatalf("unexpected resolver input: %+v", fake.Calls)
				}
				c := fake.Calls[0].Conflicts[0]
				if c.Base == nil || *c.Base != "reverted\n" || c.Ours == nil || *c.Ours != "current\n" || c.Theirs == nil || *c.Theirs != "base\n" {
					t.Fatalf("unexpected inverse conflict stages: %+v", c)
				}
			case "rejected":
				want = strings.TrimSpace(merged)
				if code == 0 || testutil.Must(t, g, "ls-files", "--unmerged") == "" ||
					testutil.Must(t, g, "rev-parse", "REVERT_HEAD") != target ||
					!strings.Contains(diagnostics.String(), "git ez revert --continue") {
					t.Fatalf("rejected proposal lost its revert state: %d %s %s", code, &out, &diagnostics)
				}
				testutil.Write(t, g, "file.txt", merged)
				testutil.Must(t, g, "add", "file.txt")
				code = cli.RunCLI(context.Background(), []string{"revert", "--continue", "--repo", g.Dir, "--check", "test \"$(cat file.txt)\" = resolved"}, "test", streams, app)
			}
			if code != 0 || testutil.Must(t, g, "status", "--porcelain") != "" ||
				testutil.Must(t, g, "rev-parse", "HEAD^") != before || testutil.Must(t, g, "show", "HEAD:file.txt") != want {
				t.Fatalf("unexpected revert result: %d %s %s", code, &out, &diagnostics)
			}
			if !strings.Contains(testutil.Must(t, g, "log", "-1", "--format=%B"), "This reverts commit "+target) {
				t.Fatal("native revert message was lost")
			}
		})
	}
}
