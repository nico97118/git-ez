// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

// ShowExecution uses a full ID as a direct lookup. The human-oriented
// discovery path remains available for detailed audits and abbreviated IDs.
func ShowExecution(ctx context.Context, g git.Client, id, path *string, machine, inspect bool, out, destination io.Writer) (bool, error) {
	if path != nil {
		directory, err := filepath.EvalSymlinks(*path)
		if err != nil {
			return true, err
		}
		root, err := openRoot(directory)
		if err != nil {
			return true, err
		}
		defer root.Close()
		report, err := readExecutionAt(root, directory, "")
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil {
			return true, err
		}
		return true, renderExecutionView(ctx, report, machine, inspect, out, destination)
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
		runs, discoverErr := discover(ctx, g, nil, true)
		if discoverErr != nil {
			return true, discoverErr
		}
		var match string
		for _, run := range runs {
			candidate := text(run.data["id"])
			if strings.HasPrefix(candidate, *id) {
				if match != "" {
					return true, fmt.Errorf("Ambiguous audit run identifier; use a longer prefix")
				}
				match = candidate
			}
		}
		if match == "" || !journal.IsExecutionID(match) {
			return false, nil
		}
		report, err = loadExecution(gitdir, match)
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
	return true, renderExecutionView(ctx, report, machine, inspect, out, destination)
}

func renderExecutionView(ctx context.Context, report journal.ExecutionReport, machine, inspect bool, out, destination io.Writer) error {
	if inspect {
		if report.AuditPath == nil {
			return fmt.Errorf("No assistance journal was recorded for %s", report.Summary.ExecutionID)
		}
		if archived(report) {
			return showArchive(ctx, *report.AuditPath, report.Summary.ExecutionID, machine, true, out, destination)
		}
		detailed, err := decodeRun(filepath.Dir(*report.AuditPath))
		if err != nil {
			return err
		}
		return renderTo(detailed, true, out, termstyle.For(destination))
	}
	return renderExecution(out, report, machine, termstyle.For(destination))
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
	return readExecutionAt(root, journal.AuditDir(gitdir, id), id)
}

var errReportVersion = errors.New("unsupported execution report version")

func readExecutionAt(root *os.Root, directory, id string) (journal.ExecutionReport, error) {
	var report journal.ExecutionReport
	raw, err := read(root, journal.ExecutionReportName, metadataLimit)
	if err != nil {
		return report, err
	}
	report, err = decodeExecutionReport(raw, id)
	if err != nil {
		return report, err
	}
	if report.AuditPath != nil {
		path := filepath.Join(directory, "run.json")
		if archived(report) {
			path = filepath.Join(directory, evidenceName)
		}
		report.AuditPath = &path
	}
	return report, nil
}

// A missing or null exit code decodes as zero in the public Go struct.
// Check presence as well as consistency before returning a result to scripts.
func decodeExecutionReport(raw []byte, id string) (journal.ExecutionReport, error) {
	var report journal.ExecutionReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return report, err
	}
	if id == "" {
		id = report.Summary.ExecutionID
	}
	if report.SchemaVersion < 1 || report.Summary.SchemaVersion != 1 || !journal.IsExecutionID(id) || report.Summary.ExecutionID != id {
		return report, fmt.Errorf("Invalid execution report for %s", id)
	}
	if report.SchemaVersion != journal.ExecutionReportVersion {
		return report, fmt.Errorf("%w %d for %s", errReportVersion, report.SchemaVersion, id)
	}
	var required struct {
		Summary struct {
			Outcome struct {
				ExitCode   *int            `json:"exit_code"`
				Integrated *bool           `json:"integration_completed"`
				Failure    json.RawMessage `json:"failure"`
			} `json:"outcome"`
		} `json:"execution_summary"`
	}
	if err := json.Unmarshal(raw, &required); err != nil {
		return report, err
	}
	fields := required.Summary.Outcome
	if fields.ExitCode == nil || fields.Integrated == nil || fields.Failure == nil {
		return report, fmt.Errorf("Incomplete execution outcome for %s", id)
	}
	if !report.Summary.Outcome.Valid() {
		return report, fmt.Errorf("Invalid execution outcome for %s", id)
	}
	if report.Summary.Outcome.Failure != nil {
		// A null retryable value means unknown. The field is still required.
		var failure struct {
			Retryable json.RawMessage `json:"retryable"`
		}
		if err := json.Unmarshal(fields.Failure, &failure); err != nil {
			return report, err
		}
		if failure.Retryable == nil {
			return report, fmt.Errorf("Incomplete execution outcome for %s", id)
		}
	}
	return report, nil
}

func runIDs(gitdir string) ([]string, error) {
	root, err := openAuditPath(journal.AuditDir(gitdir, ""))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(10001)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if len(entries) > 10000 {
		return nil, fmt.Errorf("Execution report discovery limit exceeded; use a full run ID")
	}
	var ids []string
	for _, entry := range entries {
		id := entry.Name()
		if !entry.IsDir() || !journal.IsExecutionID(id) {
			continue
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// MatchingRunIDs excludes incompatible reports from both completion and
// prefix resolution. A journal may exist before its report is published.
func MatchingRunIDs(ctx context.Context, gitdir, prefix string) ([]string, error) {
	ids, err := runIDs(gitdir)
	if err != nil {
		return nil, err
	}
	var matches []string
	for _, id := range ids {
		if !strings.HasPrefix(id, prefix) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, err := loadExecution(gitdir, id); errors.Is(err, errReportVersion) {
			continue
		}
		matches = append(matches, id)
	}
	return matches, nil
}

func ResolvePrefix(ctx context.Context, gitdir, prefix string) (string, error) {
	matches, err := MatchingRunIDs(ctx, gitdir, prefix)
	if err != nil {
		return "", err
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("No audit matches %s", prefix)
	case 1:
		return matches[0], nil
	default:
		return "", fmt.Errorf("Ambiguous audit ID %s, use a longer prefix", prefix)
	}
}

func latestExecution(gitdir string) (journal.ExecutionReport, error) {
	var selected journal.ExecutionReport
	ids, err := runIDs(gitdir)
	if err != nil {
		return selected, err
	}
	for _, id := range ids {
		report, err := loadExecution(gitdir, id)
		if os.IsNotExist(err) || errors.Is(err, errReportVersion) {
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
		report.Index = nil
		return json.NewEncoder(out).Encode(report)
	}
	s := report.Summary
	_, err := fmt.Fprintf(out, "%s %s\nOperation: %s\nStatus: %s (exit %d)\nIntegration completed: %t\nConflicts: %d observed, %d resolved by the model, %d unconfirmed\n",
		color.Text(termstyle.Heading, "Audit ID:"), review.SafeText(s.ExecutionID), review.SafeText(s.Operation.Type),
		color.Text(statusStyle(s.Outcome.Status), review.SafeText(s.Outcome.Status)),
		s.Outcome.ExitCode, s.Outcome.IntegrationCompleted,
		s.Conflicts.Encountered, s.Conflicts.ResolvedByLLM, s.Conflicts.Unresolved)
	advice := terminal.GitAdvice(s.Outcome.Failure)
	if advice == "" {
		advice = terminal.ModelAdvice(s.Outcome.Failure)
	}
	if err == nil && advice != "" {
		_, err = fmt.Fprintln(out, advice)
	}
	if v := s.Validation; err == nil && v.Executions > 0 {
		_, err = fmt.Fprintf(out, "Proposal checks: %d started, %d passed, %d failed, %d timed out, %d interrupted\n",
			v.Executions, v.Passed, v.Failed, v.TimedOut, v.Interrupted)
	}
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
