// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package journal

import (
	"encoding/json"
	"iter"
	"path/filepath"
	"slices"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/validation"
)

type RunInfo struct {
	Operation, Branch, Before string
	Target, Onto, Worktree    string
	Provider, Model           string
	CheckStatus               validation.Status
	Pin                       resolver.Pin
	Interactive               bool
	MinConfidence             float64
	Validation                []string
}

func StartRun(dir string, r RunInfo, secret string) (*Journal, error) {
	view := map[string]any{
		"operation": r.Operation, "branch": r.Branch, "before_oid": r.Before, "target": r.Target, "target_oid": nullable(r.Pin.OID), "target_ref": nullable(r.Pin.Reference),
		"worktree": r.Worktree, "reviews": []*Review{}, "validation": map[string]any{"command": r.Validation, "status": r.CheckStatus},
		"min_confidence": r.MinConfidence, "interactive": r.Interactive, "provider": r.Provider, "model": r.Model,
	}
	if r.Onto != "" {
		view["onto_oid"] = r.Onto
	}
	return Scratch(dir, view, secret)
}
func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func arrayRecords(value any) []any       { items, _ := value.([]any); return items }
func (j *Journal) Integrated(oid string) { j.View["integrated"] = true; j.View["result_oid"] = oid }
func (j *Journal) RecordMerge(raw, resolved string) {
	for c := range j.Conflicts() {
		c.RawCommitOID = raw
	}
	j.Integrated(resolved)
}
func (j *Journal) FinalCheck(check *validation.Result) { j.View["validation"] = check }
func (j *Journal) Arbitration(stopID, origin string, round, attempt int, request resolver.ArbitrationRequest, disposition string, response resolver.ArbitrationResponse) {
	record := map[string]any{
		"id": ID(), "stop_id": stopID, "round": round, "origin": origin,
		"attempt": attempt, "request": request, "disposition": disposition,
	}
	if response.Instruction != "" {
		record["response"] = response
	}
	j.View["arbitrations"] = append(arrayRecords(j.View["arbitrations"]), record)
}

// The manifest links both sessions and proposals to a closed JSONL record.
type artifactGroup struct {
	Name   string       `json:"artifacts"`
	StopID string       `json:"stop_id"`
	Round  int          `json:"round"`
	Status string       `json:"status"`
	Record *RecordRange `json:"record,omitempty"`
}

type sessionRecord struct {
	artifactGroup
	Runtime         string `json:"runtime"`
	Phase           string `json:"phase"`
	ReviewID        string `json:"review_id,omitempty"`
	Attempt         int    `json:"attempt,omitempty"`
	AnalysisAttempt int    `json:"analysis_attempt,omitempty"`
	ModelCalls      int    `json:"model_calls"`
	ToolCalls       int    `json:"tool_calls"`
	InputTokens     int    `json:"input_tokens"`
	OutputTokens    int    `json:"output_tokens"`
}

// RetainSession publishes a session and its phase link in one checkpoint.
func (l *RunLogs) RetainSession(stopID string, round, analysis int, review *Review, ev resolver.Evidence) error {
	j := l.sessions.journal
	rel, err := filepath.Rel(j.Directory, ev.Directory)
	if err != nil || !filepath.IsLocal(rel) {
		return failure.New(failure.Audit, "Resolver evidence escaped engine journal")
	}
	name := filepath.ToSlash(rel)
	items, _ := j.View["sessions"].([]*sessionRecord)
	var entry *sessionRecord
	for _, item := range items {
		if item.Name == name {
			entry = item
			break
		}
	}
	if entry == nil {
		l.track(name)
		entry = &sessionRecord{artifactGroup: artifactGroup{Name: name, StopID: stopID, Round: round}, Runtime: ev.Runtime}
		j.View["sessions"] = append(items, entry)
	}
	if review != nil {
		entry.Phase, entry.ReviewID, entry.Attempt = "resolution", review.ID, review.Number
		review.Session = name
	} else {
		entry.Phase, entry.AnalysisAttempt = "analysis", analysis
	}
	entry.Status, entry.ModelCalls, entry.ToolCalls = ev.Status, ev.ModelCalls, ev.ToolCalls
	entry.InputTokens, entry.OutputTokens = ev.InputTokens, ev.OutputTokens
	return j.Save()
}

// A missing observation omits the field. An observed deletion is JSON null.
type ObservedEntry struct{ git.Stage }

func (e ObservedEntry) MarshalJSON() ([]byte, error) {
	if e.Stage == (git.Stage{}) {
		return []byte("null"), nil
	}
	return json.Marshal(e.Stage)
}

type Conflict struct {
	ID                    string            `json:"id"`
	Number                int               `json:"number"`
	Path                  string            `json:"path"`
	Round                 int               `json:"round"`
	StopID                string            `json:"stop_id"`
	Status                string            `json:"status"`
	Head                  string            `json:"head"`
	ReplayOID             string            `json:"replay_oid,omitempty"`
	Stages                map[int]git.Stage `json:"stages"`
	MarkerSize            int               `json:"marker_size"`
	WorktreePresent       bool              `json:"worktree_present"`
	InitialSHA256         string            `json:"initial_sha256,omitempty"`
	Evidence              Patch             `json:"evidence"`
	SelectedDiff          string            `json:"selected_diff,omitempty"`
	SelectedSHA256        string            `json:"selected_sha256,omitempty"`
	ReviewID              string            `json:"review_id,omitempty"`
	Proposal              string            `json:"proposal,omitempty"`
	Application           string            `json:"application,omitempty"`
	IndexEntry            *ObservedEntry    `json:"index_entry,omitempty"`
	IndexVerified         bool              `json:"index_verified,omitempty"`
	Integration           string            `json:"integration,omitempty"`
	IntegratedAt          time.Time         `json:"integrated_at,omitzero"`
	CommitOID             string            `json:"commit_oid,omitempty"`
	RawCommitOID          string            `json:"raw_commit_oid,omitempty"`
	Comparison            string            `json:"comparison,omitempty"`
	IntegratedEntry       *ObservedEntry    `json:"integrated_entry,omitempty"`
	IntegrationDiagnostic string            `json:"integration_diagnostic,omitempty"`
	IntegrationDiff       string            `json:"integration_diff,omitempty"`
}
type Patch struct {
	File     string `json:"file"`
	Kind     string `json:"kind"`
	Bytes    int    `json:"bytes"`
	Redacted bool   `json:"redacted"`
	SHA256   string `json:"sha256"`
}

func (j *Journal) NewConflict(path, stop, head string, round int) *Conflict {
	return &Conflict{ID: ID(), Number: len(j.conflicts) + 1, Path: path, StopID: stop, Head: head, Round: round, Status: "pending"}
}
func (j *Journal) AddConflict(c *Conflict) {
	j.conflicts = append(j.conflicts, c)
}
func (j *Journal) Conflicts() iter.Seq[*Conflict] {
	return slices.Values(j.conflicts)
}

func (l *RunLogs) RecordAnalysis(stopID string, attempt int, result *resolver.Analysis, action, guidance string, elapsed time.Duration, analysisErr, inputErr error) error {
	record := map[string]any{"attempt": attempt, "stop_id": stopID, "analysis": result, "decision": action, "terminal_user_instruction": guidance, "duration_ms": elapsed.Milliseconds()}
	if analysisErr != nil {
		record["error"] = analysisErr.Error()
	}
	if inputErr != nil {
		record["decision"] = "interrupted"
	}
	_, err := l.analyses.JSON(record)
	return err
}
