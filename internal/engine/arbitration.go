// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"errors"

	"github.com/nico97118/git-ez-go/internal/resolver"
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
