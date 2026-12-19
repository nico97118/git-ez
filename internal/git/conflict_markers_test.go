// SPDX-License-Identifier: GPL-3.0-only

package git_test

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestSeparatorsMatchGitDiffCheck(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Commit(t, g, "api.rst", "Introduction\n", "base")
	for _, width := range []int{3, 7, 10} {
		testutil.Write(t, g, ".gitattributes", "api.rst conflict-marker-size="+strconv.Itoa(width)+"\n")
		for _, line := range []string{"===", "======", "=======", "========", "==========", "=============",
			"======= extra", "=======\tlabel", "=======\r", "=======suffix", " =======", "=======\n"} {
			raw := "Introduction\n" + line
			testutil.Write(t, g, "api.rst", raw)
			r, err := g.Run(t.Context(), "diff", "--check", "--", "api.rst")
			if err != nil || (r.ExitCode != 0 && r.ExitCode != 2) {
				t.Fatal(err, r.ExitCode, string(r.Stderr))
			}
			want := bytes.Contains(r.Stdout, []byte("leftover conflict marker"))
			if got := len(git.ConflictMarkers([]byte(raw), width)) != 0; got != want {
				t.Errorf("width %d, line %q: got %t, git diff --check reports %t", width, line, got, want)
			}
		}
	}
}

func TestExplicitMarkersRemainBlocking(t *testing.T) {
	for _, line := range []string{"<<<<<<< HEAD", "||||||| base", ">>>>>>>", "<<<<<<<<nested", ">>>>>>>>>> other"} {
		if len(git.ConflictMarkers([]byte("text\n"+line), 12)) == 0 {
			t.Errorf("accepted %q", line)
		}
	}
	for _, line := range []string{"<<< ours", "||| base", ">>> theirs"} {
		if len(git.ConflictMarkers([]byte(line), 3)) == 0 {
			t.Errorf("accepted short marker %q", line)
		}
	}
}

func TestOnlyAddedSeparatorsAreRejected(t *testing.T) {
	g := testutil.Repo(t)
	const title = "Testing\n=======\n\n"
	testutil.Commit(t, g, "docs.rst", title+"base\n", "base")
	testutil.Commit(t, g, "other.rst", title+"old\n", "supporting file")
	testutil.Must(t, g, "switch", "-c", "topic")
	testutil.Commit(t, g, "docs.rst", title+"theirs\n", "topic")
	testutil.Must(t, g, "switch", "main")
	testutil.Commit(t, g, "docs.rst", title+"ours\n", "main")
	r, err := g.Run(t.Context(), "merge", "topic")
	if err != nil || r.ExitCode != 1 {
		t.Fatal(err, r.ExitCode)
	}
	for _, path := range []string{"docs.rst", "other.rst"} {
		// The editor may be checking private bytes that differ from the worktree.
		for _, tc := range []struct {
			text   string
			reject bool
		}{
			{"New section\n===========\n\n" + title + "combined\n", false},
			{title + "combined\n=======\n", true},
			{title + "<<<<<<< HEAD\n", true},
			{title + "||||||| base\n", true},
			{title + ">>>>>>> other\n", true},
		} {
			markers, err := g.ProposalMarkers(t.Context(), path, []byte(tc.text), 7, 1024)
			if got := len(markers) > 0; err != nil || got != tc.reject {
				t.Errorf("%s %q: reject=%t, err=%v", path, tc.text, got, err)
			}
		}
	}
}
