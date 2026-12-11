// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/resolver"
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
			en.In = strings.NewReader("\n\n1\ng\nNever allow a waiver\nv\nr\nRefine the proposal\na\n")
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

func TestPreliminaryArbitrationUsesTheResolutionPrompt(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		for _, abandon := range []bool{false, true} {
			mode := "answer"
			if abandon {
				mode = "abandon"
			}
			t.Run(provider+"/"+mode, func(t *testing.T) {
				analysis := submitAnalysis("Which inventory policy applies?")
				delete(analysis.args, "strategy")
				analysis.args["arbitration"].(map[string]any)["kind"] = "undetermined_intent"
				c, g, model, closeServer := setup(t, provider,
					analysis, arbitrationQuestion("Allow a waiver?"), read("file.txt"),
					write("file.txt", "combined\n"), finish(.95))
				defer closeServer()
				testutil.Must(t, g, "merge", "--abort")
				en, err := engine.New(context.Background(), g, c, New(c))
				if err != nil {
					t.Fatal(err)
				}
				input := "\np\n1\ng\nNever allow a waiver\na\n"
				if abandon {
					input = "q\n"
				}
				var out bytes.Buffer
				en.Err = &out
				en.In = strings.NewReader(input)
				result, err := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "feature", Interactive: true})
				model.mu.Lock()
				defer model.mu.Unlock()
				if abandon {
					if err == nil || result.Integrated || result.ResolverCalls != 0 || len(model.requests) != 1 {
						t.Fatalf("abandonment started resolution: %+v, %v", result, err)
					}
				} else {
					if err != nil || !result.Integrated || len(model.requests) != 5 {
						t.Fatalf("unexpected result %+v, %v\n%s", result, err, &out)
					}
					checkArbitrationKindSchema(t, model.requests[1], "request_arbitration", "kind")
					wire, _ := json.Marshal(model.requests[1]["messages"])
					if !bytes.Contains(wire, []byte("Keep strict inventory")) || strings.Count(out.String(), "Arbitration choice:") != 4 {
						t.Fatalf("preliminary decision lost or prompt bypassed: %s", &out)
					}
				}
				checkArbitrationKindSchema(t, model.requests[0], "submit_analysis", "arbitration", "kind")
				raw, err := os.ReadFile(filepath.Join(result.Directory, "run.json"))
				if err != nil {
					t.Fatal(err)
				}
				var run struct {
					Arbitrations []struct {
						Origin      string `json:"origin"`
						Disposition string `json:"disposition"`
					} `json:"arbitrations"`
				}
				if err = json.Unmarshal(raw, &run); err != nil {
					t.Fatal(err)
				}
				if abandon {
					if len(run.Arbitrations) != 1 || run.Arbitrations[0].Origin != "analysis" || run.Arbitrations[0].Disposition != "abandoned" {
						t.Fatal(run.Arbitrations)
					}
				} else if len(run.Arbitrations) != 2 || run.Arbitrations[0].Origin != "analysis" || run.Arbitrations[1].Origin != "resolution" {
					t.Fatal(run.Arbitrations)
				}
			})
		}
	}
}

func checkArbitrationKindSchema(t *testing.T, request map[string]any, toolName string, path ...string) {
	t.Helper()
	type schema struct {
		Properties map[string]schema
		Enum       []resolver.ArbitrationKind
	}
	var tools []struct {
		Function struct {
			Name       string
			Parameters schema
		}
	}
	wire, err := json.Marshal(request["tools"])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(wire, &tools); err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Function.Name != toolName {
			continue
		}
		field := tool.Function.Parameters
		for _, name := range path {
			field = field.Properties[name]
		}
		want := []resolver.ArbitrationKind{resolver.ConflictingIntents, resolver.UndeterminedIntent}
		if !slices.Equal(field.Enum, want) {
			t.Fatalf("%s %v enum = %v, want %v", toolName, path, field.Enum, want)
		}
		return
	}
	t.Fatalf("tool %q missing from model request", toolName)
}
