// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func operationSummary(ctx context.Context, en *engine.Engine, q cli.Request, r engine.Result, err error, report *terminal.Reporter, diagnostics io.Writer) {
	name := strings.ToUpper(q.Command[:1]) + q.Command[1:]
	if err == nil {
		if r.ResolverCalls == 0 {
			return
		}
		if q.Command == "resolve" {
			report.Highlight(termstyle.Success, "git-ez: Resolutions staged. Review with git diff --cached.")
		} else {
			report.Highlight(termstyle.Success, "git-ez: %s completed successfully.", name)
		}
		report.Info("  %s resolved (%s)", terminal.Count(r.ConflictSets, "conflict set"), terminal.Count(r.ConflictFiles, "file occurrence"))
		report.Info("  Resolution time: %.1fs", r.ResolutionTime.Seconds())
		if r.Directory != "" {
			report.Info("  Audit: %s", r.Directory)
		}
		return
	}
	if r.Integrated {
		report.DiagnosticStyle(termstyle.Success, "git-ez: %s completed successfully.", name)
		if r.FinalValidationFailed {
			report.DiagnosticStyle(termstyle.Failure, "git-ez: Final validation failed.")
		}
		report.Diagnostic("  Git integration is complete. Review the errors before proceeding.")
	} else if r.ResolverCalls > 0 {
		if errors.Is(err, context.Canceled) {
			report.DiagnosticStyle(termstyle.Warning, "git-ez: Conflict resolution interrupted.")
		} else {
			report.DiagnosticStyle(termstyle.Failure, "git-ez: Unable to resolve conflicts.")
		}
	}
	if r.Directory != "" {
		report.Diagnostic("  Audit: %s", r.Directory)
	}
	if q.Command != "resolve" && !r.Integrated && !failure.IsKind(err, failure.Cleanup) {
		continuationHint(ctx, en.Git, en.Config, q, diagnostics)
	}
}
