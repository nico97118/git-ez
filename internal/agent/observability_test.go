// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/firebase/genkit/go/core/status"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/core/tracing"
	"github.com/firebase/genkit/go/genkit"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/openai/openai-go"
)

func executionSummary(t *testing.T, directory string) journal.Summary {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(directory, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Summary journal.Summary `json:"execution_summary"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v.Summary
}
func TestObservedProductionToolLoopUsage(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			c, g, f, close := setup(t, provider, read("file.txt"), write("file.txt", "combined\n"), finish(.95))
			defer close()
			r, err := runEngine(t, c, g)
			if err != nil {
				t.Fatal(err)
			}
			s := executionSummary(t, r.Directory)
			if s.LLM.GenerationCalls != 1 || s.LLM.ModelCalls != 3 || s.LLM.ModelCalls != len(f.requests) || s.LLM.FailedModelCalls != 0 {
				t.Fatal(s.LLM)
			}
			for key, want := range map[string]int64{"input_tokens": 30, "output_tokens": 3, "total_tokens": 33} {
				m := s.LLM.Usage[key]
				if m.Status != "complete" || m.Value == nil || *m.Value != want || m.Calls != 3 {
					t.Fatal(key, m)
				}
			}
			if s.LLM.Usage["reasoning_tokens"].Value != nil {
				t.Fatal("absent reasoning reported as zero")
			}
		})
	}
}
func TestObservedProductionProviderFailure(t *testing.T) {
	for _, code := range []int{401, 403, 429, 503} {
		c, g, f, close := setup(t, "openai")
		f.status = code
		r, err := runEngine(t, c, g)
		close()
		if err == nil {
			t.Fatal("expected failure")
		}
		s := executionSummary(t, r.Directory)
		if s.Outcome.Failure == nil || s.Outcome.Failure.Category != "provider" || s.LLM.FailedModelCalls != 1 || s.LLM.ModelCalls != 1 {
			t.Fatalf("status %d: %+v %+v", code, s.Outcome, s.LLM)
		}
		if s.LLM.Usage["input_tokens"].Value != nil {
			t.Fatal("missing usage reported as zero")
		}
	}
}
func TestProviderTypedClassification(t *testing.T) {
	for code, want := range map[int]string{401: "authentication_failed", 403: "authorization_failed", 404: "resource_not_found", 429: "rate_or_quota_limited", 503: "service_unavailable", 400: "unknown"} {
		for _, err := range []error{
			providerFailure(&openai.Error{StatusCode: code}, 0),
			providerFailure(errors.New("opaque failure"), code),
		} {
			if f := journal.Classify(err); f.Category != "provider" || f.Code != want || f.Retryable != nil {
				t.Fatal(code, f)
			}
		}
	}
	if journal.Classify(providerFailure(errors.New("authentication 401"), 0)).Category != "unknown" {
		t.Fatal("matched arbitrary error text")
	}
}
func TestObserverNestedModelsStreamingAndFailedUsage(t *testing.T) {
	ctx, m := journal.WithExecution(context.Background(), "fixture")
	ctx = tracing.WithInstrumentation(ctx, executionInstrumentation{m})
	g := genkit.Init(ctx, genkit.WithExperimental())
	inner := genkit.DefineModel(g, "fixture/inner", nil, func(ctx context.Context, req *ai.ModelRequest, cb ai.ModelStreamCallback) (*ai.ModelResponse, error) {
		return &ai.ModelResponse{Message: ai.NewModelTextMessage("aux"), Usage: &ai.GenerationUsage{InputTokens: 17, OutputTokens: 5, ThoughtsTokens: 3, TotalTokens: 25, CachedContentTokens: 7, CacheWriteTokens: 2}}, nil
	})
	genkit.DefineModel(g, "fixture/outer", nil, func(ctx context.Context, req *ai.ModelRequest, cb ai.ModelStreamCallback) (*ai.ModelResponse, error) {
		if _, err := inner.Generate(ctx, &ai.ModelRequest{Messages: []*ai.Message{ai.NewUserTextMessage("aux")}}, nil); err != nil {
			return nil, err
		}
		if cb != nil {
			for range 3 {
				if err := cb(ctx, &ai.ModelResponseChunk{Content: []*ai.Part{ai.NewTextPart("chunk")}}); err != nil {
					return nil, err
				}
			}
		}
		return &ai.ModelResponse{Message: ai.NewModelTextMessage("done"), Usage: &ai.GenerationUsage{InputTokens: 11, OutputTokens: 2, TotalTokens: 13}}, nil
	})
	m.Generation()
	chunks := 0
	resp, err := genkit.Generate(ctx, g, ai.WithModelName("fixture/outer"), ai.WithPrompt("test"), ai.WithStreaming(func(context.Context, *ai.ModelResponseChunk) error { chunks++; return nil }))
	if err != nil || chunks != 3 {
		t.Fatal(err, chunks)
	}
	if resp.TotalUsage == nil || resp.TotalUsage.TotalTokens != 38 {
		t.Fatal(resp.TotalUsage)
	}
	s := m.Finalize("id", true, 0, nil)
	if s.LLM.ModelCalls != 2 || s.LLM.GenerationCalls != 1 || *s.LLM.Usage["total_tokens"].Value != 38 || *s.LLM.Usage["input_tokens"].Value != 28 || *s.LLM.Usage["output_tokens"].Value != 7 {
		t.Fatal(s.LLM)
	}
	// TotalUsage is deliberately never aggregated alongside model usage.
	if s.LLM.Usage["reasoning_tokens"].Status != "partial" || *s.LLM.Usage["reasoning_tokens"].Value != 3 {
		t.Fatal(s.LLM.Usage)
	}
}

func TestTypedResolutionAndNetworkFailures(t *testing.T) {
	if f := journal.Classify(providerFailure(status.Errorf(status.ErrInvalidOutput, "private output"), 0)); f.Category != "resolution" {
		t.Fatal(f)
	}
	if f := journal.Classify(providerFailure(context.DeadlineExceeded, 0)); f.Code != "timeout" || f.Category != "provider" {
		t.Fatal(f)
	}
	if f := journal.Classify(transportFailure(&net.DNSError{IsTimeout: true})); f.Code != "timeout" || f.Category != "provider" {
		t.Fatal(f)
	}
	if f := journal.Classify(transportFailure(&net.DNSError{})); f.Code != "network_error" || f.Category != "provider" {
		t.Fatal(f)
	}
}

func TestModelObserverDoesNotChangeRequestsOrResponses(t *testing.T) {
	ctx, m := journal.WithExecution(context.Background(), "fixture")
	observed := tracing.WithInstrumentation(ctx, executionInstrumentation{m})
	g := genkit.Init(context.Background(), genkit.WithExperimental())
	requests := []string{}
	genkit.DefineModel(g, "fixture/equivalence", nil, func(ctx context.Context, req *ai.ModelRequest, cb ai.ModelStreamCallback) (*ai.ModelResponse, error) {
		raw, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		requests = append(requests, string(raw))
		return &ai.ModelResponse{Message: ai.NewModelTextMessage("identical"), Usage: &ai.GenerationUsage{InputTokens: 7, OutputTokens: 1, TotalTokens: 8}}, nil
	})
	var replies []string
	for _, c := range []context.Context{context.Background(), observed} {
		resp, err := genkit.Generate(c, g, ai.WithModelName("fixture/equivalence"), ai.WithPrompt("same prompt"))
		if err != nil {
			t.Fatal(err)
		}
		// Genkit measures latency independently for each execution.
		resp.LatencyMs = 0
		raw, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		replies = append(replies, string(raw))
	}
	if len(requests) != 2 || requests[0] != requests[1] || replies[0] != replies[1] || m.Summary.LLM.ModelCalls != 1 {
		t.Fatal("observation changed model execution", requests, replies)
	}
}

func TestObserverFailedModelDoesNotInventDiscardedUsage(t *testing.T) {
	ctx, m := journal.WithExecution(context.Background(), "fixture")
	ctx = tracing.WithInstrumentation(ctx, executionInstrumentation{m})
	g := genkit.Init(ctx, genkit.WithExperimental())
	model := genkit.DefineModel(g, "fixture/partial-failure", nil, func(context.Context, *ai.ModelRequest, ai.ModelStreamCallback) (*ai.ModelResponse, error) {
		return &ai.ModelResponse{Message: ai.NewModelTextMessage("partial"), Usage: &ai.GenerationUsage{InputTokens: 19, OutputTokens: 2, TotalTokens: 21}}, errors.New("synthetic failure")
	})
	_, err := model.Generate(ctx, &ai.ModelRequest{Messages: []*ai.Message{ai.NewUserTextMessage("test")}}, nil)
	if err == nil {
		t.Fatal("expected failure")
	}
	s := m.Finalize("id", false, 1, err)
	if s.LLM.ModelCalls != 1 || s.LLM.FailedModelCalls != 1 {
		t.Fatal(s.LLM)
	}
	// Pinned Genkit discards the partial model return on error before its
	// observer sees it. That missing metadata must remain unavailable.
	if m := s.LLM.Usage["input_tokens"]; m.Value != nil || m.Status != "unavailable" {
		t.Fatal("invented usage for an upstream-discarded response", s.LLM)
	}
}
