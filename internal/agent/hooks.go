// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/ai/tool"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

func (s *session) Name() string { return "git-ez/domain-policy" }
func (s *session) New(context.Context) (*ai.Hooks, error) {
	return &ai.Hooks{WrapGenerate: s.wrapGenerate, WrapModel: s.wrapModel, WrapTool: s.wrapTool}, nil
}

func (s *session) wrapGenerate(ctx context.Context, p *ai.GenerateParams, next ai.GenerateNext) (*ai.ModelResponse, error) {
	if e := s.failure(); e != nil {
		return nil, e
	}
	if s.finish != nil || s.analysis != nil {
		return &ai.ModelResponse{Message: ai.NewModelTextMessage("Verified finish."), FinishReason: ai.FinishReasonStop, Request: p.Request}, nil
	}
	return next(ctx, p)
}

func (s *session) wrapModel(ctx context.Context, p *ai.ModelParams, next ai.ModelNext) (*ai.ModelResponse, error) {
	if e := s.guard(ctx); e != nil {
		return nil, e
	}
	originalRequest := p.Request
	if len(s.arbitrationDecisions) > 0 {
		params := *p
		params.Request = s.withArbitrationDecisions(p.Request)
		p = &params
	}
	if s.config.Provider == "ollama" {
		ctx = ollamaHistoryContext(ctx, p.Request)
	}
	response, e := next(ctx, p)
	s.report.Detail("  Model request finished (failed: %t)", e != nil)
	if response == nil {
		return nil, e
	}
	if p.Request != originalRequest && response.Request != nil {
		request := *response.Request
		request.Messages = originalRequest.Messages
		response.Request = &request
	}
	s.noteUsage(response.Usage, e == nil)
	if err := s.admitTools(response.ToolRequests()); err != nil {
		return nil, err
	}
	return response, e
}

func (s *session) admitTools(requests []*ai.Part) error {
	s.batched = len(requests) > 1
	arbitration := false
	for _, part := range requests {
		if !s.analysisOnly && part.ToolRequest.Name == "request_arbitration" {
			if s.batched {
				return s.abort(failure.New(failure.ArbitrationProtocol, "request_arbitration must be called alone"))
			}
			arbitration = true
		}
	}
	// A terminal arbitration request may stop an exhausted attempt.
	if !s.budget.reserveTools(len(requests), arbitration) {
		return s.abort(journal.Attribute(fail("Tool request budget exceeded"), "resolution", "tool_request_limit", "resolution"))
	}
	return nil
}

func (s *session) wrapTool(ctx context.Context, p *ai.ToolParams, next ai.ToolNext) (result *ai.MultipartToolResponse, err error) {
	s.toolMu.Lock()
	defer s.toolMu.Unlock()
	if e := s.guard(ctx); e != nil {
		return nil, e
	}
	if s.finish != nil || s.analysis != nil {
		return nil, s.abort(fail("Tool requested after finish"))
	}

	s.executed++
	name := p.Request.Name
	if s.analysisOnly {
		switch name {
		case "submit_analysis", "read_conflict_version", "read_artifact", "read_file", "list_files", "search_files":
		default:
			return nil, tool.Fail(ctx, fail("Tool is unavailable during read-only conflict analysis"))
		}
	}

	actionID := s.executed
	if e := s.record("tool_started", struct {
		*ai.ToolRequest
		ActionID int `json:"action_id"`
	}{p.Request, actionID}); e != nil {
		return nil, e
	}
	// If admission or result publication fails, retain the diagnostic while
	// preserving the original error.
	recorded := false
	defer func() {
		if recorded {
			return
		}
		diagnostic := ""
		if err != nil {
			diagnostic = err.Error()
		}
		if save := s.record("tool_result", map[string]any{"action_id": actionID, "name": p.Request.Name, "response": result, "failed": err != nil, "diagnostic": diagnostic}); save != nil {
			err = errors.Join(err, save)
		}
	}()
	effective, e := s.prepareTool(ctx, p, actionID)
	if e != nil {
		return nil, e
	}
	result, e = s.runTool(ctx, effective, next)
	recordedResult := map[string]any{"action_id": actionID, "name": name, "failed": e != nil}
	if name == "execute" {
		recordedResult["command_id"] = actionID
	} else {
		recordedResult["response"] = result
	}
	if record := s.record("tool_result", recordedResult); record != nil {
		return nil, record
	}
	recorded = true
	if check := s.guard(ctx); check != nil {
		return nil, check
	}
	// Genkit can reject the schema before the arbitration handler runs.
	// Wrapping that tool error would let SoftToolErrors start another turn.
	if name == "request_arbitration" && e != nil {
		return nil, s.abort(failure.New(failure.ArbitrationProtocol, "Invalid human arbitration request"))
	}
	if err := s.filterToolResult(result); err != nil {
		return nil, err
	}
	return result, e
}

// Validate the original input before adapting the native filesystem request.
func (s *session) prepareTool(ctx context.Context, p *ai.ToolParams, actionID int) (*ai.ToolParams, error) {
	name := p.Request.Name
	if name == "request_arbitration" {
		// Genkit checks the schema and the handler validates the decision request.
		return p, nil
	}
	raw, err := json.Marshal(p.Request.Input)
	switch name {
	case "submit_analysis":
		var analysis resolver.Analysis
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err != nil || decoder.Decode(&analysis) != nil {
			return nil, tool.Fail(ctx, fail("Invalid structured conflict analysis"))
		}
	case "finish":
		if _, e := resolver.ParseDecision(raw); e != nil {
			return nil, tool.Fail(ctx, e)
		}
	}
	if (name == "finish" || name == "submit_analysis") && s.batched {
		return nil, tool.Fail(ctx, fail(name+" must be called alone"))
	}
	if err == nil {
		err = s.validateToolPath(raw)
	}
	if err != nil {
		return nil, tool.Fail(ctx, err)
	}
	input, ok := p.Request.Input.(map[string]any)
	if name != "read_file" || !ok {
		return p, nil
	}
	offset, present := input["offset"]
	if n, integer := number(offset); present && (!integer || n != 0) {
		return p, nil
	}

	// Offset one reads the same first window and avoids a stale offset-zero
	// cache entry after a Genkit filesystem write.
	adjusted := maps.Clone(input)
	adjusted["offset"] = 1
	request := *p.Request
	request.Input = adjusted
	params := *p
	params.Request = &request
	if err = s.record("tool_input_adaptation", map[string]any{"action_id": actionID, "name": name, "reason": "Native filesystem reread freshness", "requested": input, "effective": adjusted}); err != nil {
		return nil, err
	}
	return &params, nil
}
