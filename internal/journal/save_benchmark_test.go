// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package journal_test

import (
	"fmt"
	"testing"

	"github.com/nico97118/git-ez-go/internal/journal"
)

func BenchmarkSaveConflicts(b *testing.B) {
	for _, n := range []int{1, 50, 500, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			items := make([]any, n)
			for i := range items {
				items[i] = map[string]any{"number": i + 1, "id": fmt.Sprint(i), "stop_id": fmt.Sprint(i), "path": "config.txt", "status": "applied", "application": "staged", "index_verified": true, "integration": "advanced", "evidence": map[string]any{"file": fmt.Sprintf("conflicts/conflict-%04d.diff", i+1), "kind": "resolution"}}
			}
			j, err := journal.Scratch(b.TempDir(), map[string]any{"conflicts": items}, "synthetic-token")
			if err != nil {
				b.Fatal(err)
			}
			defer j.Close()
			if err = j.Promote(); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := j.Save(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
