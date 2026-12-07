// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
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

// contextWallNoBodyStatuses are the statuses under which a rejection with an
// empty error body is treated as a context-length rejection: gateways
// commonly drop the body of an oversized request, and compression is the
// only local remedy.
var contextWallNoBodyStatuses = map[int]bool{400: true, 413: true}

// contextWallExclusions are wordings that resemble context rejections but
// name other failures compression cannot fix: throttles and output caps.
// They take precedence over contextWallPatterns.
var contextWallExclusions = []string{
	"rate limit",                   // throttles mislabeled with a 400 status
	"too many tokens, please wait", // Bedrock throttle phrasing
	"max_tokens must be less than", // Cohere output cap, not a context wall
}

// contextWallPatterns are case-insensitive wordings providers use for a
// context-length rejection, tested against the error message and code.
var contextWallPatterns = []string{
	"maximum context length",  // vLLM, transformers, OpenAI
	"context_length_exceeded", // vLLM, OpenAI-style error code
	"maximum context",
	"maximum number of tokens",
	"prompt is too long", // OpenAI, Anthropic
	"prompt too long",    // Z.ai
	"too many tokens",
	"too long",
	"context window",          // LiteLLM, Cloudflare Workers AI, model_context_window_exceeded
	"context length exceeded", // Ollama
	"exceeds the context",
	"context limit",          // "input tokens exceeds the model's context limit"
	"configured input limit", // request-size rejections
	"input token count",      // "input token count 50000 exceeds the maximum"
	"number of input tokens", // Amazon Bedrock
	"max tokens allowed",     // "tokens in request more than max tokens allowed"
	"maximum prompt length",
	"reduce the length of the messages",
	"maximum input length", // DeepInfra
	"maximum allowed input length",
	"longer than the model", // Novita
	"exceeds the limit of",
	"available context size",
	"greater than the context length",
	"max_new_tokens", // Hugging Face Text Generation Inference
	"token limit",    // "exceeded model token limit", "token limit exceeded"
	"context length is only",
	"exceeds max length", // Z.ai
	"超长",                 // Z.ai (Prompt 超长)
	"configured context size",
	"range of input length",
	"request_too_large",
	"request entity too large", // nginx-style 413
	"payload too large",
	"request too large",
}

// classifyContextRejection inspects a non-2xx provider response for a
// context-length rejection. It reads the provider error envelope (JSON
// {"error": {...}} or {"error": "..."}, or plain text) and returns the
// rejection when both the status and the provider wording indicate one.
// Excluded wordings (throttles, output caps) never classify. A 400/413 with
// an empty body classifies on status alone.
// Nil means the failure is not a context wall and needs no recovery.
func classifyContextRejection(status int, body []byte) *contextWallRejection {
	if !contextWallStatuses[status] {
		return nil
	}
	if len(bytes.TrimSpace(body)) == 0 {
		if contextWallNoBodyStatuses[status] {
			return &contextWallRejection{status: status, message: fmt.Sprintf("HTTP %d with an empty error body", status)}
		}
		return nil
	}
	message, code := contextWallEnvelope(body)
	probe := strings.ToLower(message + " " + code)
	for _, exclusion := range contextWallExclusions {
		if strings.Contains(probe, exclusion) {
			return nil
		}
	}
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
