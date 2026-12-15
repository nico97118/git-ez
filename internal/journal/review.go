// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package journal

import (
	"fmt"
	"time"
)

type Review struct {
	Number    int
	Name      string
	Artifacts *Journal
	Record    map[string]any
}

func (j *Journal) ReviewCount() int {
	reviews, _ := j.View["reviews"].([]any)
	return len(reviews)
}

// BeginReview allocates an artifact directory before registering the attempt.
// The caller owns the returned handle and saves the completed checkpoint.
func (j *Journal) BeginReview(stopID string, round int, head string, conflicts []string) (Review, error) {
	number := j.ReviewCount() + 1
	name := fmt.Sprintf("proposal-%04d", number)
	child, err := j.Child(name)
	if err != nil {
		return Review{}, err
	}
	record := map[string]any{
		"id": ID(), "round": round, "attempt": number, "stop_id": stopID,
		"status": "running", "started_at": time.Now().UTC(), "application": "not_staged",
		"diff_base_oid": head, "artifacts": name, "conflict_ids": conflicts,
	}
	reviews, _ := j.View["reviews"].([]any)
	j.View["reviews"] = append(reviews, record)
	return Review{Number: number, Name: name, Artifacts: child, Record: record}, nil
}
