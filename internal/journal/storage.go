// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package journal

import (
	"io/fs"
	"os"
	"path"
	"strings"
)

const ArchiveBytes = 256 << 20
const ArchiveEntries = 10000

type Storage struct {
	Total      *int64           `json:"total_bytes"`
	Files      int              `json:"files"`
	Categories map[string]int64 `json:"by_category"`
}

// Measure logical bytes inside the held audit root. Never follow links.
func Measure(root *os.Root) Storage {
	return MeasureFS(root.FS())
}

func MeasureFS(tree fs.FS) Storage {
	var total int64
	s := Storage{Categories: map[string]int64{}}
	err := fs.WalkDir(tree, ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fs.ErrInvalid
		}
		category := "metadata"
		switch {
		case name == "evidence.audit":
			category = "archive"
		case strings.HasPrefix(name, "conflicts/"), strings.HasPrefix(name, "conflict-"), strings.HasPrefix(name, "selected-"), strings.HasPrefix(name, "integration-"):
			category = "conflicts"
		case name == "proposals.jsonl", strings.HasPrefix(name, "proposal-"):
			category = "proposals"
		case path.Base(name) == "events.jsonl":
			category = "events"
		case strings.HasPrefix(name, "artifacts/"):
			category = "artifacts"
		case name == "sessions.jsonl", strings.HasPrefix(name, "agent-"):
			category = "agent_other"
		case strings.HasPrefix(name, "validation."):
			category = "validation"
		}
		total += info.Size()
		s.Files++
		s.Categories[category] += info.Size()
		return nil
	})
	if err == nil {
		s.Total = &total
	}
	return s
}

func (j *Journal) NearArchiveLimit() bool {
	if !j.Persistent() {
		return false
	}
	s := Measure(j.root)
	return s.Files >= ArchiveEntries*4/5 || s.Total != nil && *s.Total >= ArchiveBytes*4/5
}
