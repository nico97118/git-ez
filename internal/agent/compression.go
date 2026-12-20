// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"fmt"
	"sync/atomic"

	"github.com/firebase/genkit/go/ai"
	mx "github.com/firebase/genkit/go/plugins/middleware/exp"
	"github.com/nico97118/git-ez-go/internal/journal"
)

// Provider callbacks publish observations during Generate. Only the generation
// loop changes the trigger and retry count, between calls to Generate.
type contextRecovery struct {
	window, trigger, wallAttempts int
	rejection                     atomic.Pointer[contextWallRejection]
	lastInput                     atomic.Int64
}

func newContextRecovery(window, output int) contextRecovery {
	return contextRecovery{window: window, trigger: window - output}
}

func (s *contextRecovery) compression(ref ai.ModelRef) *mx.ContextCompression {
	return &mx.ContextCompression{
		MaxInputTokens: s.trigger,
		Summarize:      &mx.CompressionSummarizer{Model: ref},
		ReplaceHistory: true,
	}
}

// Consume each rejection once. A zero trigger would reset Genkit's limit.
func (s *contextRecovery) next(hasHistory bool) (*contextWallRejection, bool) {
	wall := s.rejection.Swap(nil)
	if wall == nil || !hasHistory || s.wallAttempts >= maxContextWallAttempts {
		return wall, false
	}
	limit := s.trigger
	if last := int(s.lastInput.Load()); last > 0 {
		limit = min(limit, last)
	}
	if limit < 2 {
		return wall, false
	}
	s.trigger = limit / 2
	s.wallAttempts++
	return wall, true
}

// The recovery heuristic also covers empty 400/413 responses from gateways.
// Keep the original error detail in local audit events only.
func (s *contextRecovery) contextWallFailure(wall *contextWallRejection) error {
	message := fmt.Sprintf("Request rejected (HTTP %d). Check the request size and the model's context limit against ez.modelContextTokens (%d).", wall.status, s.window)
	return journal.Attribute(fail(message), "provider", "context_wall_exceeded", "resolution")
}
