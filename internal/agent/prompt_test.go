// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestProviderReceivesOperationPrompts(t *testing.T) {
	contexts := []struct {
		operation, objective, evidence string
	}{
		{"merge", "Merge the incoming changes into the current branch.", "theirs is the merge target"},
		{"rebase", "Replay the current source commit on the accumulated rebased history.", "at REBASE_HEAD"},
		{"cherry-pick", "Apply the selected commit's change to the current branch.", "theirs is the selected commit"},
		{"revert", "Apply the inverse of the selected commit while preserving later work.", "base is the commit being reverted"},
		{"stash-pop", "Apply the stashed worktree changes to the current checkout.", "base is the stash's original HEAD"},
		{"resolve", "Resolve the existing index conflicts from their base, ours, and theirs", "Infer their roles from the available Git evidence"},
	}
	for _, provider := range []string{"openai", "ollama"} {
		for _, tc := range contexts {
			t.Run(provider+"/"+tc.operation, func(t *testing.T) {
				c, g, model, closeServer := setup(t, provider,
					submitAnalysis(""), read("file.txt"), write("file.txt", "combined\n"), finish(.95))
				defer closeServer()

				q := engine.Request{Operation: tc.operation, Interactive: true}
				if tc.operation != "resolve" {
					testutil.Must(t, g, "merge", "--abort")
				}
				switch tc.operation {
				case "merge", "rebase", "cherry-pick":
					q.Target = "feature"
				case "revert":
					q.Target = testutil.Must(t, g, "rev-parse", "HEAD")
					testutil.Commit(t, g, "file.txt", "later change\n", "later change")
				case "stash-pop":
					testutil.Write(t, g, "file.txt", "stashed\n")
					testutil.Must(t, g, "stash", "push")
					testutil.Commit(t, g, "file.txt", "later change\n", "later change")
				}
				en, err := engine.New(context.Background(), g, c, New(c))
				if err != nil {
					t.Fatal(err)
				}
				en.In = strings.NewReader("\na\n")
				r, err := en.Run(context.Background(), q)
				if err != nil || r.ResolverCalls != 1 || testutil.Must(t, g, "ls-files", "--unmerged") != "" {
					t.Fatalf("operation did not reach both phases and stage the proposal: %+v, %v", r, err)
				}

				model.mu.Lock()
				defer model.mu.Unlock()
				if len(model.requests) != 4 {
					t.Fatalf("got %d model requests, want 4", len(model.requests))
				}
				for i, request := range model.requests {
					system := systemPromptFromRequest(t, request)
					if strings.Count(system, tc.objective) != 1 || !strings.Contains(system, tc.evidence) ||
						!strings.Contains(system, `"operation":"`+tc.operation+`"`) || strings.Contains(system, gitContextSlot) {
						t.Fatalf("request %d lost the selected Git context: %q", i+1, system)
					}
					for _, other := range contexts {
						if other.operation != tc.operation && strings.Contains(system, other.objective) {
							t.Errorf("request %d also contains the %s objective", i+1, other.operation)
						}
					}
					if hasRebaseBase := strings.Contains(system, `"rebase_base_sha":`); hasRebaseBase != (tc.operation == "rebase") {
						t.Fatalf("request %d: rebase base metadata must appear only for rebase", i+1)
					}
					isAnalysis := strings.Contains(system, "Submit your result with submit_analysis") &&
						strings.Contains(system, "without editing files")
					isResolution := strings.Contains(system, "call finish ALONE") &&
						strings.Contains(system, "The orchestrator owns the Git lifecycle.")
					if isAnalysis != (i == 0) || isResolution != (i != 0) {
						t.Fatalf("request %d sent the wrong phase instructions: %q", i+1, system)
					}
				}
			})
		}
	}
}

func systemPromptFromRequest(t *testing.T, request map[string]any) string {
	t.Helper()
	messages, ok := request["messages"].([]any)
	if !ok {
		t.Fatal("model request has no messages")
	}
	var prompt strings.Builder
	for _, raw := range messages {
		message := raw.(map[string]any)
		if message["role"] != "system" {
			continue
		}
		switch content := message["content"].(type) {
		case string:
			prompt.WriteString(content)
		case []any:
			for _, rawPart := range content {
				part := rawPart.(map[string]any)
				if part["type"] == "text" {
					prompt.WriteString(part["text"].(string))
				}
			}
		}
		prompt.WriteByte('\n')
	}
	if strings.TrimSpace(prompt.String()) != "" {
		return prompt.String()
	}
	wire, _ := json.Marshal(messages)
	t.Fatalf("model request has no system prompt: %s", wire)
	return ""
}

func TestUnknownOperationUsesGenericIndexContext(t *testing.T) {
	for _, analyzing := range []bool{false, true} {
		if promptInstructions("unknown operation", analyzing) != promptInstructions("resolve", analyzing) {
			t.Fatal("unknown operation should receive the generic index context")
		}
	}
}
