// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"bytes"
	"context"
	"errors"
	"strings"
)

func (s *session) stageProposal(paths []string, files []fileEvidence) (err error) {
	if err = s.checkFiles(files); err != nil {
		return err
	}
	g := s.engine.Git
	tags, e := g.Checked(s.ctx, append([]string{"ls-files", "-v", "-z", "--"}, paths...)...)
	if e != nil {
		return e
	}
	assumed, skipped := []string{}, []string{}
	for _, entry := range bytes.Split(tags.Stdout, []byte{0}) {
		if len(entry) < 3 {
			continue
		}
		tag := entry[0]
		name := string(entry[2:])
		if tag >= 'a' && tag <= 'z' {
			assumed = append(assumed, name)
		}
		if tag == 's' || tag == 'S' {
			skipped = append(skipped, name)
		}
	}
	hints := []struct {
		flag  string
		paths []string
	}{
		{"assume-unchanged", assumed},
		{"skip-worktree", skipped},
	}
	defer func() {
		if cleanupUncertain(err) || (len(assumed) == 0 && len(skipped) == 0) {
			return
		}
		ctx := context.WithoutCancel(s.ctx)
		remaining, e := g.Checked(ctx, append([]string{"ls-files", "-z", "--"}, paths...)...)
		if e != nil {
			err = errors.Join(err, e)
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
				_, e = g.Checked(ctx, append([]string{"update-index", "--" + hint.flag, "--"}, selected...)...)
				err = errors.Join(err, e)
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
	return s.verifyStagedProposal(paths, files)
}

func (s *session) verifyStagedProposal(paths []string, files []fileEvidence) error {
	g := s.engine.Git
	entries, e := g.Checked(s.ctx, append([]string{"ls-files", "--stage", "-z", "--"}, paths...)...)
	if e != nil {
		return e
	}
	indexed := map[string][]string{}
	for _, entry := range bytes.Split(entries.Stdout, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		header, name, ok := bytes.Cut(entry, []byte{'\t'})
		fields := strings.Fields(string(header))
		if !ok || len(fields) != 3 || fields[2] != "0" {
			return stopped("Approved resolution still has unmerged index entries")
		}
		indexed[string(name)] = fields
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
		if !exists || entry[1] != oid {
			return stopped("Approved content was not staged")
		}
		mode := "100644"
		if f.Fingerprint.Mode&0100 != 0 {
			mode = "100755"
		}
		if entry[0] != mode {
			return stopped("Approved executable mode was not staged; inspect core.fileMode and resolve manually")
		}
	}
	return s.checkFiles(files)
}
