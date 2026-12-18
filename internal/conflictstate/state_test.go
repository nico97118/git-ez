// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package conflictstate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestTrackedChangesAreRelativeToTheOriginalStop(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Commit(t, g, "binary", "a\x00b", "binary")
	testutil.Commit(t, g, "script", "version one", "script")
	testutil.Must(t, g, "update-index", "--assume-unchanged", "binary")
	testutil.Must(t, g, "config", "core.fileMode", "false")
	testutil.Write(t, g, "binary", "a\x00c")
	path := filepath.Join(g.Dir, "script")
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	index, err := g.Checked(t.Context(), "ls-files", "--stage", "-z")
	if err != nil {
		t.Fatal(err)
	}
	tracked, err := Track(t.Context(), g, index.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want ...string) {
		t.Helper()
		got, err := tracked.Changed()
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("changed = %v, want %v: %v", got, want, err)
		}
	}
	testutil.Write(t, g, "notes", "untracked")
	check()
	testutil.Write(t, g, "binary", "a\x00b")
	if err := os.Chmod(path, 0755); err != nil {
		t.Fatal(err)
	}
	check("binary", "script")
	testutil.Write(t, g, "binary", "a\x00c")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check("script")
	if err := os.Symlink("missing-target", path); err != nil {
		t.Fatal(err)
	}
	check("script")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, g, "script/notes", "keep")
	if _, err := tracked.Changed(); err == nil {
		t.Fatal("accepted directory replacing a tracked file")
	}
	if raw, err := os.ReadFile(filepath.Join(path, "notes")); err != nil || string(raw) != "keep" {
		t.Fatal("changed the blocking directory", err)
	}
}

func TestControlDetectsAndPreservesConcurrentMetadata(t *testing.T) {
	g := testutil.Conflicted(t)
	control, err := CaptureControl(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	if err := control.Verify(); err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, g, ".git/MERGE_MSG", "changed operation message")
	if err := control.Verify(); err == nil {
		t.Fatal("metadata change not detected")
	}
	if raw, err := os.ReadFile(filepath.Join(g.Dir, ".git", "MERGE_MSG")); err != nil || string(raw) != "changed operation message" {
		t.Fatal("overwrote operation metadata", err)
	}
}
