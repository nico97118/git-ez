// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"errors"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

// A proposalAttempt owns one child journal. Interactive revisions close the
// handle between attempts but defer compaction until the conflict stop ends.
type proposalAttempt struct {
	*journal.Review
	capture proposalCapture
}

func (s *session) newAttempt(stop resolver.Stop, stopID string, round int) (*proposalAttempt, error) {
	ids := make([]string, 0, len(stop.Conflicts))
	for _, c := range stop.Conflicts {
		ids = append(ids, c.ID)
	}
	review, err := s.logs.BeginReview(stopID, round, stop.HeadOID, ids)
	if err != nil {
		return nil, err
	}
	return &proposalAttempt{Review: review}, nil
}

func (s *session) propose(a *proposalAttempt, stop resolver.Stop, revision int) (resolver.Decision, error) {
	stop.Retain = s.retainEvidence(a.StopID, a.Round, 0, a.Review)
	s.result.ResolverCalls++
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		m.Summary.Resolution.Attempts++
		if revision == 1 {
			m.Summary.Resolution.InitialAttempts++
		}
	}
	return s.resolveAttempt(stop, revision)
}

// Preserve the primary error even if capturing or publishing the failure fails.
func (s *session) finishAttempt(a *proposalAttempt, stages git.Conflicts, baseline map[string]*git.Fingerprint, err *error) {
	if *err == nil || a.Staged() {
		return
	}
	status := journal.RunStatus(*err)
	if s.ctx.Err() != nil {
		status = "interrupted"
	}
	if !cleanupUncertain(*err) {
		if captureErr := s.captureFailedAttempt(&a.capture, a.Artifacts, stages, baseline); captureErr != nil {
			a.CaptureError = "Failed proposal capture unavailable"
			*err = errors.Join(*err, captureErr)
		}
	}
	a.Failed(status, string(s.journal.Redact([]byte((*err).Error()))))
	*err = errors.Join(*err, s.journal.Save())
}

func (s *session) markApplied(a *proposalAttempt, paths []string, records map[string]*journal.Conflict) error {
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		m.Summary.Resolution.AcceptedProposals++
	}
	a.Applied(paths, records)
	return s.journal.Save()
}

func (s *session) retainEvidence(stopID string, round, analysis int, review *journal.Review) func(resolver.Evidence) error {
	return func(ev resolver.Evidence) error {
		s.result.TokensInput += ev.InputTokens
		s.result.TokensOutput += ev.OutputTokens
		return s.logs.RetainSession(stopID, round, analysis, review, ev)
	}
}
