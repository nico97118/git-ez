// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package testutil

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/nico97118/git-ez-go/internal/journal"
)

// AuditFile checks the stored bytes independently of the CLI reader.
// An empty ID requires a single session or proposal in the log.
func AuditFile(t *testing.T, dir, log, id, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, log))
	if err != nil {
		t.Fatal(err)
	}
	var match journal.EvidenceRecord
	count := 0
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var rec journal.EvidenceRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatal(err)
		}
		if rec.ID != "" && (id == "" || id == rec.ID) {
			match = rec
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one record for %q in %s, got %d", id, log, count)
	}
	if hash, ok := match.Blobs[name]; ok {
		b, err := os.ReadFile(filepath.Join(dir, "artifacts", hash))
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%x", sha256.Sum256(b)) != hash {
			t.Fatalf("invalid digest for %s", name)
		}
		return b
	}
	if ref, ok := match.Shared[name]; ok {
		var shared struct{ Value json.RawMessage }
		if ref.Offset < 0 || ref.Length <= 0 || ref.Offset > int64(len(raw))-ref.Length {
			t.Fatalf("invalid range for %s", name)
		}
		if err := json.Unmarshal(raw[ref.Offset:ref.Offset+ref.Length], &shared); err != nil {
			t.Fatal(err)
		}
		return shared.Value
	}
	b, ok := match.Files[name]
	if !ok {
		t.Fatalf("missing evidence %s", name)
	}
	return b
}
