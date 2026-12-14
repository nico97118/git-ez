// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

// Only in-memory capture metadata can authorize removal. Never interpret a
// filename from a journal on disk as a cleanup instruction.
type proposalCapture struct {
	files  []map[string]any
	hashes map[string]reviewDigest
}

// Called once per attempt, after the last review/verification and before
// closing its rooted journal. Compaction must never change the Git outcome.
func (s *session) compactProposal(j *journal.Journal, stop resolver.Stop, records map[string]map[string]any, review map[string]any, capture proposalCapture, outcome error) {
	if len(capture.files) == 0 || cleanupUncertain(outcome) || s.ctx.Err() != nil || review["application"] == "staging_failed" || review["capture_error"] != nil {
		return
	}
	if outcome != nil && review["application"] == "staged" {
		return
	}
	if verifyReviewEvidence(j, capture.hashes) != nil {
		return
	}
	initial := map[string]*string{}
	for _, c := range stop.Conflicts {
		initial[c.Path] = c.Marked
	}
	for i, f := range capture.files {
		if f["capture_error"] != nil || f["truncated"] == true || f["redacted"] == true {
			return
		}
		path := f["path"].(string)
		before, conflict := initial[path]
		if conflict && review["application"] == "staged" {
			r := records[path]
			if r["review_id"] != review["id"] || r["index_verified"] != true || s.verifyConflict(r) != nil {
				return
			}
			ev := r["evidence"].(map[string]any)
			name, digest := ev["file"], ev["sha256"]
			if ev["kind"] != "resolution" {
				selected, ok := r["selected_diff"].(string)
				if !ok {
					return
				}
				hash, _, err := s.patchJournal().Digest(strings.TrimPrefix(selected, "conflicts/"))
				if err != nil || fmt.Sprintf("%x", hash) != r["selected_sha256"] {
					return
				}
				name, digest = selected, r["selected_sha256"]
			}
			f["patch"] = map[string]any{"scope": "run", "file": name, "sha256": digest, "base": "conflict"}
			delete(f, "artifact")
			continue
		}
		base := "conflict"
		if !conflict {
			var err error
			before, err = s.supportingBase(stop.HeadOID, path)
			if err != nil {
				return
			}
			base = "head"
		}
		var after *string
		if f["state"] == "file" {
			name := f["artifact"].(string)
			digest := capture.hashes[name]
			raw, err := j.Window(name, 0, digest.Bytes+1)
			if err != nil || sha256.Sum256(raw) != digest.Hash || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
				return
			}
			value := string(raw)
			after = &value
		}
		patch, err := s.evidenceDiff(before, after)
		if err != nil {
			return
		}
		name := fmt.Sprintf("resolution-%04d.diff", i+1)
		if err = j.Write(name, []byte(patch)); err != nil {
			return
		}
		hash, _, err := j.Digest(name)
		if err != nil || hash != sha256.Sum256([]byte(patch)) {
			return
		}
		f["patch"] = map[string]any{"scope": "proposal", "file": name, "sha256": fmt.Sprintf("%x", hash), "base": base}
		delete(f, "artifact")
	}
	// Atomic manifest replacement is the commit point. An interruption before
	// this leaves the full capture readable; afterwards only surplus files remain.
	if verifyReviewEvidence(j, capture.hashes) != nil || j.JSON("files.json", capture.files) != nil {
		return
	}
	for name, digest := range capture.hashes {
		if name == "worktree.diff" || strings.HasPrefix(name, "file-") {
			if err := j.DiscardEvidence(name, digest.Hash); err != nil && s.engine.Err != nil {
				fmt.Fprintln(s.engine.Err, "git-ez: warning: incomplete proposal cleanup")
			}
		}
	}
}

// Use the pinned stop tree, even when review has already restored the worktree.
func (s *session) supportingBase(head, path string) (*string, error) {
	g := s.engine.Git
	r, err := g.Checked(s.ctx, "ls-tree", "-z", head, "--", path)
	if err != nil || len(r.Stdout) == 0 {
		return nil, err
	}
	header, name, ok := bytes.Cut(r.Stdout, []byte{'\t'})
	fields := strings.Fields(string(header))
	if !ok || len(fields) != 3 || fields[1] != "blob" || string(name) != path+"\x00" {
		return nil, stopped("Unexpected supporting tree entry")
	}
	raw, err := g.Blob(s.ctx, git.Stage{Mode: fields[0], OID: fields[2]}, int64(s.engine.Config.MaxFileBytes))
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return nil, stopped("Non-text supporting entry")
	}
	value := string(raw)
	return &value, nil
}
