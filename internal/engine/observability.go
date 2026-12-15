// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

func (s *session) finishOutcome(result *Result, err error) error {
	code := 0
	if result.NativeStatus != nil {
		code = *result.NativeStatus
	}
	q := s.request
	code = failure.ExecutionExitCode(q.Operation, q.Continue, q.Interactive, code, err)
	result.Status = journal.RunStatus(err)
	return s.journal.FinishOutcome(journal.ExecutionFrom(s.ctx), result.Integrated, code, err)
}

func (s *session) observeConflictSet(files int) {
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		m.Summary.Conflicts.Encountered++
		m.Summary.Conflicts.Files += files
		m.Summary.Conflicts.Unresolved++
	}
}

func (s *session) confirmResolution() {
	s.noteAdvancement()
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		m.Summary.Conflicts.ResolvedByLLM++
		m.Summary.Conflicts.Unresolved--
	}
}

// Decision validation is distinct from configured executable checks and from
// Genkit's own tool-schema validation.
func (s *session) validateDecision(d resolver.Decision) error {
	err := d.Validate()
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		m.Summary.DecisionValidation.Executions++
		if err == nil {
			m.Summary.DecisionValidation.Passed++
		} else {
			m.Summary.DecisionValidation.Failed++
			m.Summary.Resolution.InvalidProposals++
		}
	}
	return journal.Attribute(err, "resolution", "invalid_decision", "resolution")
}
