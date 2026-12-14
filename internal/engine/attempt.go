// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"errors"
	"fmt"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

// A proposalAttempt owns one child journal. Interactive revisions close the
// handle between attempts but defer compaction until the conflict stop ends.
type proposalAttempt struct {
	number  int
	name    string
	journal *journal.Journal
	record  map[string]any
	capture proposalCapture
}

func (s *session) newAttempt(stop resolver.Stop, stopID string, round int) (*proposalAttempt, error) {
	reviews := s.journal.View["reviews"].([]any)
	number := len(reviews) + 1
	name := fmt.Sprintf("proposal-%04d", number)
	child, err := s.journal.Child(name)
	if err != nil {
		return nil, err
	}
	if s.logs != nil {
		s.logs.Track(name)
	}
	ids := make([]string, 0, len(stop.Conflicts))
	for _, c := range stop.Conflicts {
		ids = append(ids, c.ID)
	}
	record := map[string]any{
		"id": journal.ID(), "round": round, "attempt": number, "stop_id": stopID,
		"status": "running", "started_at": time.Now().UTC(), "application": "not_staged",
		"diff_base_oid": stop.HeadOID, "artifacts": name, "conflict_ids": ids,
	}
	s.journal.View["reviews"] = append(reviews, record)
	return &proposalAttempt{number: number, name: name, journal: child, record: record}, nil
}

func (s *session) propose(a *proposalAttempt, stop resolver.Stop, revision int) (resolver.Decision, error) {
	retain := stop.Retain
	stop.Retain = func(ev resolver.Evidence) error {
		if err := retain(ev); err != nil {
			return err
		}
		entry := sessionEvidence(s.journal.View["sessions"].([]any), s.journal.Directory, ev.Directory)
		if entry == nil {
			return stopped("Missing saved session")
		}
		entry["phase"] = "resolution"
		entry["review_id"] = a.record["id"]
		entry["attempt"] = a.number
		entry["stop_id"] = a.record["stop_id"]
		a.record["session"] = entry["artifacts"]
		return s.journal.Save()
	}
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
	if *err == nil || a.record["application"] == "staged" {
		return
	}
	switch {
	case s.ctx.Err() != nil:
		a.record["status"] = "interrupted"
	case failure.IsKind(*err, failure.Arbitration):
		a.record["status"] = "arbitration_required"
	case a.record["status"] != "low_confidence":
		a.record["status"] = "failed"
	}
	if !cleanupUncertain(*err) {
		if captureErr := s.captureFailedAttempt(&a.capture, a.journal, stages, baseline); captureErr != nil {
			a.record["capture_error"] = "Failed proposal capture unavailable"
			*err = errors.Join(*err, captureErr)
		}
	}
	a.record["error"] = string(s.journal.Redact([]byte((*err).Error())))
	*err = errors.Join(*err, s.journal.Save())
}

func (s *session) markApplied(a *proposalAttempt, paths []string, records map[string]map[string]any) error {
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		m.Summary.Resolution.AcceptedProposals++
	}
	a.record["status"] = "applied"
	a.record["staged_at"] = time.Now().UTC()
	a.record["application"] = "staged"
	a.record["paths"] = paths
	for _, item := range records {
		item["status"] = "applied"
		item["application"] = "staged"
	}
	return s.journal.Save()
}
