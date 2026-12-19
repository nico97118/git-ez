// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package review

import (
	"context"
	"errors"
	"io"

	"github.com/nico97118/git-ez-go/internal/options"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

type AnalysisDecision string

const (
	AnalysisProceed   AnalysisDecision = "proceed"
	AnalysisGuide     AnalysisDecision = "guidance"
	AnalysisArbitrate AnalysisDecision = "arbitrate"
	AnalysisRetry     AnalysisDecision = "retry"
	AnalysisSkip      AnalysisDecision = "skip"
	AnalysisStop      AnalysisDecision = "quit"
)

type ProposalDecision string

const (
	ProposalAccept ProposalDecision = "accept"
	ProposalEdit   ProposalDecision = "edit"
	ProposalRevise ProposalDecision = "revise"
	ProposalStop   ProposalDecision = "stop"
)

// Interaction presents decisions while the engine owns their effects.
type Interaction interface {
	NeedsFileDiffs() bool
	ReviewAnalysis(context.Context, io.Writer, *resolver.Analysis, string, func(string) string) (AnalysisDecision, string, error)
	RequestArbitration(context.Context, io.Writer, resolver.ArbitrationRequest, func(string) string) (resolver.ArbitrationResponse, error)
	ReviewProposal(context.Context, io.Writer, Proposal) (ProposalDecision, string, error)
}

type interaction struct {
	input     promptInput
	operation string
}

type choice struct {
	key, label string
}

type promptInput interface {
	choose(context.Context, io.Writer, string, string, []choice, string) (string, error)
	prompt(context.Context, io.Writer, string) (string, error)
	pauseAfterLogs(context.Context, io.Writer) error
}

var errPromptAborted = errors.New("terminal prompt aborted")

// NewInteraction selects one input implementation for the entire session.
// Choose the fallback before reading input so an interrupted form is never replayed.
func NewInteraction(operation string, mode options.UIMode, in io.Reader, out io.Writer) Interaction {
	if RichAvailable(mode, in, out) {
		return interaction{operation: operation, input: richInput{in: in}}
	}
	return interaction{operation: operation, input: NewInput(in)}
}

// RichAvailable reports whether the requested UI can use interactive terminal forms.
func RichAvailable(mode options.UIMode, in io.Reader, out io.Writer) bool {
	return (mode == options.UIAuto || mode == options.UIRich) && termstyle.IsTTY(in) && termstyle.Capable(out)
}

func (i interaction) ReviewAnalysis(ctx context.Context, out io.Writer, analysis *resolver.Analysis, advice string, display func(string) string) (AnalysisDecision, string, error) {
	action, guidance, err := PromptAnalysis(ctx, i.input, out, analysis, advice, termstyle.For(out), display)
	if errors.Is(err, errPromptAborted) {
		return AnalysisStop, "", nil
	}
	return AnalysisDecision(action), guidance, err
}

func (i interaction) RequestArbitration(ctx context.Context, out io.Writer, request resolver.ArbitrationRequest, display func(string) string) (resolver.ArbitrationResponse, error) {
	response, err := PromptArbitration(ctx, i.input, out, i.operation, request, display)
	if errors.Is(err, errPromptAborted) {
		return resolver.ArbitrationResponse{}, nil
	}
	return response, err
}

func (i interaction) ReviewProposal(ctx context.Context, out io.Writer, proposal Proposal) (ProposalDecision, string, error) {
	proposal.Color = termstyle.For(out)
	var action, feedback string
	var err error
	if input, rich := i.input.(richInput); rich && proposal.Inspect != nil {
		action, feedback, err = input.reviewProposal(ctx, out, proposal)
	} else {
		action, feedback, err = Prompt(ctx, i.input, out, proposal)
	}
	if errors.Is(err, errPromptAborted) {
		return ProposalStop, "", nil
	}
	return ProposalDecision(action), feedback, err
}

func (i interaction) NeedsFileDiffs() bool {
	_, rich := i.input.(richInput)
	return rich
}
