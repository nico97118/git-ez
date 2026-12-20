// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package journal

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
)

// Metric is an observed subtotal, never an estimate. Calls counts observations
// that supplied an unambiguous value for this particular field.
type Metric struct {
	Status string `json:"status"`
	Value  *int64 `json:"value" jsonschema:"nullable"`
	Calls  int    `json:"calls"`
}
type Failure struct {
	Category  string `json:"category"`
	Code      string `json:"code"`
	Stage     string `json:"stage"`
	Retryable *bool  `json:"retryable" jsonschema:"nullable"`
}
type Summary struct {
	SchemaVersion      int               `json:"schema_version"`
	ExecutionID        string            `json:"execution_id"`
	GitEZVersion       *string           `json:"git_ez_version" jsonschema:"nullable"`
	GitVersion         *string           `json:"git_version" jsonschema:"nullable"`
	Operation          OperationSummary  `json:"operation"`
	Model              ModelSummary      `json:"model"`
	Timing             TimingSummary     `json:"timing"`
	Outcome            OutcomeSummary    `json:"outcome"`
	Conflicts          ConflictSummary   `json:"conflicts"`
	Resolution         ResolutionSummary `json:"resolution"`
	Validation         ValidationSummary `json:"validation"`
	DecisionValidation ValidationSummary `json:"decision_validation"`
	LLM                LLMSummary        `json:"llm"`
}
type OperationSummary struct {
	Type         string `json:"type"`
	Continuation bool   `json:"continuation"`
	Interactive  bool   `json:"interactive"`
}
type ModelSummary struct {
	Provider        string `json:"provider"`
	ConfiguredModel string `json:"configured_model"`
	ContextCapacity int    `json:"configured_context_capacity"`
	MaxOutputTokens int    `json:"configured_max_output_tokens"`
}
type TimingSummary struct {
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	DurationMS int64     `json:"duration_ms"`
}
type OutcomeSummary struct {
	Status               string   `json:"status"`
	IntegrationCompleted bool     `json:"integration_completed"`
	ExitCode             int      `json:"exit_code"`
	Failure              *Failure `json:"failure" jsonschema:"nullable"`
}
type ConflictSummary struct {
	Encountered   int    `json:"encountered"`
	Files         int    `json:"files"`
	ResolvedByLLM int    `json:"resolved_by_llm"`
	Unresolved    int    `json:"unresolved"`
	Rerere        Metric `json:"resolved_by_rerere"`
	Other         Metric `json:"resolved_by_other"`
}
type ResolutionSummary struct {
	ArbitrationRequests       map[string]int `json:"arbitration_requests,omitempty"`
	Attempts                  int            `json:"attempts"`
	InitialAttempts           int            `json:"initial_attempts"`
	AutomaticRetries          int            `json:"automatic_retries"`
	UserRequestedRevisions    int            `json:"user_requested_revisions"`
	ValidationDrivenRevisions int            `json:"validation_driven_revisions"`
	AcceptedProposals         int            `json:"accepted_proposals"`
	RejectedProposals         int            `json:"rejected_proposals"`
	InvalidProposals          int            `json:"invalid_proposals"`
}
type ValidationSummary struct {
	Executions  int `json:"executions"`
	Passed      int `json:"passed"`
	Failed      int `json:"failed"`
	Interrupted int `json:"interrupted"`
	TimedOut    int `json:"timed_out"`
}
type LLMSummary struct {
	GenerationCalls  int               `json:"generation_calls"`
	ModelCalls       int               `json:"model_calls"`
	FailedModelCalls int               `json:"failed_model_calls"`
	DurationMS       int64             `json:"duration_ms"`
	Models           []string          `json:"models"`
	Usage            map[string]Metric `json:"usage"`
	Cost             CostSummary       `json:"cost"`
}
type CostSummary struct {
	Status   string   `json:"status"`
	Amount   *float64 `json:"amount" jsonschema:"nullable"`
	Currency *string  `json:"currency" jsonschema:"nullable"`
	Source   *string  `json:"source" jsonschema:"nullable"`
}

// Execution is execution-scoped state belonging to the existing journal. It
// never makes execution decisions and contains no diagnostic strings or payloads.
type Execution struct {
	mu      sync.Mutex
	Summary Summary
	started time.Time
}
type executionKey struct{}

func WithExecution(ctx context.Context, version string) (context.Context, *Execution) {
	e := &Execution{started: time.Now()}
	e.Summary.SchemaVersion = 1
	if version != "" {
		e.Summary.GitEZVersion = &version
	}
	e.Summary.Timing.StartedAt = e.started.UTC()
	e.Summary.Conflicts.Rerere.Status = "unavailable"
	e.Summary.Conflicts.Other.Status = "unavailable"
	e.Summary.LLM.Models = []string{}
	e.Summary.LLM.Usage = map[string]Metric{}
	e.Summary.LLM.Cost.Status = "unavailable"
	for _, k := range []string{"input_tokens", "output_tokens", "total_tokens", "reasoning_tokens", "cached_input_tokens", "cache_write_tokens"} {
		e.Summary.LLM.Usage[k] = Metric{Status: "unavailable"}
	}
	return context.WithValue(ctx, executionKey{}, e), e
}
func ExecutionFrom(ctx context.Context) *Execution {
	e, _ := ctx.Value(executionKey{}).(*Execution)
	return e
}
func (e *Execution) Generation() {
	if e != nil {
		e.mu.Lock()
		e.Summary.LLM.GenerationCalls++
		e.mu.Unlock()
	}
}

