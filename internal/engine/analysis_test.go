// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

type analyzingResolver struct{ resolver.Resolver }

func (analyzingResolver) Analyze(context.Context, resolver.Stop) (resolver.Analysis, error) {
	return resolver.Analysis{
		Summary:       "Both branches changed the same line.",
		Intent:        "Each branch adds an alternative message.",
		Strategy:      "Keep both messages.",
		Uncertainties: "Message order may matter.",
	}, nil
}

func TestGuidedRebaseShowsPositionAndAnalysisBlocks(t *testing.T) {
	g, r := fixture(t)
	oid := testutil.Must(t, g, "rev-parse", "--short=7", "HEAD")
	testutil.Commit(t, g, "later.txt", "later\n", "later")
	e := newEngine(t, g, analyzingResolver{r})
	var output bytes.Buffer
	e.Err = &output
	e.In = strings.NewReader("\na\n")
	result, err := e.Run(context.Background(), engine.Request{Operation: "rebase", Target: "main", Interactive: true})
	if err != nil || !result.Integrated {
		t.Fatal(result, err)
	}
	for _, block := range []string{
		"Rebasing commit 1/2 — " + oid + "\n\nConflict detected — 1 file\n  file.txt",
		"\nContext\nBoth branches changed the same line.",
		"\nProposed strategy\nKeep both messages.",
		"\nUncertainty\nMessage order may matter.",
		"\nHow should git-ez proceed?\n[Enter] Proceed with proposed strategy\n[g] Provide guidance\n[q] Stop assistance",
	} {
		if !strings.Contains(output.String(), block) {
			t.Fatalf("missing %q in terminal output:\n%s", block, &output)
		}
	}
}
