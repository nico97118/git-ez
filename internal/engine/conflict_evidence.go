// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/terminal"
)

// Keep whole marker blocks, including common lines that a diff may omit.
// Spans index the original string and only live for the current stop.
func markerBlocks(c resolver.Conflict) []string {
	if c.Marked == nil || c.MarkerSize <= 0 {
		return nil
	}
	start, end := strings.Repeat("<", c.MarkerSize), strings.Repeat(">", c.MarkerSize)
	var blocks []string
	offset, begin := 0, -1
	for line := range strings.SplitAfterSeq(*c.Marked, "\n") {
		if begin < 0 && strings.HasPrefix(line, start) {
			begin = offset
		}
		offset += len(line)
		if begin >= 0 && strings.HasPrefix(line, end) {
			blocks = append(blocks, (*c.Marked)[begin:offset])
			begin = -1
		}
	}
	if begin >= 0 {
		blocks = append(blocks, (*c.Marked)[begin:])
	}
	return blocks
}

// Only compare admitted bytes. No checkout, external diff driver or repository
// attributes should be involved in reconstructing the observed conflict.
func (s *session) evidenceDiff(before, after *string) (string, error) {
	dir, err := os.MkdirTemp("", "git-ez-diff-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	names := []string{"before", "after"}
	for i, p := range []*string{before, after} {
		if p == nil {
			names[i] = "/dev/null"
			continue
		}
		if err = os.WriteFile(filepath.Join(dir, names[i]), []byte(*p), 0600); err != nil {
			return "", err
		}
	}
	if before == nil && after == nil {
		return "", nil
	}
	g := s.engine.Git
	g.Dir = dir
	result, err := g.Run(s.ctx, "diff", "--no-index", "--text", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "-U3", "--", names[0], names[1])
	if err != nil {
		return "", err
	}
	if result.ExitCode > 1 || result.ExitCode < 0 {
		return "", stopped("Cannot compare conflict evidence")
	}
	return string(result.Stdout), nil
}

func (s *session) writeConflict(record *journal.Conflict, kind, content string) error {
	name := fmt.Sprintf("conflict-%04d.diff", record.Number)
	j := s.patches
	filtered := j.Redact([]byte(content))
	if err := j.Write(name, []byte(content)); err != nil {
		return err
	}
	record.Evidence = journal.Patch{File: "conflicts/" + name, Kind: kind, Bytes: len(filtered), Redacted: string(filtered) != content, SHA256: fmt.Sprintf("%x", sha256.Sum256(filtered))}
	return s.verifyConflict(record)
}

func (s *session) verifyConflict(record *journal.Conflict) error {
	m := record.Evidence
	raw, err := s.patches.Window(strings.TrimPrefix(m.File, "conflicts/"), 0, int64(m.Bytes)+1)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != m.SHA256 {
		return failure.New(failure.Audit, "Conflict evidence changed")
	}
	return nil
}

func (s *session) initialConflict(record *journal.Conflict, c resolver.Conflict, stages map[int]git.Stage) error {
	record.Stages = stages
	record.MarkerSize = c.MarkerSize
	record.WorktreePresent = c.Marked != nil
	if c.Marked != nil {
		record.InitialSHA256 = fmt.Sprintf("%x", sha256.Sum256(s.journal.Redact([]byte(*c.Marked))))
	}
	blocks := markerBlocks(c)
	if len(blocks) > 0 {
		return s.writeConflict(record, "markers", strings.Join(blocks, "\n"))
	}
	delta, err := s.evidenceDiff(c.Ours, c.Theirs)
	if err != nil {
		return err
	}
	return s.writeConflict(record, "stages", delta)
}

// Only replace the initial excerpt if the selected patch still accounts for
// each line of every block, including repeated markers and context lines.
func coversBlocks(delta string, blocks []string) bool {
	var old bytes.Buffer
	hunk := false
	for line := range strings.SplitAfterSeq(delta, "\n") {
		if strings.HasPrefix(line, "@@ ") {
			hunk = true
			old.WriteByte(0)
			continue
		}
		if hunk && (strings.HasPrefix(line, "-") || strings.HasPrefix(line, " ")) {
			old.WriteString(line[1:])
		}
	}
	remaining := old.String()
	for _, block := range blocks {
		_, tail, ok := strings.Cut(remaining, block)
		if !ok {
			return false
		}
		remaining = tail
	}
	return len(blocks) > 0
}

func (s *session) selectedConflicts(stop resolver.Stop, files []fileEvidence, records map[string]*journal.Conflict, review *journal.Review) error {
	selected := map[string]*string{}
	for _, f := range files {
		selected[f.Path] = f.Content
	}
	for _, c := range stop.Conflicts {
		record := records[c.Path]
		if err := s.verifyConflict(record); err != nil {
			return err
		}
		after, ok := selected[c.Path]
		if !ok {
			return stopped("Missing proposed conflict path")
		}
		patch, err := s.evidenceDiff(c.Marked, after)
		if err != nil {
			return err
		}
		if coversBlocks(patch, markerBlocks(c)) {
			if err = s.writeConflict(record, "resolution", patch); err != nil {
				return err
			}
		} else {
			// Markerless and partially resolved paths need both comparisons.
			if err = s.patches.Write(fmt.Sprintf("selected-%04d.diff", record.Number), []byte(patch)); err != nil {
				return err
			}
			record.SelectedDiff = fmt.Sprintf("conflicts/selected-%04d.diff", record.Number)
			record.SelectedSHA256 = fmt.Sprintf("%x", sha256.Sum256(s.journal.Redact([]byte(patch))))
		}
		record.ReviewID = review.ID
	}
	return s.journal.Save()
}

// A rebase may advance through multiple commits. Only claim the transition
// that the engine observed; the final tip is not necessarily its resolution.
func (s *session) noteAdvancement() {
	for c := range s.journal.Conflicts() {
		if c.Application != "staged" || c.Integration != "" {
			continue
		}
		switch s.request.Operation {
		case "resolve", "stash-pop":
			c.Integration = "not_applicable"
		case "rebase":
			c.Integration = "advanced"
		}
	}
}

func (s *session) noteCommit() {
	if !s.result.Integrated || s.result.ResultOID == "" || s.request.Operation == "rebase" {
		return
	}
	for c := range s.journal.Conflicts() {
		if c.Application != "staged" || c.Integration != "" {
			continue
		}
		c.Integration = "integrated"
		c.IntegratedAt = time.Now().UTC()
		c.CommitOID = s.result.ResultOID
		c.Comparison = "unknown"
		if err := s.compareEntry(c); err != nil {
			c.IntegrationDiagnostic = "Could not capture the complete index-to-commit comparison"
			if s.engine.Err != nil {
				terminal.AuditWarning(s.engine.Err, c.IntegrationDiagnostic)
			}
		}
	}
}

func (s *session) compareEntry(c *journal.Conflict) error {
	r, err := s.engine.Git.Checked(s.ctx, "ls-tree", "-z", s.result.ResultOID, "--", c.Path)
	if err != nil {
		return err
	}
	var committed git.Stage
	if len(r.Stdout) > 0 {
		header, name, ok := bytes.Cut(r.Stdout, []byte{'\t'})
		fields := strings.Fields(string(header))
		if !ok || len(fields) != 3 || fields[1] != "blob" || string(name) != c.Path+"\x00" {
			return stopped("Unexpected tree entry")
		}
		committed = git.Stage{Mode: fields[0], OID: fields[2]}
	}
	c.IntegratedEntry = &journal.ObservedEntry{Stage: committed}
	var staged git.Stage
	if c.IndexEntry != nil {
		staged = c.IndexEntry.Stage
	}
	if staged == committed {
		c.Comparison = "same"
		return nil
	}
	c.Comparison = "different"
	if staged.OID == committed.OID {
		return nil
	}
	var parts [2]*string
	for i, stage := range []git.Stage{staged, committed} {
		if stage.OID == "" {
			continue
		}
		raw, err := s.engine.Git.Blob(s.ctx, c.Path, stage, int64(s.engine.Config.MaxFileBytes))
		if err != nil {
			return err
		}
		if !utf8.Valid(raw) || bytes.ContainsRune(raw, 0) {
			return stopped("Non-text tree entry")
		}
		data := string(raw)
		parts[i] = &data
	}
	delta, err := s.evidenceDiff(parts[0], parts[1])
	if err != nil {
		return err
	}
	name := fmt.Sprintf("integration-%04d.diff", c.Number)
	if err = s.patches.Write(name, []byte(delta)); err != nil {
		return err
	}
	c.IntegrationDiff = "conflicts/" + name
	return nil
}