// Model observes exactly one completed Genkit model action. Zero-valued fields
// are ambiguous upstream; only positive values contribute to known subtotals.
func (e *Execution) Model(identity string, failed bool, elapsed time.Duration, values map[string]int64) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	l := &e.Summary.LLM
	l.ModelCalls++
	if failed {
		l.FailedModelCalls++
	}
	l.DurationMS += elapsed.Milliseconds()
	found := false
	for _, m := range l.Models {
		if m == identity {
			found = true
		}
	}
	if !found {
		l.Models = append(l.Models, identity)
	}
	for key, value := range values {
		if value <= 0 {
			continue
		}
		m, ok := l.Usage[key]
		if !ok {
			continue
		}
		if m.Value == nil {
			m.Value = new(int64)
		}
		*m.Value += value
		m.Calls++
		l.Usage[key] = m
	}
}
func (e *Execution) Finalize(id string, integrated bool, code int, err error) Summary {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := &e.Summary
	if s.ExecutionID != "" {
		s.setOutcome(integrated, code, err)
		return *s
	}
	s.ExecutionID = id
	s.Timing.FinishedAt = time.Now().UTC()
	s.Timing.DurationMS = time.Since(e.started).Milliseconds()
	s.setOutcome(integrated, code, err)
	for k, m := range s.LLM.Usage {
		switch {
		case s.LLM.ModelCalls == 0:
			m.Status = "complete"
			m.Value = new(int64)
		case m.Calls == s.LLM.ModelCalls:
			m.Status = "complete"
		case m.Calls > 0:
			m.Status = "partial"
		default:
			m.Status = "unavailable"
		}
		s.LLM.Usage[k] = m
	}
	return *s
}

// Classified failures retain their original cause and therefore exit semantics.
type Classified struct {
	Failure Failure
	Cause   error
}

func (e *Classified) Error() string { return e.Cause.Error() }
func (e *Classified) Unwrap() error { return e.Cause }
func Attribute(err error, category, code, stage string) error {
	if err == nil {
		return nil
	}
	return &Classified{Failure: Failure{Category: category, Code: code, Stage: stage}, Cause: err}
}
func Classify(err error) *Failure {
	f := &Failure{Category: "unknown", Code: "unknown", Stage: "execution"}
	var classified *Classified
	switch {
	case errors.Is(err, context.Canceled):
		f.Category = "interruption"
		f.Code = "canceled"
	case failure.IsKind(err, failure.Cleanup) && failure.IsKind(err, failure.Arbitration):
		f.Category, f.Code, f.Stage = "internal", "arbitration_cleanup_failed", "resolution"
	case failure.IsKind(err, failure.Arbitration):
		f.Category, f.Code, f.Stage = "arbitration", "arbitration_required", "resolution"
	case failure.IsKind(err, failure.FileSize):
		f.Category, f.Code, f.Stage = "configuration", string(failure.FileSize), "resolution"
	case errors.As(err, &classified):
		*f = classified.Failure
	case failure.IsKind(err, failure.Configuration):
		f.Category = "configuration"
	case failure.IsKind(err, failure.Audit), failure.IsKind(err, failure.Cleanup):
		f.Category = "internal"
	}
	return f
}

// RunStatus retains the manifest's historical success spelling. All unsuccessful
// outcomes follow the same classification as the execution summary.
func RunStatus(err error) string {
	if err == nil {
		return "succeeded"
	}
	return Classify(err).status()
}

func (f *Failure) status() string {
	switch f.Category {
	case "interruption":
		return "interrupted"
	case "arbitration":
		return "arbitration_required"
	default:
		return "failed"
	}
}

// Valid checks the same classification used when recording the outcome.
// A successful standalone resolution can leave the integration unfinished.
func (o OutcomeSummary) Valid() bool {
	f := o.Failure
	if f == nil {
		return o.Status == "success" && o.ExitCode == 0
	}
	// A foreground Git process killed by a signal returns the negated signal number.
	return o.ExitCode != 0 && o.Status == f.status() &&
		f.Category != "" && f.Code != "" && f.Stage != ""
}

// setOutcome also handles late publication or lock errors without recording
// a second duration or reprocessing usage totals.
func (s *Summary) setOutcome(integrated bool, code int, err error) {
	s.Outcome = OutcomeSummary{Status: "success", IntegrationCompleted: integrated, ExitCode: code}
	// Standalone resolution can succeed while the native operation remains active.
	if err != nil || code != 0 {
		s.Outcome.Failure = Classify(err)
		s.Outcome.Status = s.Outcome.Failure.status()
	}
}

func (j *Journal) FinishOutcome(m *Execution, integrated bool, code int, err error) error {
	summary := m.Finalize(j.View["id"].(string), integrated, code, err)
	j.View["execution_summary"] = summary
	return j.finish(err, summary.Timing.FinishedAt)
}
