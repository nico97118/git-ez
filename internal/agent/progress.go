// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package agent

import "fmt"

func (s *session) modelProgress() string {
	if !s.interactive {
		return "Waiting for model response"
	}
	phase := "resolution proposal"
	if s.analysisOnly {
		phase = "conflict analysis"
	}
	return fmt.Sprintf("Waiting for %s (%s) — %s", s.config.Model, s.config.Provider, phase)
}

// These labels describe registered tools without exposing their inputs or results.
var toolActivities = map[string]string{
	"read_conflict_version": "Reading a conflict version",
	"read_artifact":         "Reading saved evidence",
	"read_file":             "Reading a worktree file",
	"list_files":            "Listing worktree files",
	"search_files":          "Searching worktree files",
	"write_file":            "Editing a worktree file for the proposal",
	"edit_file":             "Editing a worktree file for the proposal",
	"execute":               "Running a diagnostic command",
	"submit_analysis":       "Checking the submitted conflict analysis",
	"finish":                "Checking the submitted resolution",
}
