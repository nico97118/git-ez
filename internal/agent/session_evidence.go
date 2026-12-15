// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

type sessionEvidence struct {
	mu                                  sync.Mutex
	evidence                            *journal.Journal
	events, stdout, stderr, toolResults *journal.AppendLog
	artifacts                           map[string]journal.StreamRange
	eventID, artifactID, bytes          int
	usageInput, usageOutput             int
	fatal                               error
}

func newSessionEvidence(j *journal.Journal) sessionEvidence {
	return sessionEvidence{
		evidence: j, events: j.AppendLog("events.jsonl"),
		stdout: j.AppendLog("stdout"), stderr: j.AppendLog("stderr"),
		toolResults: j.AppendLog("tool-results.jsonl"),
		artifacts:   make(map[string]journal.StreamRange),
	}
}

func (s *sessionEvidence) record(kind string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data := map[string]any{"sequence": s.eventID + 1, "event": kind, "at": time.Now().UTC().Format(time.RFC3339Nano), "data": value}
	if s.evidence == nil {
		b, e := json.Marshal(data)
		if e != nil {
			return e
		}
		s.eventID++
		s.bytes += len(b)
		return nil
	}
	span, e := s.events.JSON(data)
	if e != nil {
		if s.fatal == nil {
			s.fatal = e
		}
		return e
	}
	s.eventID++
	s.bytes += int(span.Length)
	return nil
}
func (s *sessionEvidence) failure() error      { s.mu.Lock(); defer s.mu.Unlock(); return s.fatal }
func (s *sessionEvidence) abort(e error) error { s.mu.Lock(); s.fatal = e; s.mu.Unlock(); return e }
func (s *sessionEvidence) retain(name string, b []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	written, e := s.evidence.RawEvidence(name, b)
	if e != nil {
		s.fatal = e
		return e
	}
	s.bytes += written
	return nil
}

// A failed call can report usage, but only successful input informs recovery.
func (s *session) noteUsage(u *ai.GenerationUsage, success bool) {
	if u == nil {
		return
	}
	s.mu.Lock()
	s.usageInput += u.InputTokens
	s.usageOutput += u.OutputTokens
	s.mu.Unlock()
	s.report.NoteUsage(u.InputTokens, u.OutputTokens)
	if u.InputTokens != 0 || u.OutputTokens != 0 || u.TotalTokens != 0 {
		s.report.Detail("  Reported tokens: input %d, output %d, total %d", u.InputTokens, u.OutputTokens, u.TotalTokens)
	}
	if success {
		if u.InputTokens > 0 {
			s.recovery.lastInput.Store(int64(u.InputTokens))
		}
		s.report.Detail("  Compression trigger: %d input tokens", s.recovery.trigger)
	}
}

// Finalize before closing the session journal, including on early exits.
func (s *session) finalize(ctx context.Context, err error) error {
	if closeErr := errors.Join(s.events.Close(), s.stdout.Close(), s.stderr.Close(), s.toolResults.Close()); closeErr != nil {
		err = errors.Join(err, failure.Wrap(failure.Audit, "Cannot close session audit files", closeErr))
	}
	if s.closeTransport != nil {
		s.closeTransport()
	}
	ev := resolver.Evidence{
		Runtime: "genkit", Directory: s.evidence.Directory, ModelCalls: s.budget.models(), ToolCalls: s.budget.tools,
		InputTokens: s.usageInput, OutputTokens: s.usageOutput, Status: "failed",
	}
	summary := map[string]any{
		"message_refs_version": 1, "runtime": ev.Runtime, "provider": s.config.Provider, "model": s.config.Model,
		"model_calls": ev.ModelCalls, "tool_calls": ev.ToolCalls, "input_tokens": ev.InputTokens, "output_tokens": ev.OutputTokens,
		"events": s.eventID, "artifact_bytes": s.bytes,
	}
	if s.analysisOnly {
		summary["phase"] = "analysis"
	}
	if s.finish != nil {
		summary["decision"] = *s.finish
	}
	if err != nil {
		summary["error_type"] = fmt.Sprintf("%T", err)
		message := err.Error()
		summary["error"] = message[:min(len(message), 2048)]
	}
	switch {
	case err == nil && s.analysisOnly:
		ev.Status, summary["analysis"] = "analyzed", s.analysis
	case err == nil:
		ev.Status = "resolved"
	case ctx.Err() != nil:
		ev.Status = "interrupted"
	case failure.IsKind(err, failure.Arbitration):
		ev.Status = "arbitration_required"
	}
	summary["status"] = ev.Status
	if _, e := s.evidence.JSONEvidence("session.json", summary); e != nil {
		err = errors.Join(err, e)
		ev.Status = "failed"
	}
	if s.stop.Retain != nil {
		if e := s.stop.Retain(ev); e != nil {
			err = errors.Join(err, e)
		}
	}
	if failure.IsKind(s.failure(), failure.Cleanup) {
		err = errors.Join(err, s.failure())
	}
	if err != nil {
		if ctx.Err() != nil {
			err = errors.Join(err, ctx.Err())
		} else if !failure.IsKind(err, failure.Arbitration) && !failure.IsKind(err, failure.ArbitrationProtocol) {
			err = failure.Wrap(failure.Execution, "Agent failed; inspect local resolver evidence", err)
		}
	}
	return err
}
