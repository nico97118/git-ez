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
			j, err := journal.Scratch(b.TempDir(), map[string]any{}, "synthetic-token")
			if err != nil {
				b.Fatal(err)
			}
			defer j.Close()
			for i := range n {
				c := j.NewConflict("config.txt", fmt.Sprint(i), "head", i+1)
				c.Status, c.Application, c.IndexVerified, c.Integration = "applied", "staged", true, "advanced"
				c.Evidence = journal.Patch{File: fmt.Sprintf("conflicts/conflict-%04d.diff", c.Number), Kind: "resolution"}
				j.AddConflict(c)
			}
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
