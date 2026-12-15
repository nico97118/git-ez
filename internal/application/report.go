// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
	"github.com/nico97118/git-ez-go/internal/validation"
)

func operationSummary(ctx context.Context, g git.Client, c config.Config, q cli.Request, r engine.Result, err error, report *terminal.Reporter, diagnostics io.Writer) {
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
		} else if r.FinalValidation == validation.Passed {
			report.Highlight(termstyle.Success, "git-ez: %s completed · Final check passed", name)
		} else {
			report.Highlight(termstyle.Success, "git-ez: %s completed successfully.", name)
		}
		report.Detail("  %s resolved (%s)", terminal.Count(r.ConflictSets, "conflict set"), terminal.Count(r.ConflictFiles, "file occurrence"))
		report.Detail("  Resolution time: %.1fs", r.ResolutionTime.Seconds())
		if total := r.TokensInput + r.TokensOutput; total > 0 {
			report.Detail("  Tokens used: %s (input %s, output %s)", terminal.FormatTokens(total), terminal.FormatTokens(r.TokensInput), terminal.FormatTokens(r.TokensOutput))
		}
		return
	}
	if journal.Classify(err).Code == "record_conflict_failed" {
		report.DiagnosticStyle(termstyle.Failure, "git-ez: Could not record the conflict and resolution commits. Native merge: %s.", r.ResultOID)
	} else if r.Integrated {
		switch r.FinalValidation {
		case validation.Interrupted:
			report.DiagnosticStyle(termstyle.Warning, "git-ez: %s completed · Final check interrupted", name)
		case validation.TimedOut:
			report.DiagnosticStyle(termstyle.Failure, "git-ez: %s completed · Final check timed out", name)
		case validation.NotStarted:
			report.DiagnosticStyle(termstyle.Failure, "git-ez: %s completed · Final check could not start", name)
		case validation.Failed:
			report.DiagnosticStyle(termstyle.Failure, "git-ez: %s completed · Final check failed", name)
		default:
			report.DiagnosticStyle(termstyle.Warning, "git-ez: %s completed · Verification failed", name)
		}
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
		report.Detail("  Tokens used: %s (input %s, output %s)", terminal.FormatTokens(total), terminal.FormatTokens(r.TokensInput), terminal.FormatTokens(r.TokensOutput))
	}
	if q.Command != "resolve" && q.Command != "stash-pop" && !r.Integrated && !failure.IsKind(err, failure.Cleanup) {
		continuationHint(ctx, g, c, q, diagnostics)
	}
}
