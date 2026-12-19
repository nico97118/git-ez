// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package review

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

// PromptAnalysis handles the decision that precedes proposal generation.
func PromptAnalysis(ctx context.Context, in promptInput, out io.Writer, analysis *resolver.Analysis, advice string, color termstyle.Color, display func(string) string) (action, guidance string, err error) {
	menu := "[Enter] Generate proposal  [g] Guide  [q] Stop assistance"
	choices := []choice{{"", "Generate proposal"}, {"g", "Provide guidance"}, {"q", "Stop assistance"}}
	selected, title := "", "Choice:"
	if _, rich := in.(richInput); rich {
		title = "Next step"
	}
	switch {
	case analysis == nil:
		choices = []choice{{"r", "Retry analysis"}, {"p", "Generate without analysis"}, {"q", "Stop assistance"}}
		selected = "r"
		menu = "[r] Retry analysis\n[p] Generate without analysis\n[q] Stop assistance"
		if advice == "" {
			advice = "See the local audit for details."
		}
		if _, err = fmt.Fprintf(out, "\n%s\n%s\n", color.Text(termstyle.Failure, "Conflict analysis failed."), advice); err != nil {
			return "", "", err
		}
	default:
		if _, err = fmt.Fprintf(out, "\n%s\n%s\n%s\n", color.Text(termstyle.Heading, "Model analysis"), display(analysis.Summary), display(analysis.Intent)); err != nil {
			return "", "", err
		}
		if strings.TrimSpace(analysis.Strategy) != "" {
			if _, err = fmt.Fprintf(out, "\n%s\n%s\n", color.Text(termstyle.Heading, "Proposed strategy"), display(analysis.Strategy)); err != nil {
				return "", "", err
			}
		}
		if analysis.Uncertainties != "" {
			if _, err = fmt.Fprintf(out, "\n%s\n%s\n", color.Text(termstyle.Warning, "Uncertainty"), display(analysis.Uncertainties)); err != nil {
				return "", "", err
			}
		}
		if analysis.Arbitration != nil {
			return string(AnalysisArbitrate), "", nil
		}
		if _, err = fmt.Fprintln(out, "\nYou will review the files before staging."); err != nil {
			return "", "", err
		}
	}
	for {
		answer, readErr := in.choose(ctx, out, title, "\n"+menu+"\n", choices, selected)
		if readErr != nil {
			return "", "", readErr
		}
		switch strings.ToLower(answer) {
		case "q", "quit":
			return string(AnalysisStop), "", nil
		case "":
			if analysis != nil {
				return string(AnalysisProceed), "", nil
			}
		case "p":
			if analysis == nil {
				return string(AnalysisSkip), "", nil
			}
		case "r":
			if analysis == nil {
				return string(AnalysisRetry), "", nil
			}
		case "g":
			if analysis != nil {
				guidance, err = in.prompt(ctx, out, "Guidance for this conflict set (empty to return):")
				if err != nil {
					return "", "", err
				}
				if guidance != "" {
					return string(AnalysisGuide), guidance, nil
				}
				continue
			}
		}
		if _, err = fmt.Fprintln(out, "Choose one of the displayed actions."); err != nil {
			return "", "", err
		}
	}
}
