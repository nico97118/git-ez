// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestArbitrationPreservesEarlierRebaseSteps(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Commit(t, g, "file.txt", "base\n", "base")
	testutil.Commit(t, g, "support.txt", "initial\n", "support")
	testutil.Must(t, g, "checkout", "-b", "feature")
	testutil.Commit(t, g, "support.txt", "replayed\n", "compatible step")
	testutil.Commit(t, g, "file.txt", "feature\n", "conflicting step")
	feature := testutil.Must(t, g, "rev-parse", "HEAD")
	testutil.Must(t, g, "checkout", "main")
	testutil.Commit(t, g, "file.txt", "main\n", "upstream")
	upstream := testutil.Must(t, g, "rev-parse", "HEAD")
	testutil.Must(t, g, "checkout", "feature")

	var stopHead, stopIndex string
	r := resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		stopHead = stop.HeadOID
		stopIndex = testutil.Must(t, g, "ls-files", "--stage")
		testutil.Write(t, g, "file.txt", "partial\n")
		testutil.Write(t, g, "support.txt", "partial support change\n")
		// Even a resolver returning a proposal after the callback cannot stage it.
		_ = stop.Arbitrate(ctx, resolver.ArbitrationRequest{
			Kind: resolver.UndeterminedIntent, OursIntent: "Apply the upstream rule",
			TheirsIntent: "Policy missing from the commit", Reason: "The expected policy is unspecified",
			Question: "Which rule should apply?",
		})
		return resolver.Decision{Rationale: "Partial proposal", Confidence: 1}, nil
	})
	result, err := newEngine(t, g, r).Run(context.Background(), engine.Request{Operation: "rebase", Target: "main"})
	if failure.ExitCode(err) != 1 || result.Status != "arbitration_required" || result.Integrated {
		t.Fatalf("unexpected result %+v, %v", result, err)
	}
	if testutil.Must(t, g, "rev-parse", "HEAD") != stopHead || testutil.Must(t, g, "rev-parse", "HEAD^") != upstream ||
		testutil.Must(t, g, "rev-parse", "feature") != feature || testutil.Must(t, g, "ls-files", "--stage") != stopIndex {
		t.Fatal("rebase topology or index changed")
	}
	content, err := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
	if err != nil || string(content) != "partial\n" {
		t.Fatalf("conflict content changed: %q, %v", content, err)
	}
	support, err := os.ReadFile(filepath.Join(g.Dir, "support.txt"))
	if err != nil || string(support) != "partial support change\n" {
		t.Fatalf("tracked non-conflict edit was lost: %q, %v", support, err)
	}
	audit := view(t, result)
	requests, _ := audit["arbitrations"].([]any)
	if audit["status"] != "arbitration_required" || len(requests) != 1 {
		t.Fatalf("unexpected audit: %v", audit)
	}
	attempt := audit["reviews"].([]any)[0].(map[string]any)
	if _, exists := attempt["resolution"]; exists || attempt["application"] != "not_staged" {
		t.Fatalf("arbitration was treated as a proposal: %v", attempt)
	}
}
