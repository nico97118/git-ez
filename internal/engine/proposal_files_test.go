// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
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
