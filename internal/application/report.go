// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func operationSummary(ctx context.Context, g git.Client, c config.Config, q cli.Request, r engine.Result, err error, report *terminal.Reporter, diagnostics io.Writer) {
	name := strings.ToUpper(q.Command[:1]) + q.Command[1:]
	if err == nil && r.NativeStatus != nil && *r.NativeStatus != 0 {
		nativeStopHint(ctx, g, c, r.UnmergedPaths, report)
		return
	}
	if err == nil {
		if r.ResolverCalls == 0 {
			return
		}
		if q.Command == "resolve" || q.Command == "stash-pop" {
			report.Success("git-ez: Resolutions staged.")
			prefix := gitPrefix(g.Dir, c.ResolvedAPIKey(nil))
			if prefix != "" {
				report.Info("  Review staged changes with %s diff --cached.", prefix)
				if q.Command == "resolve" && !q.Quiet && r.ActiveIntegration != nil && *r.ActiveIntegration && r.UnmergedPaths != nil && *r.UnmergedPaths == 0 {
					state, cancel := context.WithTimeout(ctx, 2*time.Second)
					defer cancel()
					if op, _ := g.RecoveryOperation(state); op != "" {
						report.Info("  After review, continue with %s %s --continue.", prefix, op)
					} else {
						report.Info("  Check %s status for the next step.", prefix)
					}
				}
				if q.Command == "stash-pop" {
					report.Info("  Git kept the stash entry. Inspect %s status and %s stash list before dropping it.", prefix, prefix)
				}
			} else if q.Command == "stash-pop" {
				report.Info("  Git kept the stash entry. Review staged changes in the affected worktree before dropping it.")
			}
		} else {
			report.Success("git-ez: %s completed successfully.", name)
		}
		report.Detail("  %s resolved (%s)", termstyle.Count(r.ConflictSets, "conflict set"), termstyle.Count(r.ConflictFiles, "file occurrence"))
		report.Detail("  Resolution time: %.1fs", r.ResolutionTime.Seconds())
	} else if problem := journal.Classify(err); problem.Code == "record_conflict_failed" {
		report.DiagnosticStyle(termstyle.Failure, "git-ez: Could not record the conflict and resolution commits. Native merge: %s.", r.ResultOID)
	} else if r.Integrated {
		report.Warning("git-ez: %s completed · Verification failed", name)
	} else if r.ConflictSets > 0 {
		if errors.Is(err, context.Canceled) {
			report.Warning("git-ez: Conflict resolution interrupted.")
		} else if problem.Code != "user_quit" {
			report.DiagnosticStyle(termstyle.Failure, "git-ez: Unable to resolve conflicts.")
			if advice := terminal.ModelAdvice(problem); advice != "" {
				report.Diagnostic("  %s", advice)
			}
		}
		report.Diagnostic("  The working tree and index were left in their current state.")
		if prefix := gitPrefix(g.Dir, c.ResolvedAPIKey(nil)); prefix != "" {
			report.Diagnostic("  Inspect the current state with %s status.", prefix)
		}
	}
	if total := r.TokensInput + r.TokensOutput; total > 0 {
		report.Detail("  Tokens used: %s (input %s, output %s)", terminal.FormatTokens(total), terminal.FormatTokens(r.TokensInput), terminal.FormatTokens(r.TokensOutput))
	}
	if err == nil || q.Command == "resolve" || q.Command == "stash-pop" || r.Integrated || journal.Classify(err).Stage == "preflight" {
		return
	}
	// Only suggest recovery for an operation observed under our checkout
	// lock. Otherwise the markers can belong to another running invocation.
	if r.ActiveIntegration != nil && *r.ActiveIntegration && !failure.IsKind(err, failure.Cleanup) {
		continuationHint(ctx, g, c, q, diagnostics)
	}
}
