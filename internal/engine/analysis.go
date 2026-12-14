// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func (s *session) guideResolution(analyzer resolver.Analyzer, stop resolver.Stop, stopID string, position *position, verify func() error, arbitrate func(int, resolver.ArbitrationRequest) error) (_ *resolver.Guidance, err error) {
	out := s.engine.Err
	if out == nil {
		out = io.Discard
	}
	color := termstyle.For(out)
	display := func(value string) string { return review.SafeText(string(s.journal.Redact([]byte(value)))) }
	var evidence *journal.AppendLog
	if s.logs != nil {
		evidence = s.logs.Analysis()
	} else {
		evidence = s.journal.AppendLog("analysis-" + stopID + ".jsonl")
		defer func() {
			if closeErr := evidence.Close(); closeErr != nil {
				err = errors.Join(err, failure.Wrap(failure.Audit, "Cannot close analysis audit records", closeErr))
			}
		}()
	}
	if position != nil {

		if _, err = fmt.Fprintf(out, "Rebasing commit %s — %.7s\n\n", s.rebaseProgress(position), position.OID); err != nil {
			return nil, err
		}
	}
	if _, err = fmt.Fprintln(out, color.Text(termstyle.Warning, "Conflict detected — "+terminal.Count(len(stop.Conflicts), "file"))); err != nil {
		return nil, err
	}
	for _, conflict := range stop.Conflicts {
		if _, err = fmt.Fprintln(out, "  "+display(conflict.Path)); err != nil {
			return nil, err
		}
	}
	for attempt := 1; ; attempt++ {
		if err := verify(); err != nil {
			return nil, err
		}
		start := time.Now()
		done := s.engine.Report.Begin(s.ctx, "Preparing conflict analysis")
		current := stop
		current.Retain = func(ev resolver.Evidence) error {
			if err := stop.Retain(ev); err != nil {
				return err
			}
			entry := sessionEvidence(s.journal.View["sessions"].([]any), s.journal.Directory, ev.Directory)
			if entry == nil {
				return stopped("Missing analysis session")
			}
			entry["analysis_attempt"] = attempt
			return s.journal.Save()
		}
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
		if analysisErr == nil {
			result = &analysis
		}
		action, guidance, inputErr := s.interaction.ReviewAnalysis(s.ctx, out, result, color, display)
		if action == review.AnalysisArbitrate {
			inputErr = arbitrate(attempt, *result.Arbitration)
		}
		record := map[string]any{"attempt": attempt, "stop_id": stopID, "analysis": result, "decision": string(action), "terminal_user_instruction": guidance, "duration_ms": elapsed.Milliseconds()}
		if analysisErr != nil {
			record["error"] = analysisErr.Error()
		}
		if inputErr != nil {
			record["decision"] = "interrupted"
		}
		if _, err = evidence.JSON(record); err != nil {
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
