// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package agent

import (
	"bytes"
	"encoding/json"
	"strings"
)

// maxContextWallProbeBytes bounds how much of a non-2xx provider body the
// transport inspects for context-rejection classification before replacing it
// with the generic scrubbed error.
const maxContextWallProbeBytes = 64 << 10

// contextWallDetailRunes bounds the provider wording retained for local-only
// diagnostics and user advice.
const contextWallDetailRunes = 256

// maxContextWallAttempts bounds reactive recoveries after a provider rejects a
// request as too long. Each recovery lowers Genkit's compression threshold and
// resends the conversation from its last turn seam.
const maxContextWallAttempts = 2

// contextWallRejection records that a provider refused a request because the
// conversation exceeded the provider's usable context. The message is a
// bounded, local-only snippet of the provider's own error text.
type contextWallRejection struct {
	status  int
	message string
}

// contextWallRecoveryNote tells the resumed model which local state did not
// survive the restart: Genkit's file freshness cache lives per generate call,
// so files read before the wall must be re-read before overwriting or editing.
const contextWallRecoveryNote = "The previous request was rejected by the provider as too long; the conversation was compressed and resumed. File freshness state did not survive the restart: re-read any file with read_file before overwriting or editing it."

// contextWallStatuses are the HTTP statuses under which a provider reports a
// request that is too long for its context.
var contextWallStatuses = map[int]bool{400: true, 413: true, 422: true}

// contextWallPatterns are case-insensitive wordings providers use for a
// context-length rejection, tested against the error message and code.
var contextWallPatterns = []string{
	"maximum context length",  // vLLM, transformers
	"context_length_exceeded", // vLLM, OpenAI-style error code
	"maximum context",
	"maximum number of tokens",
	"prompt is too long", // OpenAI, Anthropic
	"prompt too long",
	"too many tokens",
	"too long",
	"context window",
	"context length exceeded",
	"exceeds the context",
}

// classifyContextRejection inspects a non-2xx provider response for a
// context-length rejection. It reads the provider error envelope (JSON
// {"error": {...}} or {"error": "..."}, or plain text) and returns the
// rejection when both the status and the provider wording indicate one.
// Nil means the failure is not a context wall and needs no recovery.
func classifyContextRejection(status int, body []byte) *contextWallRejection {
	if !contextWallStatuses[status] {
		return nil
	}
	message, code := contextWallEnvelope(body)
	probe := strings.ToLower(message + " " + code)
	for _, pattern := range contextWallPatterns {
		if strings.Contains(probe, pattern) {
			return &contextWallRejection{status: status, message: contextWallDetail(message)}
		}
	}
	return nil
}

// contextWallEnvelope extracts the provider error message and code from a
// JSON or plain-text error body.
func contextWallEnvelope(body []byte) (message, code string) {
	trimmed := bytes.TrimSpace(body)
	var envelope struct {
		Error any `json:"error"`
	}
	if e := json.Unmarshal(trimmed, &envelope); e == nil && envelope.Error != nil {
		switch err := envelope.Error.(type) {
		case map[string]any:
			message = contextWallString(err["message"])
			if message == "" {
				message = contextWallString(err["msg"])
			}
			code = contextWallString(err["code"])
		case string:
			message = err
		}
		return message, code
	}
	return string(trimmed), ""
}

func contextWallString(v any) string {
	s, _ := v.(string)
	return s
}

// contextWallDetail reduces a provider message to a bounded single-line
// snippet safe for local diagnostics.
func contextWallDetail(message string) string {
	message = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case r < 0x20 || r == 0x7f:
			return -1
		}
		return r
	}, message)
	message = strings.Join(strings.Fields(message), " ")
	if runes := []rune(message); len(runes) > contextWallDetailRunes {
		return string(runes[:contextWallDetailRunes]) + "…"
	}
	return message
}
