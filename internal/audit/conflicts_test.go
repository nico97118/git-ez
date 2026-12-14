// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAmbiguousRunPrefix(t *testing.T) {
	dir := t.TempDir()
	for _, suffix := range []string{"0", "1"} {
		if err := os.MkdirAll(filepath.Join(dir, "ez", "audits", "abcdef01"+strings.Repeat(suffix, 24)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ResolvePrefix(dir, "abcdef01"); err == nil || !strings.Contains(err.Error(), "Ambiguous") {
		t.Fatal(err)
	}
	if _, err := ResolvePrefix(dir, "abcdef012"); err == nil {
		t.Fatal("missing ID accepted")
	}
	if id, err := ResolvePrefix(dir, "abcdef010"); err != nil || len(id) != 32 {
		t.Fatal(id, err)
	}
}
