// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"io"
	"maps"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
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
	s.engine.Report.Arbitration(s.request.Operation, stop, stop.request)
}

func (s *session) recordArbitration(stopID, origin string, round, attempt int, request resolver.ArbitrationRequest, disposition string, response resolver.ArbitrationResponse) {
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		if m.Summary.Resolution.ArbitrationRequests == nil {
			m.Summary.Resolution.ArbitrationRequests = make(map[string]int)
		}
		m.Summary.Resolution.ArbitrationRequests[string(request.Kind)]++
	}
	s.journal.Arbitration(stopID, origin, round, attempt, request, disposition, response)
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
	answer, err := s.interaction.RequestArbitration(ctx, out, request, display)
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
	if !maps.EqualFunc(before, after, git.SameFingerprint) {
		return response, stopped("Worktree changed during arbitration; assistance stopped")
	}
	answer.Instruction = string(s.journal.Redact([]byte(answer.Instruction)))
	disposition = "answered"
	return answer, nil
}
