// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package resolver

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

type ArbitrationKind string

const (
	ConflictingIntents ArbitrationKind = "conflicting_intents"
	UndeterminedIntent ArbitrationKind = "undetermined_intent"
)

type ArbitrationRequest struct {
	Kind         ArbitrationKind     `json:"kind" jsonschema:"enum=conflicting_intents,enum=undetermined_intent" jsonschema_description:"Use conflicting_intents when branch intentions cannot coexist, or undetermined_intent when the available evidence cannot establish the intended behavior."`
	OursIntent   string              `json:"ours_intent"`
	TheirsIntent string              `json:"theirs_intent"`
	Reason       string              `json:"reason"`
	Question     string              `json:"question"`
	Options      []ArbitrationOption `json:"options,omitempty"`
}

type ArbitrationOption struct {
	Label       string `json:"label"`
	Instruction string `json:"instruction"`
	Consequence string `json:"consequence"`
}

func (r ArbitrationRequest) Validate() error {
	if r.Kind != ConflictingIntents && r.Kind != UndeterminedIntent {
		return fmt.Errorf("Invalid arbitration kind: expected %q or %q", ConflictingIntents, UndeterminedIntent)
	}
	if len(r.Options) > 8 {
		return fmt.Errorf("Too many arbitration options")
	}
	fields := []string{r.OursIntent, r.TheirsIntent, r.Reason, r.Question}
	for _, option := range r.Options {
		fields = append(fields, option.Label, option.Instruction, option.Consequence)
	}
	for _, field := range fields {
		if len(field) > 4096 || !utf8.ValidString(field) || strings.TrimSpace(field) == "" {
			return fmt.Errorf("Invalid arbitration text")
		}
	}
	return nil
}

// ArbitrationResponse records the instruction explicitly selected or entered by the user.
type ArbitrationResponse struct {
	Instruction string `json:"terminal_user_instruction"`
}

// ArbitrationDecision identifies the question and its user-supplied answer.
type ArbitrationDecision struct {
	Question string `json:"model_question"`
	ArbitrationResponse
}

// ArbitrationHandler returns a terminal decision if the caller can continue
// executing tools. Otherwise it reports a terminal stop for the request.
type ArbitrationHandler func(ctx context.Context, request ArbitrationRequest, canContinue bool) (ArbitrationResponse, error)
