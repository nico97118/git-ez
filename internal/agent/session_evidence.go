// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

// Finalize before closing the session journal, including on early exits.
func (s *session) finalize(ctx context.Context, decision resolver.Decision, analysis *resolver.Analysis, err error) error {
	if closeErr := errors.Join(s.events.Close(), s.stdout.Close(), s.stderr.Close(), s.toolResults.Close()); closeErr != nil {
		err = errors.Join(err, failure.Wrap(failure.Audit, "Cannot close session audit files", closeErr))
	}
	if s.closeTransport != nil {
		s.closeTransport()
	}
	summary := map[string]any{"message_refs_version": 1, "runtime": "genkit", "provider": s.config.Provider, "model": s.config.Model, "model_calls": s.calls, "tool_calls": s.tools, "input_tokens": s.usageInput, "output_tokens": s.usageOutput, "events": s.eventID, "artifact_bytes": s.bytes, "status": "failed"}
	if analysis != nil {
		summary["phase"] = "analysis"
	}
	if err != nil {
		summary["error_type"] = fmt.Sprintf("%T", err)
		message := err.Error()
		if len(message) > 2048 {
			message = message[:2048]
		}
		summary["error"] = message
	}
	if s.finish != nil {
		summary["decision"] = *s.finish
	}
	if failure.IsKind(err, failure.Arbitration) {
		summary["status"] = "arbitration_required"
	}
	if ctx.Err() != nil {
		summary["status"] = "interrupted"
	}
	if err == nil {
		summary["status"] = "resolved"
		if analysis == nil {
			summary["decision"] = decision
		} else {
			summary["status"] = "analyzed"
			summary["analysis"] = *analysis
		}
	}
	if _, e := s.evidence.JSONEvidence("session.json", summary); e != nil {
		err = errors.Join(err, e)
		summary["status"] = "failed"
	}
	if s.stop.Retain != nil {
		status, _ := summary["status"].(string)
		if e := s.stop.Retain(resolver.Evidence{Runtime: "genkit", Directory: s.evidence.Directory, ModelCalls: s.calls, ToolCalls: s.tools, InputTokens: s.usageInput, OutputTokens: s.usageOutput, Status: status}); e != nil {
			err = errors.Join(err, e)
		}
	}
	if failure.IsKind(s.failure(), failure.Cleanup) {
		err = errors.Join(err, s.failure())
	}
	if err != nil {
		if ctx.Err() != nil {
			err = errors.Join(err, ctx.Err())
		} else if !failure.IsKind(err, failure.Arbitration) && !failure.IsKind(err, failure.ArbitrationProtocol) {
			err = failure.Wrap(failure.Execution, "Agent failed; inspect local resolver evidence", err)
		}
	}
	return err
}
