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

func stagedSummary(ctx context.Context, g git.Client, prefix string, q cli.Request, r engine.Result, report *terminal.Reporter) {
	report.Success("git-ez: Resolutions staged.")
	if prefix == "" {
		report.Info("  Review staged changes in the affected worktree.")
		if q.Command == "stash-pop" {
			report.Info("  Git kept the stash entry.")
		}
		return
	}
	report.Info("  Review staged changes with %s diff --cached.", prefix)
	if q.Command == "stash-pop" {
		report.Info("  Git kept the stash entry. Inspect %s status and %s stash list before dropping it.", prefix, prefix)
		return
	}
	if q.Quiet || r.ActiveIntegration == nil || !*r.ActiveIntegration || r.UnmergedPaths == nil || *r.UnmergedPaths != 0 {
		return
	}
	state, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if op, _ := g.RecoveryOperation(state); op != "" {
		report.Info("  After review, continue with %s %s --continue.", prefix, op)
	} else {
		report.Info("  Check %s status for the next step.", prefix)
	}
}

func operationSummary(ctx context.Context, g git.Client, c config.Config, q cli.Request, r engine.Result, err error, report *terminal.Reporter, diagnostics io.Writer) {
	name := strings.ToUpper(q.Command[:1]) + q.Command[1:]
	if err == nil && r.NativeStatus != nil && *r.NativeStatus != 0 {
		nativeStopHint(ctx, g, c, r.UnmergedPaths, report)
		return
	}
	if err == nil && r.ResolverCalls == 0 {
		return
	}
	problem := journal.Classify(err)
	if err == nil {
		if q.Command == "resolve" || q.Command == "stash-pop" {
			stagedSummary(ctx, g, gitPrefix(g.Dir, c.ResolvedAPIKey(nil)), q, r, report)
		} else {
			report.Success("git-ez: %s completed successfully.", name)
		}
		report.Detail("  %s resolved (%s)", termstyle.Count(r.ConflictSets, "conflict set"), termstyle.Count(r.ConflictFiles, "file occurrence"))
		report.Detail("  Resolution time: %.1fs", r.ResolutionTime.Seconds())
	} else if problem.Code == "record_conflict_failed" {
		report.DiagnosticStyle(termstyle.Failure, "git-ez: Could not record the conflict and resolution commits. Native merge: %s.", r.ResultOID)
	} else if r.Integrated {
		report.Warning("git-ez: %s completed · Verification failed", name)
	} else if r.ConflictSets > 0 || (problem.Code == "command_failed" && r.UnmergedPaths != nil && *r.UnmergedPaths > 0) {
		// Native Git can leave conflicts before assistance starts, for
		// example when a stash also fails to restore an untracked file.
		noUnmerged := r.UnmergedPaths != nil && *r.UnmergedPaths == 0
		if errors.Is(err, context.Canceled) {
			report.Warning("git-ez: Conflict resolution interrupted.")
		} else if noUnmerged {
			report.Warning("git-ez: Operation stopped with no unmerged paths.")
		} else if problem.Code != "user_quit" {
			report.DiagnosticStyle(termstyle.Failure, "git-ez: Unable to resolve conflicts.")
			if advice := terminal.ModelAdvice(problem); advice != "" {
				report.Diagnostic("  %s", advice)
			}
		}
		report.Diagnostic("  The working tree and index were left in their current state.")
		prefix := gitPrefix(g.Dir, c.ResolvedAPIKey(nil))
		switch {
		case prefix == "":
			report.Diagnostic("  Inspect Git status in the affected worktree.")
		case noUnmerged:
			report.Diagnostic("  Review staged changes with %s diff --cached.", prefix)
		case r.UnmergedPaths != nil:
			report.Diagnostic("  %s. Inspect with %s status.", termstyle.Count(*r.UnmergedPaths, "unmerged path"), prefix)
		default:
			report.Diagnostic("  Inspect the current state with %s status.", prefix)
		}
		if q.Command == "stash-pop" && !failure.IsKind(err, failure.Cleanup) {
			if prefix != "" {
				report.Diagnostic("  Check %s stash list before applying or dropping any entry.", prefix)
			} else {
				report.Diagnostic("  Review the stash list in the affected worktree before applying or dropping any entry.")
			}
		}
	}
	if total := r.TokensInput + r.TokensOutput; total > 0 {
		report.Detail("  Tokens used: %s (input %s, output %s)", terminal.FormatTokens(total), terminal.FormatTokens(r.TokensInput), terminal.FormatTokens(r.TokensOutput))
	}
	if err == nil || q.Command == "resolve" || q.Command == "stash-pop" || r.Integrated || problem.Stage == "preflight" {
		return
	}
	// Only suggest recovery for an operation observed under our checkout
	// lock. Otherwise the markers can belong to another running invocation.
	if r.ActiveIntegration != nil && *r.ActiveIntegration && !failure.IsKind(err, failure.Cleanup) {
		continuationHint(ctx, g, c, q, diagnostics)
	}
}
