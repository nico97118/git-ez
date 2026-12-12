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
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func operationSummary(ctx context.Context, en *engine.Engine, q cli.Request, r engine.Result, err error, report *terminal.Reporter, diagnostics io.Writer) {
	name := strings.ToUpper(q.Command[:1]) + q.Command[1:]
	if err == nil {
		if r.ResolverCalls == 0 {
			return
		}
		if q.Command == "resolve" || q.Command == "stash-pop" {
			report.Highlight(termstyle.Success, "git-ez: Resolutions staged.")
			report.Info("  Review staged changes with git diff --cached.")
			if q.Command == "stash-pop" {
				report.Info("  Git kept the stash entry. Inspect git status and git stash list before dropping it.")
			}
		} else {
			report.Highlight(termstyle.Success, "git-ez: %s completed successfully.", name)
			if r.FinalValidation == "passed" {
				report.Highlight(termstyle.Success, "  Final validation passed.")
			}
		}
		report.Info("  %s resolved (%s)", terminal.Count(r.ConflictSets, "conflict set"), terminal.Count(r.ConflictFiles, "file occurrence"))
		report.Info("  Resolution time: %.1fs", r.ResolutionTime.Seconds())
		if total := r.TokensInput + r.TokensOutput; total > 0 {
			report.Info("  Tokens used: %s (input %s, output %s)", terminal.FormatTokens(total), terminal.FormatTokens(r.TokensInput), terminal.FormatTokens(r.TokensOutput))
		}
		if r.Directory != "" {
			report.Info("  Audit: %s", r.Directory)
		}
		return
	}
	if journal.Classify(err).Code == "record_conflict_failed" {
		report.DiagnosticStyle(termstyle.Failure, "git-ez: Could not record the conflict and resolution commits. Native merge: %s.", r.ResultOID)
	} else if r.Integrated {
		report.DiagnosticStyle(termstyle.Success, "git-ez: %s completed successfully.", name)
		switch r.FinalValidation {
		case "interrupted":
			report.DiagnosticStyle(termstyle.Warning, "  Final validation interrupted.")
		case "timed_out":
			report.DiagnosticStyle(termstyle.Failure, "  Final validation timed out.")
		case "not_started":
			report.DiagnosticStyle(termstyle.Failure, "  Final validation could not start.")
		case "failed":
			report.DiagnosticStyle(termstyle.Failure, "  Final validation failed.")
		case "passed":
			report.DiagnosticStyle(termstyle.Success, "  Final validation passed.")
		}
		report.Diagnostic("  Review the diagnostics before proceeding.")
	} else if r.ConflictSets > 0 {
		if errors.Is(err, context.Canceled) {
			report.DiagnosticStyle(termstyle.Warning, "git-ez: Conflict resolution interrupted.")
		} else if journal.Classify(err).Code != "user_quit" {
			report.DiagnosticStyle(termstyle.Failure, "git-ez: Unable to resolve conflicts.")
		}
		report.Diagnostic("  The working tree and index were left in their current state.")
		report.Diagnostic("  Inspect the current state with git status.")
	}
	if total := r.TokensInput + r.TokensOutput; total > 0 {
		report.Diagnostic("  Tokens used: %s (input %s, output %s)", terminal.FormatTokens(total), terminal.FormatTokens(r.TokensInput), terminal.FormatTokens(r.TokensOutput))
	}
	if r.Directory != "" {
		report.Diagnostic("  Audit: %s", r.Directory)
	}
	if q.Command != "resolve" && q.Command != "stash-pop" && !r.Integrated && !failure.IsKind(err, failure.Cleanup) {
		continuationHint(ctx, en.Git, en.Config, q, diagnostics)
	}
}
