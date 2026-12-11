// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

// ShowExecution uses a full ID as a direct lookup. The human-oriented
// discovery path remains available for detailed audits and abbreviated IDs.
func ShowExecution(ctx context.Context, g git.Client, id, path *string, machine, verbose bool, out, destination io.Writer) (bool, error) {
	if path != nil {
		return false, nil
	}
	gitdir, err := g.GitDir(ctx)
	if err != nil {
		return true, err
	}
	var report journal.ExecutionReport
	switch {
	case id == nil:
		report, err = latestExecution(gitdir)
	case journal.IsExecutionID(*id):
		report, err = loadExecution(gitdir, *id)
	case machine:
		return true, fmt.Errorf("JSON output requires a full execution report ID")
	default:
		return false, nil
	}
	if os.IsNotExist(err) {
		if id == nil {
			return true, fmt.Errorf("No finalized execution report for this worktree")
		}
		if machine {
			return true, fmt.Errorf("No finalized execution report for %s", *id)
		}
		return false, nil
	}
	if err != nil {
		return true, err
	}
	if verbose && report.AuditPath != nil {
		detailed, err := decodeRun(filepath.Dir(*report.AuditPath))
		if err != nil {
			return true, err
		}
		return true, renderTo(detailed, true, out, termstyle.For(destination))
	}
	if machine || id == nil || report.AuditPath == nil {
		return true, renderExecution(out, report, machine, termstyle.For(destination))
	}
	return false, nil
}

func openAuditPath(path string) (*os.Root, error) {
	if _, err := os.Lstat(path); err != nil {
		return nil, err
	}
	return openRoot(path)
}

func loadExecution(gitdir, id string) (journal.ExecutionReport, error) {
	root, err := openAuditPath(journal.AuditDir(gitdir, id))
	if err != nil {
		return journal.ExecutionReport{}, err
	}
	defer root.Close()
	return readExecution(root, gitdir, id)
}

func readExecution(root *os.Root, gitdir, id string) (journal.ExecutionReport, error) {
	var report journal.ExecutionReport
	raw, err := read(root, journal.ExecutionReportName, metadataLimit)
	if err != nil {
		return report, err
	}
	if err = json.Unmarshal(raw, &report); err != nil {
		return report, err
	}
	if report.SchemaVersion != 1 || report.Summary.SchemaVersion != 1 || report.Summary.ExecutionID != id {
		return report, fmt.Errorf("Invalid execution report for %s", id)
	}
	if report.AuditPath != nil {
		path := filepath.Join(journal.AuditDir(gitdir, id), "run.json")
		report.AuditPath = &path
	}
	return report, nil
}

func latestExecution(gitdir string) (journal.ExecutionReport, error) {
	var selected journal.ExecutionReport
	root, err := openAuditPath(journal.AuditDir(gitdir, ""))
	if err != nil {
		return selected, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return selected, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(10001)
	if err != nil && err != io.EOF {
		return selected, err
	}
	if len(entries) > 10000 {
		return selected, fmt.Errorf("Execution report discovery limit exceeded; use a full run ID")
	}
	for _, entry := range entries {
		id := entry.Name()
		if !entry.IsDir() || !journal.IsExecutionID(id) {
			continue
		}
		report, err := loadExecution(gitdir, id)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return selected, err
		}
		finished, last := report.Summary.Timing.FinishedAt, selected.Summary.Timing.FinishedAt
		if finished.After(last) || finished.Equal(last) && report.Summary.ExecutionID > selected.Summary.ExecutionID {
			selected = report
		}
	}
	if selected.SchemaVersion == 0 {
		return selected, os.ErrNotExist
	}
	return selected, nil
}

func renderExecution(out io.Writer, report journal.ExecutionReport, machine bool, color termstyle.Color) error {
	if machine {
		return json.NewEncoder(out).Encode(report)
	}
	s := report.Summary
	_, err := fmt.Fprintf(out, "%s %s\nOperation: %s\nStatus: %s (exit %d)\nIntegration completed: %t\nFinal validation: %s\nConflicts: %d observed, %d resolved by the model, %d unconfirmed\n",
		color.Text(termstyle.Heading, "Audit ID:"), review.SafeText(s.ExecutionID), review.SafeText(s.Operation.Type),
		color.Text(statusStyle(s.Outcome.Status), review.SafeText(s.Outcome.Status)),
		s.Outcome.ExitCode, s.Outcome.IntegrationCompleted, color.Text(statusStyle(report.FinalValidation), review.SafeText(report.FinalValidation)),
		s.Conflicts.Encountered, s.Conflicts.ResolvedByLLM, s.Conflicts.Unresolved)
	return err
}

func statusStyle(status string) termstyle.Style {
	switch status {
	case "success", "succeeded", "native_completed", "passed":
		return termstyle.Success
	case "failed", "timed_out":
		return termstyle.Failure
	case "running", "interrupted", "arbitration_required":
		return termstyle.Warning
	default:
		return ""
	}
}
