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

func PromptArbitration(ctx context.Context, in *Input, out io.Writer, request resolver.ArbitrationRequest, display func(string) string) (resolver.ArbitrationResponse, error) {
	heading := termstyle.For(out).Text(termstyle.Warning, "Human arbitration required")
	if _, err := fmt.Fprintf(out, "\n%s\n  Ours: %s\n  Theirs: %s\n  Dilemma: %s\n  Decision required: %s\n\n",
		heading, display(request.OursIntent), display(request.TheirsIntent), display(request.Reason), display(request.Question)); err != nil {
		return resolver.ArbitrationResponse{}, err
	}
	for i, option := range request.Options {
		if _, err := fmt.Fprintf(out, "[%d] %s\n    %s\n", i+1, display(option.Label), display(option.Consequence)); err != nil {
			return resolver.ArbitrationResponse{}, err
		}
	}
	if _, err := fmt.Fprintln(out, "[g] Enter an instruction\n[q] Stop assistance"); err != nil {
		return resolver.ArbitrationResponse{}, err
	}
	for {
		answer, err := in.prompt(ctx, out, "Arbitration choice:")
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
