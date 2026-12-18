// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"github.com/nico97118/git-ez-go/internal/conflictstate"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

// admittedStop owns the Git invariants shared by both approval policies.
type admittedStop struct {
	session  *session
	stopID   string
	round    int
	stages   git.Conflicts
	baseline map[string]*git.Fingerprint
	stop     resolver.Stop
	records  map[string]*journal.Conflict
	branch   string
	identity *position
	index    []byte
	control  conflictstate.Control
	tracked  *conflictstate.Tracked
}

func (r *admittedStop) verifyMetadata() error {
	if err := r.control.Verify(); err != nil {
		return err
	}
	if r.tracked != nil {
		return r.tracked.VerifyGitlinks(r.session.ctx)
	}
	return nil
}

func (r *admittedStop) verify() error {
	if err := r.session.guard(r.stop.HeadOID, r.branch, r.index, r.identity); err != nil {
		return err
	}
	return r.verifyMetadata()
}

func (r *admittedStop) applyApproved(a *proposalAttempt, files []fileEvidence) error {
	s := r.session
	if err := r.verify(); err != nil {
		return err
	}
	if err := a.VerifyDecision(a.capture.hashes["decision.json"].Hash); err != nil {
		return err
	}
	if err := verifyReviewEvidence(a.Artifacts, a.capture.hashes); err != nil {
		return err
	}
	if err := s.selectedConflicts(r.stop, files, r.records, a.Review); err != nil {
		return err
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	a.Application = "staging_failed"
	if err := r.stageAndVerify(paths, files); err != nil {
		return failure.Wrap(failure.Execution, err.Error()+". Inspect the index before continuing", err)
	}
	return s.markApplied(a, paths, r.records)
}

func (r *admittedStop) stageAndVerify(paths []string, files []fileEvidence) error {
	s := r.session
	if err := s.checkFiles(files); err != nil {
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
	for _, hint := range hints {
		if len(hint.paths) > 0 {
			if _, err := g.Checked(s.ctx, append([]string{"update-index", "--no-" + hint.flag, "--"}, hint.paths...)...); err != nil {
				return err
			}
		}
	}
	if _, err := g.Checked(s.ctx, append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return err
	}
	expected, err := r.expectedIndex(files)
	if err != nil {
		return err
	}
	if err := s.checkFiles(files); err != nil {
		return err
	}
	staged, err := g.Checked(s.ctx, "ls-files", "--stage", "-z")
	if err != nil {
		return err
	}
	if err = verifyStagedIndex(staged.Stdout, expected); err != nil {
		return err
	}

	// Only restore hints after successful verification, skipping deletions.
	for _, hint := range hints {
		selected := []string{}
		for _, n := range hint.paths {
			if _, present := expected[n]; present {
				selected = append(selected, n)
			}
		}
		if len(selected) > 0 {
			if _, e = g.Checked(s.ctx, append([]string{"update-index", "--" + hint.flag, "--"}, selected...)...); e != nil {
				return e
			}
		}
	}
	if err = s.guard(r.stop.HeadOID, r.branch, staged.Stdout, r.identity); err != nil {
		return err
	}
	if err = r.verifyMetadata(); err != nil {
		return err
	}
	for path, record := range r.records {
		record.IndexEntry = &journal.ObservedEntry{Stage: expected[path]}
		record.IndexVerified = true
	}
	return nil
}

func (r *admittedStop) expectedIndex(files []fileEvidence) (map[string]git.Stage, error) {
	s := r.session
	// Overlay the approved changes on the admitted index. hash-object can run
	// clean filters, so read the actual index only after the last hash.
	expected := make(map[string]git.Stage)
	for entry, err := range git.IndexEntries(r.index) {
		if err != nil {
			return nil, err
		}
		if entry.Number == 0 {
			expected[entry.Path] = entry.Stage
		}
	}
	for _, f := range files {
		if f.Fingerprint == nil {
			delete(expected, f.Path)
			continue
		}
		oid, err := s.engine.Git.Text(s.ctx, "hash-object", "--path="+f.Path, "--", f.Path)
		if err != nil {
			return nil, err
		}
		mode := "100644"
		if f.Fingerprint.Mode&0100 != 0 {
			mode = "100755"
		}
		expected[f.Path] = git.Stage{Mode: mode, OID: oid}
	}
	return expected, nil
}

func verifyStagedIndex(staged []byte, expected map[string]git.Stage) error {
	count := 0
	for entry, err := range git.IndexEntries(staged) {
		if err != nil {
			return err
		}
		if entry.Number != 0 {
			return stopped("Approved resolution still has unmerged index entries")
		}
		want, ok := expected[entry.Path]
		if !ok || entry.OID != want.OID {
			return stopped("Staged content differs from the approved index")
		}
		if entry.Mode != want.Mode {
			return stopped("Approved executable mode was not staged; inspect core.fileMode and resolve manually")
		}
		count++
	}
	if count != len(expected) {
		return stopped("Missing entries in the staged index")
	}
	return nil
}
