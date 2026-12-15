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

// contextWallFailure reports that the provider's usable context is below the
// declared configuration: recovery is exhausted, so the user must lower
// ez.modelContextTokens. The merge and the worktree remain intact.
func (s *contextRecovery) contextWallFailure(wall *contextWallRejection) error {
	message := fmt.Sprintf("Provider rejected the model request as longer than its context limit (HTTP %d)", wall.status)
	if wall.message != "" {
		message += ": " + wall.message
	}
	if s.wallAttempts > 0 {
		message += fmt.Sprintf(" %d context recovery attempt(s) did not bring the request under the limit.", s.wallAttempts)
	}
	message += fmt.Sprintf(" The provider's usable context is below the declared ez.modelContextTokens (%d); lower ez.modelContextTokens", s.window)
	if last := s.lastInput.Load(); last > 0 {
		message += fmt.Sprintf(" below the last reported input (%d tokens)", last)
	}
	message += " and resume."
	return journal.Attribute(fail(message), "provider", "context_wall_exceeded", "resolution")
}
