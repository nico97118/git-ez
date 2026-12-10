// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"io"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

type arbitrationStop struct {
	request resolver.ArbitrationRequest
}

func (e *arbitrationStop) Error() string { return "Human arbitration required" }

func (s *session) describeArbitration(err error) {
	var stop *arbitrationStop
	if !errors.As(err, &stop) {
		return
	}
	report := s.engine.Report
	report.DiagnosticStyle(termstyle.Warning, "%s", stop)
	report.Diagnostic("  Ours: %s", stop.request.OursIntent)
	report.Diagnostic("  Theirs: %s", stop.request.TheirsIntent)
	report.Diagnostic("  Dilemma: %s", stop.request.Reason)
	report.Diagnostic("  Decision required: %s", stop.request.Question)
	for _, option := range stop.request.Options {
		report.Diagnostic("  %s: %s", option.Label, option.Consequence)
	}
	report.Diagnostic("Inspect the current working tree and index with git status.")
}

func (s *session) recordArbitration(stopID, origin string, round, attempt int, request resolver.ArbitrationRequest, disposition string, response resolver.ArbitrationResponse) {
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		if m.Summary.Resolution.ArbitrationRequests == nil {
			m.Summary.Resolution.ArbitrationRequests = make(map[string]int)
		}
		m.Summary.Resolution.ArbitrationRequests[string(request.Kind)]++
	}
	record := map[string]any{
		"id": journal.ID(), "stop_id": stopID, "round": round, "origin": origin,
		"attempt": attempt, "request": request, "disposition": disposition,
	}
	if response.Instruction != "" {
		record["response"] = response
	}
	s.journal.View["arbitrations"] = appendRecord(s.journal.View["arbitrations"], record)
}

func (s *session) interactiveArbitration(ctx context.Context, stopID, origin string, round, attempt int, request resolver.ArbitrationRequest, verify func() error) (response resolver.ArbitrationResponse, err error) {
	if err = request.Validate(); err != nil {
		return response, failure.Wrap(failure.ArbitrationProtocol, "Invalid human arbitration request", err)
	}
	disposition := "failed"
	defer func() {
		s.recordArbitration(stopID, origin, round, attempt, request, disposition, response)
		if saveErr := s.journal.Save(); saveErr != nil {
			err = errors.Join(err, saveErr)
		}
		if err != nil {
			err = failure.Wrap(failure.ArbitrationProtocol, err.Error(), err)
		}
	}()
	if err = verify(); err != nil {
		return response, err
	}
	before, err := s.baseline()
	if err != nil {
		return response, err
	}
	out := s.engine.Err
	if out == nil {
		out = io.Discard
	}
	display := func(value string) string { return review.SafeText(string(s.journal.Redact([]byte(value)))) }
	s.engine.Report.Stop()
	answer, err := review.PromptArbitration(ctx, s.reviewInput, out, request, display)
	if ctx.Err() != nil {
		disposition = "abandoned"
		return response, ctx.Err()
	}
	if errors.Is(err, io.EOF) || (err == nil && answer.Instruction == "") {
		disposition = "abandoned"
		return response, journal.Attribute(stopped("Assistance stopped during arbitration"), "interruption", "arbitration_abandoned", origin)
	}
	if err != nil {
		return response, failure.Wrap(failure.Execution, "Cannot read arbitration input", err)
	}
	if err = verify(); err != nil {
		return response, err
	}
	after, err := s.baseline()
	if err != nil {
		return response, err
	}
	if !baselineEqual(before, after) {
		return response, stopped("Worktree changed during arbitration; assistance stopped")
	}
	answer.Instruction = string(s.journal.Redact([]byte(answer.Instruction)))
	disposition = "answered"
	return answer, nil
}
