// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package resolver defines the framework-independent proposal boundary. Neither
// the interface nor its values expose staging, commits or integration control.
package resolver

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/failure"
)

type Pin struct {
	OID       string
	Reference string
}
type Conflict struct {
	ID                         string
	MarkerSize                 int
	Path                       string
	Base, Ours, Theirs, Marked *string
}
type ProposalEvidence struct {
	Directory, Feedback, UserFeedback, ValidationDiagnostic string
	Decision                                                *Decision
}
type Analysis struct {
	Summary       string              `json:"summary"`
	Intent        string              `json:"intent"`
	Strategy      string              `json:"strategy,omitempty"`
	Uncertainties string              `json:"uncertainties"`
	Arbitration   *ArbitrationRequest `json:"arbitration,omitempty"`
}

func (a Analysis) Validate() error {
	if strings.TrimSpace(a.Summary) == "" || strings.TrimSpace(a.Intent) == "" {
		return failure.New(failure.Execution, "Conflict analysis requires a summary and intent")
	}
	if a.Arbitration == nil && strings.TrimSpace(a.Strategy) == "" {
		return failure.New(failure.Execution, "Conflict analysis requires a strategy or arbitration request")
	}
	for _, field := range []string{a.Summary, a.Intent, a.Strategy, a.Uncertainties} {
		if !utf8.ValidString(field) || len(field) > 2048 {
			return failure.New(failure.Execution, "Conflict analysis field is invalid or too long")
		}
	}
	if a.Arbitration != nil {
		return a.Arbitration.Validate()
	}
	return nil
}

type Guidance struct {
	Analysis        Analysis `json:"model_analysis"`
	UserInstruction string   `json:"terminal_user_instruction,omitempty"`
}

type Analyzer interface {
	Analyze(context.Context, Stop) (Analysis, error)
}

type Review struct {
	Paths    []string `json:"-"` // Complete proposal to revise in the worktree.
	Round    int
	Feedback string
	Previous []ProposalEvidence
}

// Evidence is a framework-free reference to local resolver artifacts.
type Evidence struct {
	Runtime                   string
	Directory                 string
	ModelCalls, ToolCalls     int
	InputTokens, OutputTokens int
	Status                    string
}

type Stop struct {
	Arbitrate                        ArbitrationHandler    `json:"-"`
	ArbitrationDecisions             []ArbitrationDecision `json:"-"`
	Environment                      func() []string       `json:"-"`
	Retain                           func(Evidence) error  `json:"-"`
	Operation, Worktree, Branch      string
	BeforeOID, HeadOID               string
	Target                           Pin
	Onto                             *Pin
	ResultBaseOID, ReplayBoundaryOID string
	Conflicts                        []Conflict
	Validation                       []string // literal argv, never shell text
	ArtifactDirectory                string
	Review                           *Review
	Guidance                         *Guidance
}
type Assessment struct {
	ConflictID string   `json:"conflict_id"`
	Strategy   string   `json:"strategy" jsonschema:"enum=ours,enum=theirs,enum=combine,enum=rewrite,enum=delete"`
	Rationale  string   `json:"rationale"`
	Confidence float64  `json:"confidence"`
	Risks      []string `json:"risks"`
}
type Decision struct {
	Conflicts  []Assessment `json:"conflicts,omitempty"`
	Rationale  string       `json:"rationale"`
	Confidence float64      `json:"confidence"`
}
type Resolver interface {
	Resolve(context.Context, Stop) (Decision, error)
}

func (d Decision) Validate() error {
	if strings.TrimSpace(d.Rationale) == "" {
		return failure.New(failure.Execution, "The agent must explain its resolution")
	}
	if math.IsNaN(d.Confidence) || math.IsInf(d.Confidence, 0) || d.Confidence < 0 || d.Confidence > 1 {
		return failure.New(failure.Execution, "Confidence must be a finite number between 0 and 1")
	}
	seen := map[string]bool{}
	if d.Conflicts != nil && len(d.Conflicts) == 0 {
		return failure.New(failure.Execution, "Empty conflict assessment list")
	}
	for _, a := range d.Conflicts {
		switch a.Strategy {
		case "ours", "theirs", "combine", "rewrite", "delete":
		default:
			return failure.New(failure.Execution, "Unknown conflict strategy")
		}
		if a.ConflictID == "" || seen[a.ConflictID] || a.Risks == nil {
			return failure.New(failure.Execution, "Invalid or duplicate conflict assessment")
		}
		seen[a.ConflictID] = true
		if err := (Decision{Rationale: a.Rationale, Confidence: a.Confidence}).Validate(); err != nil {
			return err
		}
		for _, risk := range a.Risks {
			if strings.TrimSpace(risk) == "" {
				return failure.New(failure.Execution, "Empty risk")
			}
		}
	}
	return nil
}

func (d Decision) ValidateFor(conflicts []Conflict) error {
	if err := d.Validate(); err != nil || d.Conflicts == nil {
		return err
	}
	allowed := map[string]bool{}
	for _, c := range conflicts {
		allowed[c.ID] = true
	}
	for _, a := range d.Conflicts {
		if !allowed[a.ConflictID] {
			return failure.New(failure.Execution, "Unknown conflict ID")
		}
		delete(allowed, a.ConflictID)
	}
	if len(allowed) > 0 {
		return failure.New(failure.Execution, "Assess each conflict exactly once")
	}
	return nil
}

// Validate the exact wire keys before decoding. A missing confidence must
// never silently become an explicit zero.
func decisionFields(raw []byte) map[string]json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	fields := map[string]json.RawMessage{}
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok || fields[name] != nil {
			return nil
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil || string(value) == "null" {
			return nil
		}
		fields[name] = value
	}
	return fields
}

func ParseDecision(raw []byte) (Decision, error) {
	invalid := failure.New(failure.Execution, "Decision requires rationale, confidence and optional complete conflict assessments")
	var d Decision
	if !utf8.Valid(raw) || json.Unmarshal(raw, &d) != nil {
		return Decision{}, invalid
	}
	f := decisionFields(raw)
	if f["rationale"] == nil || f["confidence"] == nil {
		return Decision{}, invalid
	}
	if list, ok := f["conflicts"]; ok {
		var entries []json.RawMessage
		if len(f) != 3 || json.Unmarshal(list, &entries) != nil {
			return Decision{}, invalid
		}
		for _, item := range entries {
			a := decisionFields(item)
			if len(a) != 5 || a["conflict_id"] == nil || a["strategy"] == nil || a["rationale"] == nil || a["confidence"] == nil || a["risks"] == nil {
				return Decision{}, invalid
			}
		}
	} else if len(f) != 2 {
		return Decision{}, invalid
	}
	return d, d.Validate()
}
