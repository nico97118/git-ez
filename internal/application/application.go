// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package application connects the CLI to the native engine, provider adapter
// and offline audit consultation.
package application

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nico97118/git-ez-go/internal/agent"
	"github.com/nico97118/git-ez-go/internal/audit"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/pager"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

type Application struct {
	Resolver resolver.Resolver
	Version  string
}

func displayAuditText(ctx context.Context, g git.Client, q cli.Request, streams cli.Streams) (int, error) {
	return displayReport(ctx, g, streams, func(report io.Writer) error {
		var err error
		inspect := q.AuditCommand == "inspect"
		if q.AuditCommand == "conflicts" {
			err = audit.Conflicts(ctx, g, q.RunID, q.AuditPath, q.Conflict, q.View, false, report, streams.Out)
		} else if q.AuditPath != nil && filepath.Ext(*q.AuditPath) == ".audit" {
			err = audit.ShowArchive(ctx, *q.AuditPath, false, inspect, report, streams.Out)
		} else {
			handled := false
			if q.AuditCommand == "show" || inspect {
				handled, err = audit.ShowExecution(ctx, g, q.RunID, q.AuditPath, false, inspect, report, streams.Out)
			}
			if err == nil && !handled {
				err = audit.ConsultTo(ctx, g, q.AuditCommand, q.RunID, q.AuditPath, inspect, streams.Err, report, streams.Out)
			}
		}
		return err
	})
}
func displayReport(ctx context.Context, g git.Client, streams cli.Streams, render func(io.Writer) error) (int, error) {
	report, err := os.CreateTemp("", "git-ez-audit-report-")
	if err != nil {
		return 1, err
	}
	defer os.Remove(report.Name())
	defer report.Close()
	if err = render(report); err != nil {
		return 2, failure.Wrap(failure.Precondition, "Cannot consult audit: "+err.Error(), err)
	}
	if _, err = report.Seek(0, io.SeekStart); err != nil {
		return 1, err
	}
	if err = pager.DisplayReader(ctx, g, report, streams.Out, streams.Err); err != nil {
		return failure.ExitCode(err), err
	}
	return 0, nil
}

func browseConflicts(ctx context.Context, g git.Client, q cli.Request, streams cli.Streams) (bool, error) {
	return audit.BrowseConflicts(ctx, g, q.RunID, q.AuditPath, streams.In, streams.Err, streams.Out, func(render func(io.Writer) error) error {
		_, err := displayReport(ctx, g, streams, render)
		return err
	})
}

func (a Application) Execute(ctx context.Context, q cli.Request, streams cli.Streams) (int, error) {
	g := git.Client{Dir: "."}
	switch q.Command {
	case "setup":
		return runSetup(ctx, g, q, streams)
	case "probe":
		return runProbe(ctx, g, q, streams)
	case "audit":
		if q.AuditPath == nil {
			root, err := g.Root(ctx)
			if err != nil {
				return 2, err
			}
			g = root
		}
		return runAudit(ctx, g, q, streams)
	}

	// Discover the worktree before loading model settings or starting a report.
	en, err := engine.New(ctx, g, config.Defaults(), a.Resolver)
	if err != nil {
		return 2, err
	}
	if err := q.ReadMessageFile(); err != nil {
		return 2, err
	}
	return a.executeWithReport(ctx, en, q, streams)
}

func runAudit(ctx context.Context, g git.Client, q cli.Request, streams cli.Streams) (int, error) {
	if q.AuditCommand == "list" && q.Format == "json" {
		if err := audit.ListJSON(ctx, g, streams.Err, streams.Out); err != nil {
			return 2, failure.Wrap(failure.Precondition, "Cannot list audits", err)
		}
		return 0, nil
	}
	if q.RunID != nil && len(*q.RunID) < 32 {
		dir, err := g.GitDir(ctx)
		if err != nil {
			return 2, err
		}
		id, err := audit.ResolvePrefix(ctx, dir, *q.RunID)
		if err != nil {
			return 2, err
		}
		q.RunID = &id
	}
	interactive := termstyle.IsTTY(streams.Out) && review.RichAvailable(q.UI, streams.In, streams.Err)
	if q.AuditCommand == "conflicts" {
		if interactive && q.Format != "json" && q.Conflict == "" {
			_, err := browseConflicts(ctx, g, q, streams)
			if err != nil {
				return failure.ExitCode(err), err
			}
			return 0, nil
		}
		if q.Format != "json" {
			return displayAuditText(ctx, g, q, streams)
		}
		if err := audit.Conflicts(ctx, g, q.RunID, q.AuditPath, q.Conflict, q.View, true, streams.Out, streams.Out); err != nil {
			return 2, failure.Wrap(failure.Precondition, "Cannot consult conflicts: "+err.Error(), err)
		}
		return 0, nil
	}
	if q.AuditPath != nil && filepath.Ext(*q.AuditPath) == ".audit" {
		if q.Format != "json" {
			return displayAuditText(ctx, g, q, streams)
		}
		if err := audit.ShowArchive(ctx, *q.AuditPath, true, false, streams.Out, streams.Out); err != nil {
			return 2, failure.Wrap(failure.Precondition, "Cannot read audit archive: "+err.Error(), err)
		}
		return 0, nil
	}
	if q.AuditCommand == "export" {
		path, err := audit.Export(ctx, g, q.RunID, q.AuditOutput)
		if err != nil {
			return 2, failure.Wrap(failure.Precondition, "Cannot export audit: "+err.Error(), err)
		}
		if _, err := fmt.Fprintln(streams.Out, path); err != nil {
			return 1, err
		}
		return 0, nil
	}
	if q.AuditCommand == "" && interactive {
		err := audit.Browse(ctx, g, streams.In, streams.Err, func(id, action string) (bool, error) {
			selected := q
			selected.AuditCommand, selected.RunID = "show", &id
			if action == "conflicts" {
				return browseConflicts(ctx, g, selected, streams)
			}
			if action == "inspect" {
				selected.AuditCommand = "inspect"
			}
			_, err := displayAuditText(ctx, g, selected, streams)
			return false, err
		})
		if err != nil {
			return failure.ExitCode(err), err
		}
		return 0, nil
	}
	if q.AuditCommand == "" {
		q.AuditCommand = "show"
	}
	if q.Format == "json" {
		_, err := audit.ShowExecution(ctx, g, q.RunID, q.AuditPath, true, false, streams.Out, streams.Out)
		if err != nil {
			return 2, failure.Wrap(failure.Precondition, "Cannot consult audit: "+err.Error(), err)
		}
		return 0, nil
	}
	return displayAuditText(ctx, g, q, streams)
}

