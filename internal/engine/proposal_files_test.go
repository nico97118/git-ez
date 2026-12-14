// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestProposalDeletesPreviouslyCleanFile(t *testing.T) {
	for _, mode := range []string{"automatic", "interactive"} {
		t.Run(mode, func(t *testing.T) {
			g, f := fixture(t)
			testutil.Commit(t, g, "extra", "text", "extra")
			f.Edits["extra"] = nil
			e := newEngine(t, g, f)
			e.In = strings.NewReader("a\n")
			run(t, e, engine.Request{Operation: "merge", Target: "main", Interactive: mode == "interactive"})
			if status := testutil.Must(t, g, "status", "--porcelain"); status != "" {
				t.Fatal(status)
			}
			if path := testutil.Must(t, g, "ls-tree", "--name-only", "HEAD", "--", "extra"); path != "" {
				t.Fatal("deletion missing from commit")
			}
		})
	}
}

func TestSupportingFileUsesCustomMarkers(t *testing.T) {
	g, f := fixture(t)
	testutil.Commit(t, g, ".gitattributes", "extra conflict-marker-size=3\n", "attr")
	testutil.Commit(t, g, "extra", "text", "extra")
	content := "<<< HEAD\na\n===\nb\n>>> main\n"
	f.Edits["extra"] = &content
	r, err := newEngine(t, g, f).Run(context.Background(), engine.Request{Operation: "merge", Target: "main"})
	if err == nil || !strings.Contains(err.Error(), "conflict markers") || r.Integrated {
		t.Fatalf("accepted extra file with custom conflict markers: %s", testutil.Must(t, g, "show", "HEAD:extra"))
	}
}
