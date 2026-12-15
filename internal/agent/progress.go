// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/firebase/genkit/go/ai"
)

func (s *session) phaseLabel() string {
	if s.analysisOnly {
		return "conflict analysis"
	}
	return "resolution proposal"
}

type toolActivity struct {
	running, completed string
}

var toolActivities = map[string]toolActivity{
	"read_conflict_version": {"Reading a conflict version", "Read a conflict version"},
	"read_artifact":         {"Reading saved evidence", "Read saved evidence"},
	"read_file":             {"Reading a worktree file", "Read a worktree file"},
	"list_files":            {"Listing worktree files", "Listed worktree files"},
	"search_files":          {"Searching worktree files", "Searched worktree files"},
	"write_file":            {"Editing a worktree file for the proposal", "Edited a worktree file"},
	"edit_file":             {"Editing a worktree file for the proposal", "Edited a worktree file"},
	"execute":               {"Running a diagnostic command", ""},
	"submit_analysis":       {"Checking the submitted conflict analysis", "Checked the submitted conflict analysis"},
	"request_arbitration":   {"Checking the arbitration request", "Received an arbitration decision"},
	"finish":                {"Checking the submitted resolution", "Checked the submitted resolution"},
}

// Display only registered tool labels and redacted paths.
func (s *session) runTool(ctx context.Context, p *ai.ToolParams, next ai.ToolNext) (*ai.MultipartToolResponse, error) {
	name := p.Request.Name
	activity, known := toolActivities[name]
	if !known {
		name = "filesystem tool"
		activity = toolActivity{"Running a filesystem tool", "Filesystem tool completed"}
	}
	s.report.Detail("  Tool %d: %s", s.executed, name)
	done := s.report.BeginTransient(ctx, activity.running)
	result, e := next(ctx, p)
	done()
	if e != nil {
		s.report.Info("  %s did not complete", activity.running)
	} else if name != "execute" {
		s.report.Detail("  %s", s.completedTool(name, activity.completed, p.Request.Input))
	}
	return result, e
}

func (s *session) completedTool(name, label string, input any) string {
	switch name {
	case "read_file", "write_file", "edit_file":
		args, _ := input.(map[string]any)
		path, _ := args["filePath"].(string)
		if path == "" {
			return label
		}
		if key := s.key(); key != "" {
			path = strings.ReplaceAll(path, key, "<redacted>")
		}
		return fmt.Sprintf("%s %q", strings.TrimSuffix(label, " a worktree file"), path)
	default:
		return label
	}
}

// Recognize exact read-only Git commands without interpreting shell syntax.
func diagnosticLabel(command string) string {
	switch strings.TrimSpace(command) {
	case "git status", "git status --short", "git status --porcelain":
		return "Git status"
	case "git diff", "git diff --stat", "git diff --check":
		return "Worktree diff inspection"
	case "git diff --cached", "git diff --staged":
		return "Staged diff inspection"
	default:
		return "Diagnostic command"
	}
}
