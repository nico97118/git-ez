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

func (s *session) patchJournal() *journal.Journal {
	if s.patches != nil {
		return s.patches
	}
	return s.journal
}

func (s *session) patchName(name string) string {
	if s.patches != nil {
		return "conflicts/" + name
	}
	return name
}

func (s *session) writeConflict(record map[string]any, kind, content string) error {
	name := fmt.Sprintf("conflict-%04d.diff", record["number"])
	j := s.patchJournal()
	filtered := j.Redact([]byte(content))
	if err := j.Write(name, []byte(content)); err != nil {
		return err
	}
	record["evidence"] = map[string]any{"file": s.patchName(name), "kind": kind, "bytes": len(filtered), "redacted": string(filtered) != content, "sha256": fmt.Sprintf("%x", sha256.Sum256(filtered))}
	return s.verifyConflict(record)
}

func (s *session) verifyConflict(record map[string]any) error {
	m := record["evidence"].(map[string]any)
	raw, err := s.patchJournal().Window(strings.TrimPrefix(m["file"].(string), "conflicts/"), 0, int64(m["bytes"].(int))+1)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != m["sha256"] {
		return failure.New(failure.Audit, "Conflict evidence changed")
	}
	return nil
}

func (s *session) initialConflict(record map[string]any, c resolver.Conflict, stages map[int]git.Stage) error {
	record["stages"] = stages
	record["marker_size"] = c.MarkerSize
	record["worktree_present"] = c.Marked != nil
	if c.Marked != nil {
		record["initial_sha256"] = fmt.Sprintf("%x", sha256.Sum256(s.journal.Redact([]byte(*c.Marked))))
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

func (s *session) selectedConflicts(stop resolver.Stop, files []fileEvidence, records map[string]map[string]any, review map[string]any) error {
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
			if err = s.patchJournal().Write(fmt.Sprintf("selected-%04d.diff", record["number"]), []byte(patch)); err != nil {
				return err
			}
			record["selected_diff"] = s.patchName(fmt.Sprintf("selected-%04d.diff", record["number"]))
			record["selected_sha256"] = fmt.Sprintf("%x", sha256.Sum256(s.journal.Redact([]byte(patch))))
		}
		record["review_id"] = review["id"]
	}
	return s.journal.Save()
}

// A rebase may advance through multiple commits. Only claim the transition
// that the engine observed; the final tip is not necessarily its resolution.
func (s *session) noteAdvancement() {
	for _, item := range s.journal.View["conflicts"].([]any) {
		c := item.(map[string]any)
		if c["application"] != "staged" || c["integration"] != nil {
			continue
		}
		switch s.request.Operation {
		case "resolve", "stash-pop":
			c["integration"] = "not_applicable"
		case "rebase":
			c["integration"] = "advanced"
		}
	}
}

func (s *session) noteCommit() {
	if !s.result.Integrated || s.result.ResultOID == "" || s.request.Operation == "rebase" {
		return
	}
	for _, item := range s.journal.View["conflicts"].([]any) {
		c := item.(map[string]any)
		if c["application"] != "staged" || c["integration"] != nil {
			continue
		}
		c["integration"] = "integrated"
		c["integrated_at"] = time.Now().UTC()
		c["commit_oid"] = s.result.ResultOID
		c["comparison"] = "unknown"
		if err := s.compareEntry(c); err != nil {
			c["integration_diagnostic"] = "Could not capture the complete index-to-commit comparison"
			if s.engine.Err != nil {
				fmt.Fprintln(s.engine.Err, "git-ez: warning:", c["integration_diagnostic"])
			}
		}
	}
}

func (s *session) compareEntry(c map[string]any) error {
	r, err := s.engine.Git.Checked(s.ctx, "ls-tree", "-z", s.result.ResultOID, "--", c["path"].(string))
	if err != nil {
		return err
	}
	var committed git.Stage
	if len(r.Stdout) > 0 {
		header, name, ok := bytes.Cut(r.Stdout, []byte{'\t'})
		fields := strings.Fields(string(header))
		if !ok || len(fields) != 3 || fields[1] != "blob" || string(name) != c["path"].(string)+"\x00" {
			return stopped("Unexpected tree entry")
		}
		committed = git.Stage{Mode: fields[0], OID: fields[2]}
		c["integrated_entry"] = committed
	} else {
		c["integrated_entry"] = nil
	}
	staged, _ := c["index_entry"].(git.Stage)
	if staged == committed {
		c["comparison"] = "same"
		return nil
	}
	c["comparison"] = "different"
	if staged.OID == committed.OID {
		return nil
	}
	var parts [2]*string
	for i, stage := range []git.Stage{staged, committed} {
		if stage.OID == "" {
			continue
		}
		raw, err := s.engine.Git.Blob(s.ctx, stage, 10_000_000)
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
	name := fmt.Sprintf("integration-%04d.diff", c["number"])
	if err = s.patchJournal().Write(name, []byte(delta)); err != nil {
		return err
	}
	c["integration_diff"] = s.patchName(name)
	return nil
}
