// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"os"
	"strings"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/conflictstate"
)

type manualStop struct {
	head, symbolic string
	control        conflictstate.Control
}

func (s *session) resolveExisting() (Result, error) {
	g := s.engine.Git
	stages, err := g.Conflicts(s.ctx)
	if err != nil {
		return s.result, err
	}
	if len(stages) == 0 {
		return s.result, bad("No unmerged index entries to resolve")
	}

	control, err := conflictstate.CaptureControl(s.ctx, g)
	if err != nil {
		return s.result, err
	}
	head, err := g.CommitOID(s.ctx, "HEAD")
	if err != nil {
		return s.result, err
	}
	ref, err := g.Run(s.ctx, "symbolic-ref", "-q", "HEAD")
	if err != nil {
		return s.result, err
	}
	s.before = head
	symbolic := strings.TrimSpace(string(ref.Stdout))
	if strings.HasPrefix(symbolic, "refs/heads/") {
		s.branch = strings.TrimPrefix(symbolic, "refs/heads/")
	}
	if symbolic == "" {
		branch, err := s.detachedRebaseBranch()
		if err != nil {
			return s.result, err
		}
		if branch != "" {
			s.branch = branch
			s.before, err = g.BranchOID(s.ctx, branch)
			if err != nil {
				return s.result, err
			}
		}
	}
	s.manual = &manualStop{head: head, symbolic: symbolic, control: control}

	if s.engine.Config.Model == "" {
		s.engine.Config, err = config.Load(s.ctx, g)
		if err != nil {
			return s.result, err
		}
	}
	if err = s.engine.Config.Validate(); err != nil {
		return s.result, err
	}
	if err = s.startJournal(); err != nil {
		return s.result, err
	}
	return s.runJournaled(func() error {
		s.observeConflictSet(len(stages))
		if err := s.resolve(stages, 1); err != nil {
			return err
		}
		if err := s.verifyNoConflicts(); err != nil {
			return err
		}
		s.confirmResolution()
		return nil
	})
}

// A detached rebase can still have an original branch that must stay pinned.
// Other detached stops, including git am, do not have a rebase head-name.
func (s *session) detachedRebaseBranch() (string, error) {
	for _, path := range []string{"rebase-merge/head-name", "rebase-apply/head-name"} {
		value, err := s.metadata(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if branch, ok := strings.CutPrefix(value, "refs/heads/"); ok {
			return branch, nil
		}
	}
	return "", nil
}

func (s *session) guardManualOperation(head, symbolic string) error {
	if head != s.manual.head || symbolic != s.manual.symbolic {
		return stopped("Git HEAD changed since conflict admission")
	}
	if s.branch != "" && symbolic == "" {
		oid, err := s.engine.Git.BranchOID(s.ctx, s.branch)
		if err != nil {
			return err
		}
		if oid != s.before {
			return stopped("Git branch changed during resolution")
		}
	}
	if s.request.Operation == "stash-pop" {
		if err := s.verifyStashEntry(); err != nil {
			return err
		}
	}
	return s.manual.control.Verify()
}
