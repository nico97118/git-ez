// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/testutil"
	"github.com/nico97118/git-ez-go/internal/validation"
)

func TestRecordConflict(t *testing.T) {
	for _, mode := range []string{"assisted", "continue", "check failure"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			g, f := fixture(t)
			testutil.Commit(t, g, "caller.txt", "original\n", "Add caller")
			before := testutil.Must(t, g, "rev-parse", "HEAD")
			target := testutil.Must(t, g, "rev-parse", "main")
			hook := []byte("#!/bin/sh\ngit rev-parse HEAD >> \"$(git rev-parse --git-path merge-hook-head)\"\n")
			hooks := filepath.Join(g.Dir, ".git", "hooks")
			if err := os.MkdirAll(hooks, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(hooks, "post-commit"), hook, 0755); err != nil {
				t.Fatal(err)
			}
			adapted := "adapted\n"
			f.Edits["caller.txt"] = &adapted
			q := engine.Request{
				Operation: "merge", Target: "main", RecordConflict: true,
				Validation: []string{"/bin/sh", "-c", "git rev-parse --verify -q MERGE_HEAD || git rev-parse --verify HEAD^2"},
			}
			if mode == "continue" {
				r, err := g.Run(ctx, "merge", "--no-edit", "main")
				if err != nil || r.ExitCode != 1 {
					t.Fatalf("Expected a native conflict: %+v %v", r, err)
				}
				testutil.Write(t, g, "file.txt", "combined\n")
				testutil.Write(t, g, "caller.txt", adapted)
				testutil.Must(t, g, "add", "file.txt", "caller.txt")
				testutil.Write(t, g, ".git/MERGE_MSG", "Merge upstream\n\n"+strings.Repeat("Long merge message line\n", 10000))
				q.Target, q.Continue, q.Validation = "", true, nil
			}
			if mode == "check failure" {
				q.Validation[2] = "git rev-parse --verify -q MERGE_HEAD"
			}

			r, err := newEngine(t, g, f).Run(ctx, q)
			head := testutil.Must(t, g, "rev-parse", "HEAD")
			if mode == "check failure" {
				if err == nil || !r.Integrated || r.FinalValidation != validation.Failed || r.ResultOID != head ||
					testutil.Must(t, g, "rev-list", "--parents", "-1", head) != head+" "+before+" "+target {
					t.Fatalf("Expected to retain the native merge after a failed check: %+v %v", r, err)
				}
				return
			}
			if err != nil || !r.Integrated || r.ResultOID != head {
				t.Fatalf("Expected a recorded resolution: %+v %v", r, err)
			}
			raw := testutil.Must(t, g, "rev-parse", "HEAD^")
			if got := testutil.Must(t, g, "rev-list", "--parents", "-1", raw); got != raw+" "+before+" "+target {
				t.Fatalf("Unexpected raw merge parents: %s", got)
			}
			if !strings.Contains(testutil.Must(t, g, "show", raw+":file.txt"), "<<<<<<<") ||
				testutil.Must(t, g, "show", raw+":caller.txt") != "original" ||
				testutil.Must(t, g, "show", "HEAD:file.txt") != "combined" ||
				testutil.Must(t, g, "show", "HEAD:caller.txt") != "adapted" ||
				testutil.Must(t, g, "status", "--porcelain") != "" {
				t.Fatal("Unexpected raw or resolved content")
			}
			if mode == "continue" && len(f.Calls) != 0 {
				t.Fatal("Continuation called the resolver after manual staging")
			}
			if mode == "assisted" && !strings.Contains(testutil.Must(t, g, "show", "-s", "--format=%B", head), "Git-Ez: assisted conflict resolution by deterministic") {
				t.Fatal("Resolution commit lost the assistance trailer")
			}
			observed, err := os.ReadFile(filepath.Join(g.Dir, ".git", "merge-hook-head"))
			native := strings.TrimSpace(string(observed))
			if err != nil || len(strings.Fields(native)) != 1 || native == head {
				t.Fatalf("Expected the hook to observe only the native merge: %q, %v", native, err)
			}
			if got := testutil.Must(t, g, "rev-parse", native+"^{tree}"); got != testutil.Must(t, g, "rev-parse", "HEAD^{tree}") {
				t.Fatal("Resolution tree differs from the native merge")
			}
			nativeMessage := testutil.Must(t, g, "show", "-s", "--format=%B", native)
			if got := testutil.Must(t, g, "show", "-s", "--format=%B", head); got != "Resolve merge conflicts\n\n"+nativeMessage {
				t.Fatal("Resolution commit did not retain the native message")
			}
		})
	}
}

func TestRecordConflictLeavesFastForwardUnchanged(t *testing.T) {
	g, f := fixture(t)
	testutil.Must(t, g, "checkout", "-b", "candidate", "main^")
	target := testutil.Must(t, g, "rev-parse", "main")
	r := run(t, newEngine(t, g, f), engine.Request{Operation: "merge", Target: "main", RecordConflict: true})
	if r.ResultOID != target || len(f.Calls) != 0 {
		t.Fatalf("Expected a native fast-forward: %+v", r)
	}
}

