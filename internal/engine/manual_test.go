// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestResolveDetectsNativeOperationMetadataChangesBeforeStaging(t *testing.T) {
	g := testutil.Conflicted(t)
	index := testutil.Must(t, g, "ls-files", "--stage")
	rr := resolverFunc(func(_ context.Context, stop resolver.Stop) (resolver.Decision, error) {
		testutil.Write(t, g, "file.txt", "proposal\n")
		testutil.Write(t, g, filepath.Join(".git", "MERGE_MSG"), "changed by the resolver\n")
		return resolver.Decision{Rationale: "Edited the conflict", Confidence: .95}, nil
	})
	r, err := newEngine(t, g, rr).Run(context.Background(), engine.Request{Operation: "resolve"})
	if err == nil || !strings.Contains(err.Error(), "Git operation metadata changed") ||
		r.Integrated || r.ResolverCalls != 1 || testutil.Must(t, g, "ls-files", "--stage") != index {
		t.Fatal(r, err)
	}
}

func TestResolvePreservesExistingIndexAndWorktreeEdits(t *testing.T) {
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--quit")
	testutil.Write(t, g, "local.txt", "already staged\n")
	testutil.Must(t, g, "add", "local.txt")
	testutil.Write(t, g, "local.txt", "also modified in the worktree\n")
	staged := testutil.Must(t, g, "ls-files", "--stage", "--", "local.txt")
	unstaged := testutil.Must(t, g, "diff", "--", "local.txt")
	text := "combined\n"
	f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Combine both changes", Confidence: .95}}
	ctx, run := journal.WithExecution(context.Background(), "test")

	r, err := newEngine(t, g, f).Run(ctx, engine.Request{Operation: "resolve"})
	if err != nil || r.Status != "succeeded" || r.Integrated || r.ResultOID != "" ||
		testutil.Must(t, g, "ls-files", "--stage", "--", "local.txt") != staged ||
		testutil.Must(t, g, "diff", "--", "local.txt") != unstaged ||
		testutil.Must(t, g, "show", ":file.txt") != "combined" {
		t.Fatal(r, err)
	}
	if view(t, r)["operation"] != "resolve" || run.Summary.Operation.Type != "resolve" ||
		run.Summary.Conflicts.Encountered != 1 || run.Summary.Conflicts.Files != 1 ||
		run.Summary.Conflicts.ResolvedByLLM != 1 || run.Summary.Conflicts.Unresolved != 0 ||
		run.Summary.Resolution.AcceptedProposals != 1 {
		t.Fatal(run.Summary)
	}
}
