// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"errors"
	"io"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/terminal"
)

func (s *session) guideResolution(analyzer resolver.Analyzer, stop resolver.Stop, stopID string, round int, position *position, verify func() error, arbitrate func(int, resolver.ArbitrationRequest) error) (_ *resolver.Guidance, err error) {
	out := s.engine.Err
	if out == nil {
		out = io.Discard
	}
	display := func(value string) string { return review.SafeText(string(s.journal.Redact([]byte(value)))) }
	var progress, oid string
	if position != nil {
		progress, oid = s.rebaseProgress(position), position.OID
	}
	if err := terminal.AnalysisHeader(out, progress, oid, stop.Conflicts, display); err != nil {
		return nil, err
	}
	for attempt := 1; ; attempt++ {
		if err := verify(); err != nil {
			return nil, err
		}
		start := time.Now()
		done := s.engine.Report.Begin(s.ctx, terminal.Analyzing)
		current := stop
		current.Retain = s.retainEvidence(stopID, round, attempt, nil)
		analysis, analysisErr := analyzer.Analyze(s.ctx, current)
		done()
		elapsed := time.Since(start)
		if s.ctx.Err() != nil || cleanupUncertain(analysisErr) || failure.IsKind(analysisErr, failure.Audit) {
			return nil, errors.Join(analysisErr, s.ctx.Err())
		}
		if err := verify(); err != nil {
			return nil, err
		}
		analysisErr = errors.Join(analysisErr, analysis.Validate())
		var result *resolver.Analysis
		var advice string
		if analysisErr == nil {
			result = &analysis
		} else {
			advice = terminal.ProviderAdvice(journal.Classify(analysisErr))
		}
		action, guidance, inputErr := s.interaction.ReviewAnalysis(s.ctx, out, result, advice, display)
		if action == review.AnalysisArbitrate {
			inputErr = arbitrate(attempt, *result.Arbitration)
		}
		if err = s.logs.RecordAnalysis(stopID, attempt, result, string(action), guidance, elapsed, analysisErr, inputErr); err != nil {
			return nil, errors.Join(err, inputErr)
		}
		if action == review.AnalysisArbitrate && inputErr != nil {
			return nil, inputErr
		}
		if inputErr != nil {
			if s.ctx.Err() != nil {
				return nil, s.ctx.Err()
			}
			return nil, stopped("Cannot read analysis input; conflict preserved")
		}
		switch action {
		case review.AnalysisStop:
			return nil, journal.Attribute(stopped("Assistance stopped after analysis; conflict preserved"), "interruption", "user_quit", "analysis")
		case review.AnalysisRetry:
			continue
		case review.AnalysisSkip:
			return nil, verify()
		default:
			return &resolver.Guidance{Analysis: *result, UserInstruction: string(s.journal.Redact([]byte(guidance)))}, verify()
		}
	}
}
