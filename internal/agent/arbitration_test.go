// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func arbitrationQuestion(question string) step {
	return step{name: "request_arbitration", args: map[string]any{
		"kind": "conflicting_intents", "ours_intent": "Reject backorders",
		"theirs_intent": "Allow backorders", "reason": "The policies are mutually exclusive", "question": question,
		"options": []map[string]string{{"label": "Reject backorders", "instruction": "Keep strict inventory", "consequence": "Orders require available stock"}},
	}}
}

func TestInteractiveArbitrationResumesAndCarriesDecisionsIntoRevision(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			c, g, model, closeServer := setup(t, provider,
				submitAnalysis(""), read("file.txt"), write("file.txt", "partial\n"),
				arbitrationQuestion("Allow backorders?"), arbitrationQuestion("Allow a waiver?"),
				read("file.txt"), finish(.95), read("file.txt"), write("file.txt", "revised\n"), finish(.95))
			defer closeServer()
			testutil.Must(t, g, "merge", "--abort")
			en, err := engine.New(context.Background(), g, c, New(c))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			en.Err = &out
			en.In = strings.NewReader("\n\n1\ng\nNever allow a waiver\nr\nRefine the proposal\na\n")
			result, err := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "feature", Interactive: true})
			if err != nil || !result.Integrated || result.ResolverCalls != 2 {
				t.Fatalf("unexpected result %+v, %v\n%s", result, err, &out)
			}
			if !strings.Contains(out.String(), "+partial") || strings.Count(out.String(), "Human arbitration required") != 2 {
				t.Fatal(out.String())
			}
			model.mu.Lock()
			defer model.mu.Unlock()
			if len(model.requests) != 10 {
				t.Fatalf("expected 10 requests, got %d", len(model.requests))
			}
			for _, index := range []int{5, 7, 9} {
				messages, ok := model.requests[index]["messages"].([]any)
				if !ok || len(messages) == 0 {
					t.Fatalf("request %d lost its conversation", index+1)
				}
				decision, _ := messages[len(messages)-1].(map[string]any)
				wire, _ := json.Marshal(decision["content"])
				if decision["role"] != "user" {
					t.Fatalf("request %d lost terminal-user attribution: %v", index+1, decision["role"])
				}
				for _, instruction := range []string{"Keep strict inventory", "Never allow a waiver"} {
					if !bytes.Contains(wire, []byte(instruction)) {
						t.Fatalf("request %d lost %q", index+1, instruction)
					}
				}
			}
		})
	}
}

func TestInteractiveArbitrationDecisionSurvivesContextRecovery(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			c, g, model, closeServer := setup(t, provider,
				submitAnalysis(""), read("file.txt"), write("file.txt", "partial\n"),
				arbitrationQuestion("Allow backorders?"), read("file.txt"),
				write("file.txt", "combined\n"), finish(.95))
			defer closeServer()
			c.ModelContextTokens = 262144
			model.tokenInput = 180000
			model.wallAt, model.wallUntil = 5, 5
			testutil.Must(t, g, "merge", "--abort")
			en, err := engine.New(context.Background(), g, c, New(c))
			if err != nil {
				t.Fatal(err)
			}
			en.In = strings.NewReader("\ng\nNever allow backorders\na\n")
			result, err := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "feature", Interactive: true})
			if err != nil || !result.Integrated || result.ResolverCalls != 1 {
				t.Fatalf("unexpected result %+v, %v", result, err)
			}
			model.mu.Lock()
			defer model.mu.Unlock()
			if model.summaries == 0 {
				t.Fatal("no context compression during recovery")
			}
			recovered := false
			for i, request := range model.requests {
				wire, _ := json.Marshal(request["messages"])
				if !bytes.Contains(wire, []byte(contextWallRecoveryNote)) ||
					bytes.Contains(wire, []byte("Summarize the following conversation concisely")) {
					continue
				}
				recovered = true
				if !bytes.Contains(wire, []byte("Decisions confirmed by the terminal user")) ||
					!bytes.Contains(wire, []byte("Never allow backorders")) {
					t.Fatalf("recovered model request %d lost the authoritative terminal instruction", i+1)
				}
			}
			if !recovered {
				t.Fatal("no model request observed after context recovery")
			}
		})
	}
}
