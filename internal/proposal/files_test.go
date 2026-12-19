// SPDX-License-Identifier: GPL-3.0-only
package proposal_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/proposal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestCandidatesDistinguishExistingAndNewDeletions(t *testing.T) {
	g := testutil.Repo(t)
	for _, path := range []string{"existing", "new"} {
		testutil.Commit(t, g, path, "tracked", "add "+path)
	}
	for _, path := range []string{"existing", "new"} {
		if err := os.Remove(filepath.Join(g.Dir, path)); err != nil {
			t.Fatal(err)
		}
	}
	baseline := map[string]*git.Fingerprint{"existing": nil}
	files, err := proposal.Candidates(context.Background(), g, nil, baseline, nil)
	if err != nil || len(files) != 1 || files[0].Path != "new" {
		t.Fatal(files, err)
	}
	if content, err := files[0].Read(t.Context(), g, 128); err != nil || content != nil {
		t.Fatal(content, err)
	}
}

func TestCandidatesKeepAdmittedWidthsAndReadSupportingAttributes(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Commit(t, g, ".gitattributes", "* conflict-marker-size=3\nb conflict-marker-size=5\n", "attributes")
	for _, path := range []string{"a", "b", "c"} {
		testutil.Write(t, g, path, "===\n")
	}
	conflicts := []resolver.Conflict{{Path: "a", MarkerSize: 4}}
	files, err := proposal.Candidates(context.Background(), g, conflicts, nil, nil)
	if err != nil || len(files) != 3 {
		t.Fatal(files, err)
	}
	for i, width := range []int{4, 5, 3} {
		if files[i].MarkerSize != width {
			t.Fatal(files)
		}
		_, err := files[i].Read(t.Context(), g, 128)
		if width == 3 {
			if !failure.IsKind(err, failure.Execution) {
				t.Fatalf("accepted new separator at the configured width: %v", err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSupportingFileSizeCountsBytesAndIncludesBoundary(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Commit(t, g, "support.txt", "old", "base")
	testutil.Write(t, g, "support.txt", "éé")
	files, err := proposal.Candidates(context.Background(), g, nil, nil, nil)
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if text, err := files[0].Read(t.Context(), g, 4); err != nil || text == nil || *text != "éé" {
		t.Fatal(text, err)
	}
	if _, err := files[0].Read(t.Context(), g, 3); !failure.IsKind(err, failure.FileSize) {
		t.Fatal(err)
	}
}
