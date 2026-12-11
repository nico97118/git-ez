// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package review

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func PromptArbitration(ctx context.Context, in promptInput, out io.Writer, request resolver.ArbitrationRequest, display func(string) string) (resolver.ArbitrationResponse, error) {
	color := termstyle.For(out)
	heading := color.Text(termstyle.Warning, "Human arbitration required")
	_, rich := in.(richInput)
	title := "Arbitration choice:"
	if rich {
		title = display(request.Question)
		if _, err := fmt.Fprintf(out, "\n%s\n\n  %s  %s\n  %s  %s\n\n%s\n",
			heading, color.Text(termstyle.Heading, "Ours"), display(request.OursIntent),
			color.Text(termstyle.Heading, "Theirs"), display(request.TheirsIntent),
			display(request.Reason)); err != nil {
			return resolver.ArbitrationResponse{}, err
		}
	} else if _, err := fmt.Fprintf(out, "\n%s\n  Ours: %s\n  Theirs: %s\n  Dilemma: %s\n  Decision required: %s\n\n",
		heading, display(request.OursIntent), display(request.TheirsIntent), display(request.Reason), display(request.Question)); err != nil {
		return resolver.ArbitrationResponse{}, err
	}
	choices := make([]choice, 0, len(request.Options)+2)
	for i, option := range request.Options {
		label := display(option.Label)
		consequence := display(option.Consequence)
		if rich {
			label += "\n  " + consequence
		} else if _, err := fmt.Fprintf(out, "[%d] %s\n    %s\n", i+1, label, consequence); err != nil {
			return resolver.ArbitrationResponse{}, err
		}
		choices = append(choices, choice{strconv.Itoa(i + 1), label})
	}
	menu := "[g] Enter an instruction\n[q] Stop assistance\n"
	choices = append(choices, choice{"g", "Enter an instruction"}, choice{"q", "Stop assistance"})
	for {
		answer, err := in.choose(ctx, out, title, menu, choices, "q")
		menu = ""
		if err != nil || answer == "q" {
			return resolver.ArbitrationResponse{}, err
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(request.Options) {
			return resolver.ArbitrationResponse{Instruction: request.Options[n-1].Instruction}, nil
		}
		if answer == "g" {
			instruction, err := in.prompt(ctx, out, "Instruction (empty to return):")
			if err != nil {
				return resolver.ArbitrationResponse{}, err
			}
			if instruction == "" {
				continue
			}
			if len(instruction) <= 4096 && utf8.ValidString(instruction) {
				return resolver.ArbitrationResponse{Instruction: instruction}, nil
			}
		}
		if _, err := fmt.Fprintln(out, "Choose a listed option or enter a valid instruction."); err != nil {
			return resolver.ArbitrationResponse{}, err
		}
	}
}
