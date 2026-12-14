// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestEnginePreservesWorktreeWhitespace(t *testing.T) {
	parent := t.TempDir()

	for _, name := range []string{"repo", "repo ", "repo\t", "repo\n"} {
		path := filepath.Join(parent, name)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		g, err := git.New(path)
		if err != nil {
			t.Fatal(err)
		}
		g.Env = testutil.Environment()
		testutil.Must(t, g, "init", "-b", "main")
		e := newEngine(t, g, nil)
		if e.Git.Dir != g.Dir {
			t.Fatalf("expected worktree %q, selected %q", g.Dir, e.Git.Dir)
		}
	}
}
