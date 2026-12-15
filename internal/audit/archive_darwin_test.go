// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package audit

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveThroughSystemTemporaryAlias(t *testing.T) {
	t.Setenv("TMPDIR", "/private/tmp")
	g, _, r := prepareRun(t)
	if err := Publish(context.Background(), g, r, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "copy.audit")
	data, err := os.ReadFile(filepath.Join(filepath.Dir(*r.AuditPath), evidenceName))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	alias := strings.TrimPrefix(p, "/private")
	for _, name := range []string{p, alias} {
		err = ShowArchive(context.Background(), name, true, false, &bytes.Buffer{}, &bytes.Buffer{})
		if err != nil {
			t.Fatal(name, err)
		}
	}
	link := filepath.Join(filepath.Dir(alias), "custom")
	if err := os.Symlink(filepath.Dir(p), link); err != nil {
		t.Fatal(err)
	}
	if err := ShowArchive(context.Background(), filepath.Join(link, "copy.audit"), true, false, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted nested symlink")
	}
}
