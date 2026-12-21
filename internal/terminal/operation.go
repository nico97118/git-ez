// SPDX-License-Identifier: GPL-3.0-only
package terminal

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
	"github.com/nico97118/git-ez-go/internal/validation"
)

// GitAdvice also appears in saved reports. Never infer a live continuation
// command from a historical failure.
func GitAdvice(problem *journal.Failure) string {
	if problem == nil || problem.Category != "git" || problem.Stage != "preflight" {
		return ""
	}
	switch problem.Code {
	case "invalid_revision":
		return "Check the revision name and confirm that the commit exists in this repository."
	case "dirty_worktree":
		return "Check git status for staged, unstaged and untracked files. Save your changes before retrying."
	case "detached_head":
		return "Preserve any detached commits, then switch to a local branch before starting an integration."
	case "operation_in_progress":
		return "Check git status and finish the existing operation before starting another."
	case "unmerged_index":
		return "Review git status. Resolve and stage the conflicts manually or use git ez resolve for supported text conflicts."
	case "no_unmerged_entries":
		return "Check git status and review any staged changes with git diff --cached."
	case "no_active_operation":
		return "Check git status to see which operation is active in this worktree."
	}
	return ""
}

// ModelAdvice only renders known classifications, including when a report
// comes from an untrusted archive. Never interpolate provider error text.
func ModelAdvice(problem *journal.Failure) string {
	if problem == nil {
		return ""
	}
	if problem.Category == "resolution" {
		switch problem.Code {
		case "invalid_model_output":
			return "The model returned an invalid response. Retry or choose a model that supports the requested format."
		case "no_valid_analysis":
			return "The model stopped without a valid analysis. Retry or generate a proposal without analysis."
		case "no_verified_proposal":
			return "The model stopped without a verified proposal. Review any edits with git diff before retrying."
		case "model_request_limit":
			return "Model request limit reached. Review ez.agentMaxTurns before retrying. Summaries also count."
		case "tool_request_limit":
			return "Tool request limit reached. Review ez.agentMaxToolCalls before retrying. Each call in a batch counts."
		}
		return ""
	}
	if problem.Category != "provider" {
		return ""
	}
	switch problem.Code {
	case "response_truncated":
		return "The provider cut the reply short. Check ez.modelMaxOutputTokens and the model's context window."
	case "response_too_large":
		return "The provider response exceeded 16 MiB. Reduce the output limit or check ez.endpoint."
	case "context_wall_exceeded":
		return "The request may be too large. Check the endpoint's request size limit and compare ez.modelContextTokens with the model's context window."
	case "malformed_response":
		return "The provider returned invalid JSON. Check ez.endpoint and the API selected by ez.provider."
	case "network_error":
		return "Cannot reach the model provider. Check ez.endpoint and the network connection."
	case "timeout":
		return "The model request timed out. Check provider availability and ez.timeout."
	case "authentication_failed":
		return "Provider authentication failed. Check ez.apiKeyEnv and any overriding ez.apiKey."
	case "authorization_failed":
		return "The provider denied access. Check permissions for the configured model."
	case "resource_not_found":
		return "The provider could not find the requested resource. Check ez.endpoint and ez.model."
	case "rate_or_quota_limited":
		return "The provider limited requests. Check your quota or wait before retrying."
	case "service_unavailable":
		return "The provider is unavailable. Check its status and retry later."
	}
	return ""
}

func AnalysisHeader(out io.Writer, progress, oid string, conflicts []resolver.Conflict, display func(string) string) error {
	color := termstyle.For(out)
	if oid != "" {
		heading := fmt.Sprintf("Rebasing commit %s — %.7s", progress, oid)
		if _, err := fmt.Fprintf(out, "%s\n\n", color.Text(termstyle.Accent, heading)); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(out, color.Text(termstyle.Warning, "Conflict detected — "+termstyle.Count(len(conflicts), "file"))); err != nil {
		return err
	}
	for _, conflict := range conflicts {
		if _, err := fmt.Fprintln(out, "  "+display(conflict.Path)); err != nil {
			return err
		}
	}
	return nil
}

func (report *Reporter) Arbitration(operation string, stop error, request resolver.ArbitrationRequest) {
	report.Warning("%s", stop)
	ours, theirs := review.ConflictSides(operation)
	report.Diagnostic("  %s: %s", ours, request.OursIntent)
	report.Diagnostic("  %s: %s", theirs, request.TheirsIntent)
	report.Diagnostic("  Dilemma: %s", request.Reason)
	report.Diagnostic("  Decision required: %s", request.Question)
	for _, option := range request.Options {
		report.Diagnostic("  %s: %s", option.Label, option.Consequence)
	}
}

func (r *Reporter) Resolving(set, files int, model, provider string) {
	r.Highlight(termstyle.Warning, Resolving, set, termstyle.Count(files, "file"))
	if set == 1 {
		r.Info("  Model: %s (%s)", model, provider)
	} else {
		r.Detail("  Model: %s (%s)", model, provider)
	}
}

func (report *Reporter) FailedCheck(destination io.Writer, command string, check *validation.Result) {
	report.Detail("  Command: %s", command)
	if code := check.ReturnCode; code != nil && *code >= 0 {
		report.Diagnostic("  Exit code: %d", *code)
	}

	if destination == nil {
		destination = io.Discard
	}
	for _, stream := range []string{"stderr", "stdout"} {
		if _, preview := check.Stream(stream); strings.TrimSpace(preview) != "" {
			report.Diagnostic("  %s:", stream)
			fmt.Fprintln(destination, review.DiagnosticPreview(preview))
		}
	}
}

func (r *Reporter) Checking(ctx context.Context, command string) func() {
	r.Detail("  Running: %s", command)
	return r.Begin(ctx, "Check in progress")
}
func (r *Reporter) Preparing(ctx context.Context, attempt int) func() {
	return r.Begin(ctx, fmt.Sprintf("Resolution attempt %d · Preparing proposal", attempt))
}

const (
	Resolving  = "git-ez: Resolving conflict set %d (%s)"
	Resolved   = "git-ez: Conflict set resolved (%.1fs)"
	Revising   = "git-ez: Check failed · Revising proposal"
	Analyzing  = "Preparing conflict analysis"
	Validating = "git-ez: Validating proposal..."
	Recorded   = "git-ez: Recorded conflict %s and resolution %s"
)

func AuditWarning(out io.Writer, message string) {
	if out != nil {
		fmt.Fprintln(out, "git-ez: warning:", message)
	}
}
