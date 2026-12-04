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
func PromptAnalysis(ctx context.Context, in *Input, out io.Writer, analysis *resolver.Analysis, color termstyle.Color, display func(string) string) (action, guidance string, err error) {
	menu := "[Enter] Proceed with proposed strategy\n[g] Provide guidance\n[q] Stop assistance"
	switch {
	case analysis == nil:
		menu = "[r] Retry analysis\n[p] Generate without analysis\n[q] Stop assistance"
		if _, err = fmt.Fprintln(out, "\n"+color.Text(termstyle.Failure, "Conflict analysis failed.")+" See the local audit for details."); err != nil {
			return "", "", err
		}
	default:
		if _, err = fmt.Fprintf(out, "\n%s\n\n%s\n%s\n%s\n\n%s\n%s\n", color.Text(termstyle.Heading, "Conflict analysis (model-reported)"), color.Text(termstyle.Heading, "Context"), display(analysis.Summary), display(analysis.Intent), color.Text(termstyle.Heading, "Proposed strategy"), display(analysis.Strategy)); err != nil {
			return "", "", err
		}
		if analysis.Uncertainties != "" {
			if _, err = fmt.Fprintf(out, "\n%s\n%s\n", color.Text(termstyle.Warning, "Uncertainty"), display(analysis.Uncertainties)); err != nil {
				return "", "", err
			}
		}
		if analysis.BlockingQuestion != "" {
			if _, err = fmt.Fprintf(out, "\n%s\n%s\n", color.Text(termstyle.Warning, "Decision needed"), display(analysis.BlockingQuestion)); err != nil {
				return "", "", err
			}
			menu = "[g] Provide guidance\n[p] Let the model choose\n[q] Stop assistance"
		}
	}
	for {
		if _, err = fmt.Fprintln(out, "\nHow should git-ez proceed?\n"+menu+"\nChoice:"); err != nil {
			return "", "", err
		}
		answer, readErr := in.Line(ctx)
		if readErr != nil {
			return "", "", readErr
		}
		switch strings.ToLower(answer) {
		case "q", "quit":
			return "quit", "", nil
		case "":
			if analysis != nil && analysis.BlockingQuestion == "" {
				return "proceed", "", nil
			}
		case "p":
			if analysis == nil {
				return "skip", "", nil
			}
			if analysis.BlockingQuestion != "" {
				return "assume", "", nil
			}
		case "r":
			if analysis == nil {
				return "retry", "", nil
			}
		case "g":
			if analysis != nil {
				if _, err = fmt.Fprint(out, "Guidance for this conflict set (empty to return): "); err != nil {
					return "", "", err
				}
				guidance, err = in.Line(ctx)
				if err != nil {
					return "", "", err
				}
				if guidance != "" {
					return "guidance", guidance, nil
				}
				continue
			}
		}
		if _, err = fmt.Fprintln(out, "Choose one of the displayed actions."); err != nil {
			return "", "", err
		}
	}
}
