// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package journal

import (
	"fmt"
	"time"

	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/validation"
)

type Review struct {
	artifactGroup
	Artifacts            *Journal           `json:"-"`
	Number               int                `json:"attempt"`
	ID                   string             `json:"id"`
	DiffBaseOID          string             `json:"diff_base_oid"`
	ConflictIDs          []string           `json:"conflict_ids"`
	StartedAt            time.Time          `json:"started_at"`
	Application          string             `json:"application"`
	Session              string             `json:"session,omitempty"`
	Origin               string             `json:"origin,omitempty"`
	ParentReviewID       string             `json:"parent_review_id,omitempty"`
	ParentArtifacts      string             `json:"parent_artifacts,omitempty"`
	EditedPath           string             `json:"edited_path,omitempty"`
	Resolution           *resolver.Decision `json:"resolution,omitempty"`
	Feedback             *string            `json:"feedback,omitempty"`
	ValidationDiagnostic *string            `json:"validation_diagnostic,omitempty"`
	Validation           *validation.Result `json:"validation,omitempty"`
	Paths                []string           `json:"paths,omitzero"`
	InheritedPaths       []string           `json:"inherited_paths,omitempty"`
	Decision             string             `json:"decision,omitempty"`
	DecidedAt            time.Time          `json:"decided_at,omitzero"`
	UserFeedback         *string            `json:"user_feedback,omitempty"`
	StagedAt             time.Time          `json:"staged_at,omitzero"`
	CaptureError         string             `json:"capture_error,omitempty"`
	Error                string             `json:"error,omitempty"`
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

func (r *Review) Staged() bool     { return r.Application == "staged" }
func (r *Review) Incomplete() bool { return r.Application == "staging_failed" || r.CaptureError != "" }

func (r *Review) Decide(action string) {
	r.Decision, r.DecidedAt = action, time.Now().UTC()
	if action == "automatic_retry" {
		r.Status = "check_failed"
	}
}

func (r *Review) Failed(status, message string) {
	if r.Status != "low_confidence" || status != "failed" {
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
