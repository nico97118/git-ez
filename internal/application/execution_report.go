// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package application

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nico97118/git-ez-go/internal/audit"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
	"github.com/nico97118/git-ez-go/internal/validation"
)

type reportData struct {
	result engine.Result
	secret string
}

func (a Application) Execute(ctx context.Context, q cli.Request, streams cli.Streams) (int, error) {
	if q.Command == "audit" || q.Command == "probe" {
		return a.execute(ctx, q, streams, nil)
	}
	handoff := q.RunIDFile
	if handoff != "" {
		path, err := filepath.Abs(handoff)
		if err != nil {
			return 2, failure.Wrap(failure.Precondition, "Cannot resolve --run-id-file", err)
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return 2, failure.New(failure.Precondition, "--run-id-file requires a new file path")
		}
		handoff = path
	}
	ctx, metrics := journal.WithExecution(ctx, a.Version)
	metrics.Summary.Operation = journal.OperationSummary{Type: q.Command, Continuation: q.Continue, Interactive: q.Interactive}
	data := reportData{result: engine.Result{FinalValidation: validation.Initial(q.Check != "")}}
	code, err := a.execute(ctx, q, streams, &data)
	exitCode := cli.ExecutionExitCode(q, code, err)

	id, publishErr := saveExecution(ctx, q, data, metrics, exitCode, err, streams.Err)
	if publishErr != nil {
		fmt.Fprintln(streams.Err, "git-ez: Warning: could not publish the execution report ("+review.SafeText(publishErr.Error())+").")
		if data.result.Directory != "" {
			report := terminal.New(streams.Err, terminal.Default, data.secret)
			report.Diagnostic("  Audit: %s", data.result.Directory)
		}
		return code, err
	}
	if handoff != "" {
		if handoffErr := writeRunID(handoff, id); handoffErr != nil {
			fmt.Fprintln(streams.Err, "git-ez: Warning: could not write --run-id-file ("+review.SafeText(handoffErr.Error())+").")
		}
	}
	if exitCode != 0 || (!q.Quiet && data.result.ResolverCalls > 0) {
		report := terminal.New(streams.Err, terminal.Default, data.secret)
		args := []string{"git", "ez", "audit", id, "show"}
		if q.Repo != "." {
			repo := q.Repo
			if data.secret != "" {
				repo = strings.ReplaceAll(repo, data.secret, "<redacted>")
			}
			args = append(args, "--repo", repo)
		}
		report.Highlight(termstyle.Heading, "git-ez: View audit: %s", terminal.Command(args))
	}
	return code, err
}

func saveExecution(parent context.Context, q cli.Request, data reportData, metrics *journal.Execution, code int, operationErr error, warnings io.Writer) (string, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 2*time.Second)
	defer cancel()
	g, err := git.New(q.Repo)
	if err != nil {
		return "", err
	}
	g, err = g.Root(ctx)
	if err != nil {
		return "", err
	}
	gitdir, err := g.GitDir(ctx)
	if err != nil {
		return "", err
	}
	result := data.result
	id := journal.ID()
	report := journal.ExecutionReport{
		SchemaVersion: 1, Worktree: g.Dir,
		FinalValidation:   result.FinalValidation,
		ActiveIntegration: result.ActiveIntegration, UnmergedPaths: result.UnmergedPaths,
	}
	if result.Directory != "" {
		id = filepath.Base(result.Directory)
		path := filepath.Join(result.Directory, "run.json")
		report.AuditPath = &path
	}
	if result.ResultOID != "" {
		report.ResultOID = &result.ResultOID
	}
	// A journaled execution has already closed its timing and counters under
	// the checkout lock. Only preflight and native-only exits may lack a summary.
	if metrics.Summary.ExecutionID == "" {
		metrics.Finalize(id, result.Integrated, code, operationErr)
	}
	report.Summary = metrics.Summary
	if report.AuditPath == nil {
		id = report.Summary.ExecutionID
	}
	if data.secret != "" {
		redact := func(value string) string { return strings.ReplaceAll(value, data.secret, "<redacted>") }
		report.Summary.Model.ConfiguredModel = redact(report.Summary.Model.ConfiguredModel)
		report.Summary.LLM.Models = append([]string{}, report.Summary.LLM.Models...)
		for i, model := range report.Summary.LLM.Models {
			report.Summary.LLM.Models[i] = redact(model)
		}
	}
	if parent.Err() == nil && report.AuditPath != nil && !failure.IsKind(operationErr, failure.Cleanup) {
		archiveCtx, stop := context.WithTimeout(parent, 30*time.Second)
		defer stop()
		err = audit.Publish(archiveCtx, gitdir, report, warnings)
	} else {
		err = journal.PublishExecutionReport(gitdir, report)
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func writeRunID(path, id string) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".git-ez-run-id-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(id + "\n")
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	// Publish the complete file without replacing an existing handoff.
	return os.Link(file.Name(), path)
}
