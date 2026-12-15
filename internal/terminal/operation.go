// SPDX-License-Identifier: GPL-3.0-only
package terminal

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
	"github.com/nico97118/git-ez-go/internal/validation"
)

func AnalysisHeader(out io.Writer, progress, oid string, conflicts []resolver.Conflict, display func(string) string) error {
	color := termstyle.For(out)
	if oid != "" {
		if _, err := fmt.Fprintf(out, "Rebasing commit %s — %.7s\n\n", progress, oid); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(out, color.Text(termstyle.Warning, "Conflict detected — "+Count(len(conflicts), "file"))); err != nil {
		return err
	}
	for _, conflict := range conflicts {
		if _, err := fmt.Fprintln(out, "  "+display(conflict.Path)); err != nil {
			return err
		}
	}
	return nil
}

func (report *Reporter) Arbitration(stop error, request resolver.ArbitrationRequest) {
	report.Warning("%s", stop)
	report.Diagnostic("  Ours: %s", request.OursIntent)
	report.Diagnostic("  Theirs: %s", request.TheirsIntent)
	report.Diagnostic("  Dilemma: %s", request.Reason)
	report.Diagnostic("  Decision required: %s", request.Question)
	for _, option := range request.Options {
		report.Diagnostic("  %s: %s", option.Label, option.Consequence)
	}
	report.Diagnostic("Inspect the current working tree and index with git status.")
}

func (r *Reporter) Resolving(set, files int, model, provider string) {
	r.Highlight(termstyle.Warning, "git-ez: Resolving conflict set %d (%s)", set, Count(files, "file"))
	if set == 1 {
		r.Info("  Model: %s (%s)", model, provider)
	} else {
		r.Detail("  Model: %s (%s)", model, provider)
	}
}

func (report *Reporter) FailedCheck(destination io.Writer, command string, check *validation.Result, directory string) {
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
	if directory != "" {
		report.Detail("  Retained diagnostics (may be incomplete): %s", directory)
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
	Checked    = "git-ez: Check passed."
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
