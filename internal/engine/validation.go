// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
	"github.com/nico97118/git-ez-go/internal/validation"
)

func (s *session) validationCommand() string {
	// Redact literal arguments before shell-style quoting can split a secret.
	displayArgs := make([]string, len(s.request.Validation))
	for i, arg := range s.request.Validation {
		displayArgs[i] = string(s.journal.Redact([]byte(arg)))
	}
	return terminal.Command(displayArgs)
}

func (s *session) validate(attempt *proposalAttempt) (*validation.Result, error) {
	v := &validation.Result{Command: s.request.Validation, Status: validation.Running}
	destination := s.journal
	if attempt != nil {
		destination = attempt.Artifacts
		attempt.Check(*v)
	} else {
		s.journal.FinalCheck(v)
	}
	if e := s.journal.Save(); e != nil {
		v.Status = validation.NotStarted
		if attempt != nil {
			attempt.Check(*v)
		}
		return v, e
	}
	stdout := newDiagnostic(destination, "validation.stdout")
	stderr := newDiagnostic(destination, "validation.stderr")
	command := s.validationCommand()
	s.engine.Report.Detail("  Running: %s", command)
	stopProgress := s.engine.Report.Begin(s.ctx, "Check in progress")
	defer stopProgress()
	r, e := runValidation(s.ctx, s.engine.Git, s.request.Validation, s.engine.Config.TimeoutDuration(), stdout, stderr)
	stopProgress()
	switch {
	case errors.Is(e, context.Canceled):
		v.Status = validation.Interrupted
	case r.TimedOut:
		v.Status = validation.TimedOut
	case !r.Started:
		v.Status = validation.NotStarted
	case e != nil || r.ExitCode != 0:
		v.Status = validation.Failed
	default:
		v.Status = validation.Passed
	}
	if metrics := journal.ExecutionFrom(s.ctx); metrics != nil && r.Started {
		counts := &metrics.Summary.Validation
		counts.Executions++
		switch v.Status {
		case validation.Interrupted:
			counts.Interrupted++
		case validation.TimedOut:
			counts.TimedOut++
		case validation.Failed:
			counts.Failed++
		default:
			counts.Passed++
		}
	}
	v.StdoutAvailable, v.StderrAvailable = stdout.finish(r.Started), stderr.finish(r.Started)
	v.StdoutPreview, v.StderrPreview = stdout.preview.buffer.String(), stderr.preview.buffer.String()
	v.StdoutPreviewTruncated, v.StderrPreviewTruncated = stdout.preview.truncated, stderr.preview.truncated
	if stdout.err != nil {
		s.diagnosticWarning(v, "stdout")
	}
	if stderr.err != nil {
		s.diagnosticWarning(v, "stderr")
	}
	if r.Started {
		v.ReturnCode = &r.ExitCode
	}
	v.StdoutTruncated, v.StderrTruncated = r.StdoutTruncated, r.StderrTruncated
	if v.Status == validation.Passed && attempt == nil && s.result.ResolverCalls == 0 {
		s.engine.Report.Highlight(termstyle.Success, "git-ez: Check passed.")
	}
	if v.Status != validation.Passed && attempt == nil {
		s.engine.Report.Detail("  Command: %s", command)
		if r.Started && r.ExitCode >= 0 {
			s.engine.Report.Diagnostic("  Exit code: %d", r.ExitCode)
		}
		destination := s.engine.Err
		if destination == nil {
			destination = io.Discard
		}
		for _, stream := range []string{"stderr", "stdout"} {
			if _, preview := v.Stream(stream); strings.TrimSpace(preview) != "" {
				s.engine.Report.Diagnostic("  %s:", stream)
				fmt.Fprintln(destination, review.DiagnosticPreview(preview))
			}
		}
		if s.journal.Persistent() {
			s.engine.Report.Detail("  Retained diagnostics (may be incomplete): %s", s.journal.Directory)
		}
	}
	if attempt != nil {
		attempt.Check(*v)
	}
	if saveErr := s.journal.Save(); saveErr != nil {
		return v, errors.Join(e, saveErr)
	}
	if e != nil {
		code := "check_execution_failed"
		if r.TimedOut {
			code = "check_timeout"
		}
		return v, journal.Attribute(e, "validation", code, "validation")
	}
	if r.ExitCode != 0 {
		return v, journal.Attribute(stopped(fmt.Sprintf("Validation failed with code %d", r.ExitCode)), "validation", "check_failed", "validation")
	}
	return v, nil
}