func TestRecordConflictContinuationPreservesLocalEdits(t *testing.T) {
	ctx := context.Background()
	g, f := fixture(t)
	testutil.Commit(t, g, "caller.txt", "original\n", "Add caller")
	merge, err := g.Run(ctx, "merge", "main")
	if err != nil || merge.ExitCode != 1 {
		t.Fatalf("Expected a native conflict: %+v %v", merge, err)
	}
	raw := testutil.Must(t, g, "rev-parse", "AUTO_MERGE^{tree}")
	testutil.Write(t, g, "file.txt", "combined\n")
	testutil.Must(t, g, "add", "file.txt")
	resolved := testutil.Must(t, g, "write-tree")
	testutil.Write(t, g, "caller.txt", "local edit\n")
	testutil.Write(t, g, "build.log", "local output\n")

	run(t, newEngine(t, g, f), engine.Request{Operation: "merge", Continue: true, RecordConflict: true})
	if got := testutil.Must(t, g, "rev-parse", "HEAD^1^{tree}"); got != raw {
		t.Fatalf("Raw merge tree = %s, want %s", got, raw)
	}
	if got := testutil.Must(t, g, "rev-parse", "HEAD^{tree}"); got != resolved {
		t.Fatalf("Resolution tree = %s, want staged tree %s", got, resolved)
	}
	for path, want := range map[string]string{"caller.txt": "local edit\n", "build.log": "local output\n"} {
		got, err := os.ReadFile(filepath.Join(g.Dir, path))
		if err != nil || string(got) != want {
			t.Fatalf("Local file %s = %q, want %q: %v", path, got, want, err)
		}
	}
	if got := testutil.Must(t, g, "write-tree"); got != resolved {
		t.Fatalf("Final index tree = %s, want %s", got, resolved)
	}
}

func TestRecordConflictContinuationRequiresNativeEvidence(t *testing.T) {
	for _, mode := range []string{"clean", "cleared resolve-undo", "homonymous tag"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			g, f := fixture(t)
			if mode == "clean" {
				testutil.Must(t, g, "checkout", "-b", "clean-upstream", "main^")
				testutil.Commit(t, g, "upstream.txt", "upstream\n", "Add upstream file")
				testutil.Must(t, g, "checkout", "feature")
				testutil.Must(t, g, "merge", "--no-commit", "clean-upstream")
			} else {
				r, err := g.Run(ctx, "merge", "main")
				if err != nil || r.ExitCode != 1 {
					t.Fatalf("Expected a native conflict: %+v %v", r, err)
				}
				testutil.Write(t, g, "file.txt", "resolved\n")
				testutil.Must(t, g, "add", "file.txt")
				if mode == "cleared resolve-undo" {
					testutil.Must(t, g, "update-index", "--clear-resolve-undo")
				}
				if mode == "homonymous tag" {
					testutil.Must(t, g, "update-ref", "--no-deref", "-d", "AUTO_MERGE")
					testutil.Must(t, g, "tag", "AUTO_MERGE", "main")
				}
			}
			head := testutil.Must(t, g, "rev-parse", "HEAD")
			upstream := testutil.Must(t, g, "rev-parse", "MERGE_HEAD")
			index := testutil.Must(t, g, "ls-files", "--stage")
			want := "no evidence of a merge conflict"
			if mode == "homonymous tag" {
				want = "requires the native AUTO_MERGE tree"
			}
			r, err := newEngine(t, g, f).Run(ctx, engine.Request{Operation: "merge", Continue: true, RecordConflict: true})
			if err == nil || !strings.Contains(err.Error(), want) || r.Integrated ||
				testutil.Must(t, g, "rev-parse", "HEAD") != head ||
				testutil.Must(t, g, "rev-parse", "MERGE_HEAD") != upstream ||
				testutil.Must(t, g, "ls-files", "--stage") != index {
				t.Fatalf("Expected refusal before native continuation: %+v %v", r, err)
			}
		})
	}
}

func TestRecordConflictWithRerere(t *testing.T) {
	ctx := context.Background()
	g, f := fixture(t)
	before := testutil.Must(t, g, "rev-parse", "HEAD")
	testutil.Must(t, g, "config", "rerere.enabled", "true")
	testutil.Must(t, g, "config", "rerere.autoupdate", "true")
	r, err := g.Run(ctx, "merge", "--no-edit", "main")
	if err != nil || r.ExitCode != 1 {
		t.Fatalf("Expected a native conflict: %+v %v", r, err)
	}
	testutil.Write(t, g, "file.txt", "remembered\n")
	testutil.Must(t, g, "add", "file.txt")
	testutil.Must(t, g, "commit", "--no-edit")
	for _, mode := range []string{"initial", "continue"} {
		t.Run(mode, func(t *testing.T) {
			testutil.Must(t, g, "checkout", "-b", "candidate-"+mode, before)
			q := engine.Request{Operation: "merge", Target: "main", RecordConflict: true}
			if mode == "continue" {
				r, err := g.Run(ctx, "merge", "main")
				if err != nil || r.ExitCode != 1 || testutil.Must(t, g, "ls-files", "--unmerged") != "" {
					t.Fatalf("Expected rerere to have staged a resolution: %+v %v", r, err)
				}
				q.Target, q.Continue = "", true
			}
			run(t, newEngine(t, g, f), q)
			if len(f.Calls) != 0 ||
				!strings.Contains(testutil.Must(t, g, "show", "HEAD^:file.txt"), "<<<<<<<") ||
				testutil.Must(t, g, "show", "HEAD:file.txt") != "remembered" {
				t.Fatal("Expected the raw conflict and the recalled resolution without a resolver call")
			}
		})
	}
}
