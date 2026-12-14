// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"context"
	"errors"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

func (s *session) finalizeSummary(result Result, err error) {
	m := journal.ExecutionFrom(s.ctx)
	if m == nil {
		return
	}
	code := failure.ExitCode(err)
	if err == nil && result.NativeStatus != nil {
		code = *result.NativeStatus
	}
	if errors.Is(err, context.Canceled) && s.request.Operation != "resolve" && !s.request.Continue && !s.request.Interactive {
		code = 1
	}
	s.journal.View["execution_summary"] = m.Finalize(s.journal.View["id"].(string), result.Integrated, code, err)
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
