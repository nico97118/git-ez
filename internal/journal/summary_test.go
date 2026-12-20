// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package journal

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/xeipuuv/gojsonschema"
)

func TestSummaryUsageAvailabilityAndIndependentTotals(t *testing.T) {
	_, e := WithExecution(context.Background(), "test")
	e.Generation()
	e.Model("a", false, 3*time.Millisecond, map[string]int64{"input_tokens": 11, "output_tokens": 7, "total_tokens": 23, "reasoning_tokens": 5, "cached_input_tokens": 3})
	e.Model("b", true, 5*time.Millisecond, map[string]int64{"input_tokens": 13, "output_tokens": 2, "total_tokens": 15})
	e.Model("a", true, time.Millisecond, nil)
	s := e.Finalize("id", false, 1, errors.New("secret source"))
	if s.LLM.ModelCalls != 3 || s.LLM.FailedModelCalls != 2 || s.LLM.GenerationCalls != 1 || s.LLM.DurationMS != 9 || len(s.LLM.Models) != 2 {
		t.Fatal(s.LLM)
	}
	for key, want := range map[string]int64{"input_tokens": 24, "output_tokens": 9, "total_tokens": 38, "reasoning_tokens": 5, "cached_input_tokens": 3} {
		m := s.LLM.Usage[key]
		if m.Status != "partial" || m.Value == nil || *m.Value != want {
			t.Fatal(key, m)
		}
	}
	m := s.LLM.Usage["cache_write_tokens"]
	if m.Status != "unavailable" || m.Value != nil {
		t.Fatal(m)
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "secret") || !strings.Contains(string(b), `"value":null`) {
		t.Fatal(string(b))
	}
	if s.Timing.FinishedAt.Before(s.Timing.StartedAt) || s.Timing.DurationMS < 0 {
		t.Fatal(s.Timing)
	}
}
func TestSummaryKnownZeroAndUnknownZero(t *testing.T) {
	for _, calls := range []int{0, 1} {
		_, e := WithExecution(context.Background(), "test")
		for range calls {
			e.Model("fixture", false, 0, map[string]int64{"input_tokens": 0})
		}
		s := e.Finalize("id", true, 0, nil)
		for _, m := range s.LLM.Usage {
			if calls == 0 && (m.Status != "complete" || m.Value == nil || *m.Value != 0) {
				t.Fatal(m)
			}
			if calls == 1 && (m.Status != "unavailable" || m.Value != nil) {
				t.Fatal(m)
			}
		}
	}
}
func TestSummaryConcurrentObservations(t *testing.T) {
	_, e := WithExecution(context.Background(), "test")
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			e.Generation()
			e.Model("fixture", false, time.Millisecond, map[string]int64{"input_tokens": 7})
		})
	}
	wg.Wait()
	s := e.Finalize("id", true, 0, nil)
	if s.LLM.ModelCalls != 32 || *s.LLM.Usage["input_tokens"].Value != 224 || s.LLM.Usage["input_tokens"].Status != "complete" {
		t.Fatal(s)
	}
}
func TestRecordedOutcomesAreValid(t *testing.T) {
	for _, tc := range []struct {
		code int
		err  error
	}{
		{0, nil},
		{1, failure.New(failure.Arbitration, "decision needed")},
		{130, context.Canceled},
		{2, errors.New("unknown failure")},
	} {
		var s Summary
		s.setOutcome(false, tc.code, tc.err)
		if !s.Outcome.Valid() {
			t.Errorf("rejected recorded outcome %+v", s.Outcome)
		}
	}
}

func TestSummaryClassificationPreservesExitCodes(t *testing.T) {
	for _, tc := range []struct {
		err      error
		category string
	}{
		{context.Canceled, "interruption"},
		{failure.New(failure.Configuration, "secret"), "configuration"},
		{Attribute(errors.New("secret"), "provider", "authentication_failed", "resolution"), "provider"},
		{errors.New("secret"), "unknown"},
	} {
		wrapped := Attribute(tc.err, Classify(tc.err).Category, Classify(tc.err).Code, "execution")
		if Classify(wrapped).Category != tc.category || failure.ExitCode(wrapped) != failure.ExitCode(tc.err) {
			t.Fatal(tc)
		}
	}
}
func TestPublicSummarySchemaAndExamples(t *testing.T) {
	raw, err := os.ReadFile("../../docs/audit/execution-summary-v1.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	// The existing validator supports draft 7; this contract uses only its subset.
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	schema["$schema"] = "http://json-schema.org/draft-07/schema#"
	validate := func(v any) bool {
		t.Helper()
		result, err := gojsonschema.Validate(gojsonschema.NewGoLoader(schema), gojsonschema.NewGoLoader(v))
		if err != nil {
			t.Fatal(err)
		}
		if !result.Valid() {
			t.Log(result.Errors())
		}
		return result.Valid()
	}
	_, e := WithExecution(context.Background(), "test")
	s := e.Finalize("id", true, 0, nil)
	s.Operation.Type = "merge"
	if !validate(s) {
		t.Fatal("summary does not match public schema")
	}
	rawSummary, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(rawSummary, &document); err != nil {
		t.Fatal(err)
	}
	document["future_optional_field"] = true
	if !validate(document) {
		t.Fatal("optional extension rejected")
	}
	document["schema_version"] = "1"
	if validate(document) {
		t.Fatal("incompatible version type accepted")
	}
	document["schema_version"] = 1
	usage := document["llm"].(map[string]any)["usage"].(map[string]any)
	usage["input_tokens"] = map[string]any{"status": "unavailable", "value": 0, "calls": 0}
	if validate(document) {
		t.Fatal("unavailable metric accepted as zero")
	}
	s.SchemaVersion = 2
	if validate(s) {
		t.Fatal("schema accepted incompatible version")
	}
	paths, err := filepath.Glob("../../docs/audit/examples/*.json")
	if err != nil || len(paths) < 6 {
		t.Fatal(paths, err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		if !validate(v) {
			t.Fatal(path)
		}
	}
}

func TestLatePublicationFailureReusesFinishedExecution(t *testing.T) {
	_, e := WithExecution(context.Background(), "test")
	e.Model("fixture", false, time.Millisecond, map[string]int64{"total_tokens": 13})
	first := e.Finalize("id", true, 0, nil)
	updated := e.Finalize("id", true, 1, failure.New(failure.Audit, "publication failed"))
	if first.Outcome.Status != "success" || updated.Outcome.Status != "failed" || updated.Outcome.Failure == nil || updated.Outcome.Failure.Category != "internal" || !updated.Outcome.IntegrationCompleted || updated.Outcome.ExitCode != 1 || first.Timing != updated.Timing || *updated.LLM.Usage["total_tokens"].Value != 13 {
		t.Fatal(first, updated)
	}
}
