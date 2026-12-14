// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"bytes"

	"github.com/nico97118/git-ez-go/internal/git"
)

func (s *session) stageProposal(paths []string, files []fileEvidence, records map[string]map[string]any) (err error) {
	if err = s.checkFiles(files); err != nil {
		return err
	}
	g := s.engine.Git
	indexHints, e := g.IndexHints(s.ctx, paths...)
	if e != nil {
		return e
	}
	var assumed, skipped []string
	for _, path := range paths {
		hint := indexHints[path]
		if hint.AssumeUnchanged {
			assumed = append(assumed, path)
		}
		if hint.SkipWorktree {
			skipped = append(skipped, path)
		}
	}
	hints := []struct {
		flag  string
		paths []string
	}{
		{"assume-unchanged", assumed},
		{"skip-worktree", skipped},
	}
	// Restore index hints as part of successful staging only.
	defer func() {
		if err != nil || (len(assumed) == 0 && len(skipped) == 0) {
			return
		}
		ctx := s.ctx
		remaining, e := g.Checked(ctx, append([]string{"ls-files", "-z", "--"}, paths...)...)
		if e != nil {
			err = e
			return
		}
		present := map[string]bool{}
		for _, n := range bytes.Split(remaining.Stdout, []byte{0}) {
			present[string(n)] = true
		}
		for _, hint := range hints {
			selected := []string{}
			for _, n := range hint.paths {
				if present[n] {
					selected = append(selected, n)
				}
			}
			if len(selected) > 0 {
				if _, e = g.Checked(ctx, append([]string{"update-index", "--" + hint.flag, "--"}, selected...)...); e != nil {
					err = e
					return
				}
			}
		}
	}()
	for _, hint := range hints {
		if len(hint.paths) > 0 {
			if _, err = g.Checked(s.ctx, append([]string{"update-index", "--no-" + hint.flag, "--"}, hint.paths...)...); err != nil {
				return err
			}
		}
	}
	if _, err = g.Checked(s.ctx, append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return err
	}
	return s.verifyStagedProposal(paths, files, records)
}

func (s *session) verifyStagedProposal(paths []string, files []fileEvidence, records map[string]map[string]any) error {
	g := s.engine.Git
	entries, e := g.Checked(s.ctx, append([]string{"ls-files", "--stage", "-z", "--"}, paths...)...)
	if e != nil {
		return e
	}
	indexed := map[string]git.Stage{}
	for entry, err := range git.IndexEntries(entries.Stdout) {
		if err != nil {
			return err
		}
		if entry.Number != 0 {
			return stopped("Approved resolution still has unmerged index entries")
		}
		indexed[entry.Path] = entry.Stage
	}
	for _, f := range files {
		entry, exists := indexed[f.Path]
		if f.Fingerprint == nil {
			if exists {
				return stopped("Approved deletion was not staged")
			}
			continue
		}
		oid, e := g.Text(s.ctx, "hash-object", "--path="+f.Path, "--", f.Path)
		if e != nil {
			return e
		}
		if !exists || entry.OID != oid {
			return stopped("Approved content was not staged")
		}
		mode := "100644"
		if f.Fingerprint.Mode&0100 != 0 {
			mode = "100755"
		}
		if entry.Mode != mode {
			return stopped("Approved executable mode was not staged; inspect core.fileMode and resolve manually")
		}
	}
	if e = s.checkFiles(files); e != nil {
		return e
	}
	for path, record := range records {
		record["index_entry"] = nil
		if fields, ok := indexed[path]; ok {
			record["index_entry"] = fields
		}
		record["index_verified"] = true
	}
	return nil
}