func runProbe(ctx context.Context, g git.Client, q cli.Request, streams cli.Streams) (int, error) {
	c, err := config.Load(ctx, g)
	if err != nil {
		return 2, err
	}
	origin, err := agent.CheckProviderSettings(c)
	if err != nil {
		return 2, err
	}
	if q.Offline {
		return offlineProbe(c, origin, q.Format, streams.Out)
	}
	return liveProbe(ctx, c, q.Format, streams)
}

func liveProbe(ctx context.Context, c config.Config, format string, streams cli.Streams) (int, error) {
	body, problem := agent.Probe(ctx, c)
	if len(body) == 0 {
		return 2, failure.New(failure.Precondition, "Cannot encode provider probe report")
	}
	if format != "json" {
		readable, err := probeText(body, termstyle.For(streams.Out), terminal.ModelAdvice(problem))
		if err != nil {
			return 2, failure.Wrap(failure.Precondition, "Cannot render provider probe report", err)
		}
		body = []byte(readable)
	}
	if _, err := fmt.Fprintln(streams.Out, string(body)); err != nil {
		return 2, failure.Wrap(failure.Precondition, "Cannot write provider probe report", err)
	}
	if problem != nil {
		return 1, nil
	}
	return 0, nil
}

func runOperation(ctx context.Context, en *engine.Engine, q cli.Request, streams cli.Streams, execution *reportData) (int, error) {
	if !q.Continue && q.Command != "resolve" {
		c, err := config.Load(ctx, en.Git)
		if err != nil {
			return 2, fmt.Errorf("Git operation did not start. %w", err)
		}
		en.Config = c
	}
	c := en.Config
	level := terminal.Default
	if q.Quiet {
		level = terminal.Quiet
	} else if q.Verbose {
		level = terminal.Verbose
	}
	report := terminal.New(streams.Err, level, c.ResolvedAPIKey(nil))
	defer report.Stop()
	en.OnConfig = func(effective config.Config) { c = effective }
	en.NewResolver = func(effective config.Config) resolver.Resolver {
		adapter := agent.New(effective)
		adapter.Report = report
		return adapter
	}
	en.Report = report
	en.In = streams.In
	en.Out = streams.Out
	en.Err = streams.Err
	target := ""
	if q.Target != nil {
		target = *q.Target
	}
	var validation []string
	if q.Check != "" {
		validation = []string{"/bin/sh", "-c", q.Check}
	}
	r, e := en.Run(ctx, engine.Request{Operation: q.Command, Target: target, Onto: q.Onto, Rebase: q.Rebase, Commit: q.Commit, MergeFF: q.MergeFF, RecordConflict: q.RecordConflict, Rerere: q.RerereAutoupdate, Validation: validation, Continue: q.Continue, Interactive: q.Interactive, UI: q.UI, Quiet: q.Quiet})
	execution.result = r
	execution.secret = c.ResolvedAPIKey(nil)
	report.Stop()
	operationSummary(ctx, en.Git, c, q, r, e, report, streams.Err)

	if e != nil {
		if advice := terminal.GitAdvice(journal.Classify(e)); advice != "" {
			e = fmt.Errorf("%w. %s", e, advice)
		}
		return failure.ExitCode(e), e
	}
	if r.NativeStatus != nil {
		return *r.NativeStatus, nil
	}
	return 0, nil
}
