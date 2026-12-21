// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package journal

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/validation"
)

const (
	ApplicationStagingFailed string = "staging_failed"
	DecisionAutomaticRetry   string = "automatic_retry"
	StatusLowConfidence      string = "low_confidence"
)

type Review struct {
	artifactGroup
	Artifacts        *Journal           `json:"-"`
	Number           int                `json:"attempt"`
	ID               string             `json:"id"`
	DiffBaseOID      string             `json:"diff_base_oid"`
	ConflictIDs      []string           `json:"conflict_ids"`
	StartedAt        time.Time          `json:"started_at"`
	Application      string             `json:"application"`
	Session          string             `json:"session,omitempty"`
	Origin           string             `json:"origin,omitempty"`
	ParentReviewID   string             `json:"parent_review_id,omitempty"`
	ParentArtifacts  string             `json:"parent_artifacts,omitempty"`
	EditedPath       string             `json:"edited_path,omitempty"`
	DecisionSHA256   string             `json:"decision_sha256,omitempty"`
	DiagnosticSHA256 string             `json:"diagnostic_sha256,omitempty"`
	FeedbackFrom     string             `json:"feedback_from_review_id,omitempty"`
	Validation       *validation.Result `json:"validation,omitempty"`
	Paths            []string           `json:"paths,omitzero"`
	Decision         string             `json:"decision,omitempty"`
	DecidedAt        time.Time          `json:"decided_at,omitzero"`
	UserFeedback     *string            `json:"user_feedback,omitempty"`
	StagedAt         time.Time          `json:"staged_at,omitzero"`
	CaptureError     string             `json:"capture_error,omitempty"`
	Error            string             `json:"error,omitempty"`
}

func (j *Journal) reviews() []*Review {
	reviews, _ := j.View["reviews"].([]*Review)
	return reviews
}

func (j *Journal) ReviewCount() int { return len(j.reviews()) }

func (l *RunLogs) BeginReview(stopID string, round int, head string, conflicts []string) (*Review, error) {
	j := l.proposals.journal
	reviews := j.reviews()
	number := len(reviews) + 1
	name := fmt.Sprintf("proposal-%04d", number)
	child, err := j.Child(name)
	if err != nil {
		return nil, err
	}
	review := &Review{
		artifactGroup: artifactGroup{Name: name, StopID: stopID, Round: round, Status: "running"},
		Number:        number, Artifacts: child, ID: ID(), StartedAt: time.Now().UTC(),
		Application: "not_staged", DiffBaseOID: head, ConflictIDs: conflicts,
	}
	l.track(name)
	j.View["reviews"] = append(reviews, review)
	return review, nil
}

// SaveDecision publishes the filtered decision once. Compact encoding keeps
// its hash stable when the artifact becomes an inline JSONL value.
func (r *Review) SaveDecision(decision resolver.Decision) error {
	var value any = decision
	if r.Origin == "user_edit" {
		value = map[string]string{"origin": "user_edit", "parent_review_id": r.ParentReviewID, "edited_path": r.EditedPath}
	}
	data, err := FilterJSON(value, r.Artifacts.secrets...)
	if err != nil {
		return failure.Wrap(failure.Audit, "Cannot encode proposal decision", err)
	}
	digest, err := r.publishJSON("decision.json", data)
	if err != nil {
		return err
	}
	if r.Origin != "user_edit" {
		r.Origin = "model"
	}
	r.DecisionSHA256 = digest
	return nil
}

// SaveDiagnostic receives the already filtered resolver input. Filtering it
// a second time could change the text (for example inside a redaction marker).
func (r *Review) SaveDiagnostic(d validation.Diagnostic) error {
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	digest, err := r.publishJSON("validation.json", data)
	r.DiagnosticSHA256 = digest
	return err
}

func (r *Review) publishJSON(name string, data []byte) (string, error) {
	if int64(len(data)) > MetadataLimit {
		return "", failure.New(failure.Audit, name+" exceeds the audit reader limit")
	}
	if err := r.Artifacts.publish(name, data); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

// VerifyDecision binds the captured file to the decision originally published.
func (r *Review) VerifyDecision(digest [32]byte) error {
	if fmt.Sprintf("%x", digest) != r.DecisionSHA256 {
		return failure.New(failure.Audit, "Proposal decision changed before capture")
	}
	return nil
}

// Keep previews only as fallback for missing proposal streams. Rendering and
// retry guidance still have the complete in-memory result.
func (r *Review) Check(check validation.Result) {
	if check.StdoutAvailable {
		check.StdoutPreview = ""
		check.StdoutPreviewTruncated = false
	}
	if check.StderrAvailable {
		check.StderrPreview = ""
		check.StderrPreviewTruncated = false
	}
	r.Validation = &check
}

func (r *Review) Staged() bool { return r.Application == "staged" }
func (r *Review) Incomplete() bool {
	return r.Application == ApplicationStagingFailed || r.CaptureError != ""
}

func (r *Review) Decide(action string) {
	r.Decision, r.DecidedAt = action, time.Now().UTC()
	if action == DecisionAutomaticRetry {
		r.Status = "check_failed"
	}
}

func (r *Review) Failed(status, message string) {
	if r.Status != StatusLowConfidence || status != "failed" {
		r.Status = status
	}
	r.Error = message
}

func (r *Review) Applied(paths []string, conflicts map[string]*Conflict) {
	r.Status, r.Application = "applied", "staged"
	r.StagedAt, r.Paths = time.Now().UTC(), paths
	for _, c := range conflicts {
		c.Status, c.Application, c.Proposal = r.Status, r.Application, r.Name
	}
}
