// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"regexp"
	"strings"

	"github.com/nico97118/git-ez-go/internal/conflictstate"
	"github.com/nico97118/git-ez-go/internal/journal"
)

var stashSelector = regexp.MustCompile(`^stash@\{[0-9]+\}$`)

func (s *session) popStash() (Result, error) {
	q := &s.request
	if q.Target == "" {
		q.Target = "stash@{0}"
	}
	if !stashSelector.MatchString(q.Target) {
		return s.result, bad("Stash pop requires a selector of the form stash@{N}")
	}
	g := s.engine.Git
	oid, err := g.CommitOID(s.ctx, "refs/"+q.Target)
	if err != nil {
		return s.result, err
	}
	s.target.OID = oid
	if err := s.startJournal(); err != nil {
		return s.result, err
	}
	return s.runJournaled(func() error {
		branch, err := s.admit(true)
		if err != nil {
			return err
		}
		if branch != s.branch {
			return stopped("Current branch changed before stash pop")
		}
		if err := s.guardStashHead(); err != nil {
			return err
		}
		untracked, before, err := s.stashUntrackedPaths()
		if err != nil {
			return err
		}
		if err := s.verifyStashEntry(); err != nil {
			return err
		}
		r, err := g.RunWithEditors(s.ctx, nil, "", "", s.engine.Out, s.engine.Err, "stash", "pop", "--", "refs/"+q.Target)
		if err != nil {
			return err
		}
		index, err := g.ReadIndex(s.ctx)
		if err != nil {
			return err
		}
		if r.ExitCode != 0 && (r.ExitCode != 1 || len(index.Conflicts) == 0) {
			return journal.Attribute(stopped("Native Git stash pop failed: "+strings.TrimSpace(strings.ToValidUTF8(string(r.Stderr), "�"))), "git", "command_failed", "integration")
		}
		if err := s.guardStashHead(); err != nil {
			return err
		}
		if r.ExitCode == 0 {
			if len(index.Conflicts) != 0 {
				return stopped("Git stash pop left unmerged entries")
			}
			return s.completed()
		}

		if len(untracked) != 0 {
			after, err := s.untrackedPaths()
			if err != nil {
				return err
			}
			for _, path := range untracked {
				if before[path] || !after[path] {
					return journal.Attribute(stopped("Native Git did not restore all untracked files from the stash; inspect Git output and the retained entry"), "git", "command_failed", "integration")
				}
			}
		}

		// Native pop keeps the stash on a conflict. Reuse the standalone
		// resolution guard because Git has no stash continuation marker.
		control, err := conflictstate.CaptureControl(s.ctx, g)
		if err != nil {
			return err
		}
		s.manual = &manualStop{head: s.before, symbolic: "refs/heads/" + s.branch, control: control}
		s.observeConflictSet(len(index.Conflicts))
		if err := s.resolve(index); err != nil {
			return err
		}
		if err := s.verifyNoConflicts(); err != nil {
			return err
		}
		s.confirmResolution()
		return nil
	})
}

func (s *session) guardStashHead() error {
	g := s.engine.Git
	ref, err := s.text("symbolic-ref", "HEAD")
	if err != nil {
		return err
	}
	head, err := g.CommitOID(s.ctx, "HEAD")
	if err != nil {
		return err
	}
	active, err := g.Active(s.ctx)
	if err != nil {
		return err
	}
	if active || head != s.before || ref != "refs/heads/"+s.branch {
		return stopped("Git operation or branch changed during stash pop")
	}
	return nil
}

func (s *session) verifyStashEntry() error {
	oid, err := s.engine.Git.CommitOID(s.ctx, "refs/"+s.request.Target)
	if err != nil || oid != s.target.OID {
		return stopped("Selected stash entry changed during stash pop")
	}
	return nil
}

// Older Git can return the same exit status for a text conflict alone and for
// a conflict combined with a failed restore of untracked files.
func (s *session) stashUntrackedPaths() ([]string, map[string]bool, error) {
	g := s.engine.Git
	parents, err := s.text("rev-list", "--parents", "-n", "1", s.target.OID)
	if err != nil || len(strings.Fields(parents)) < 4 {
		return nil, nil, err
	}
	tree, err := g.Checked(s.ctx, "ls-tree", "-r", "-z", "--name-only", s.target.OID+"^3")
	if err != nil || len(tree.Stdout) == 0 {
		return nil, nil, err
	}
	paths := strings.Split(strings.TrimSuffix(string(tree.Stdout), "\x00"), "\x00")
	before, err := s.untrackedPaths()
	return paths, before, err
}

func (s *session) untrackedPaths() (map[string]bool, error) {
	result, err := s.engine.Git.Checked(s.ctx, "ls-files", "--others", "-z")
	if err != nil {
		return nil, err
	}
	paths := make(map[string]bool)
	for path := range strings.SplitSeq(string(result.Stdout), "\x00") {
		if path != "" {
			paths[path] = true
		}
	}
	return paths, nil
}
