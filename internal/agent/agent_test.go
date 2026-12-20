// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/firebase/genkit/go/ai"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"

	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/sequence"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

type step struct {
	thinking string
	name     string
	args     map[string]any
	text     string
	batch    []step
}

func read(path string) step { return step{name: "read_file", args: map[string]any{"filePath": path}} }
func write(path, text string) step {
	return step{name: "write_file", args: map[string]any{"filePath": path, "content": text}}
}
func finish(confidence float64) step {
	return step{name: "finish", args: map[string]any{"rationale": "Preserved both branches and checked the project", "confidence": confidence}}
}
func command(text string) step { return step{name: "execute", args: map[string]any{"command": text}} }

type modelFixture struct {
	tokenInput, tokenOutput  int
	mu                       sync.Mutex
	steps                    []step
	requests                 []map[string]any
	auth, paths              []string
	summaries, index, status int
	delay                    time.Duration
	secret                   string
	wallAt, wallUntil        int
}

func (f *modelFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var input map[string]any
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		http.Error(w, "bad JSON", 400)
		return
	}
	if f.delay > 0 {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(f.delay):
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, input)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	f.paths = append(f.paths, r.URL.Path)
	raw, _ := json.Marshal(input)
	summarizing := strings.Contains(string(raw), "Summarize the following conversation concisely")
	if f.wallAt > 0 {
		number := len(f.requests)
		// Nested summarization requests are exempt: only main model requests
		// hit the wall, so the recovery itself can summarize.
		if !summarizing && number >= f.wallAt && (f.wallUntil == 0 || number <= f.wallUntil) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
				"message": "This model's maximum context length is 185000 tokens. However, your request requires 186000 tokens in the prompt and 1024 new tokens.",
				"type":    "invalid_request_error",
				"code":    "context_length_exceeded",
			}})
			return
		}
	}
	if f.status != 0 {
		http.Error(w, "provider echoes "+f.secret, f.status)
		return
	}
	next := step{text: "Stopped without finish"}
	if summarizing {
		f.summaries++
		next.text = "Historical evidence only. Both branch intents must be preserved. Continue investigating and edit unresolved files; finish alone."
	} else if f.index < len(f.steps) {
		next = f.steps[f.index]
		f.index++
	}
	batch := next.batch
	if next.name != "" {
		batch = []step{next}
	}
	calls := []any{}
	inputTokens, outputTokens := 10, 1
	if f.tokenInput > 0 {
		inputTokens = f.tokenInput
	}
	if f.tokenOutput > 0 {
		outputTokens = f.tokenOutput
	}
	if strings.HasSuffix(r.URL.Path, "/api/chat") {
		for _, s := range batch {
			calls = append(calls, map[string]any{"function": map[string]any{"name": s.name, "arguments": s.args}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "fixture", "done": true, "done_reason": "stop", "message": map[string]any{"role": "assistant", "content": next.text, "thinking": next.thinking, "tool_calls": calls}, "prompt_eval_count": inputTokens, "eval_count": outputTokens})
	} else {
		for _, s := range batch {
			args, _ := json.Marshal(s.args)
			calls = append(calls, map[string]any{"id": fmt.Sprintf("call-%d-%d", len(f.requests), len(calls)), "type": "function", "function": map[string]any{"name": s.name, "arguments": string(args)}})
		}
		reason := "stop"
		if len(calls) > 0 {
			reason = "tool_calls"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "local-fixture", "object": "chat.completion", "model": "fixture", "choices": []any{map[string]any{"index": 0, "finish_reason": reason, "message": map[string]any{"role": "assistant", "content": next.text, "tool_calls": calls}}}, "usage": map[string]any{"prompt_tokens": inputTokens, "completion_tokens": outputTokens, "total_tokens": inputTokens + outputTokens}})
	}
}
func setup(t *testing.T, provider string, steps ...step) (config.Config, git.Client, *modelFixture, func()) {
	t.Helper()
	fixture := &modelFixture{steps: steps}
	server := httptest.NewServer(fixture)
	c := config.Defaults()
	c.Model = "fixture"
	c.Provider = provider
	c.Endpoint = server.URL + "/v1/chat/completions"
	if provider == "ollama" {
		c.Endpoint = server.URL + "/api/chat"
	}
	g := testutil.Conflicted(t)
	g.Env = testutil.SetEnv(g.Env, "GIT_EDITOR", "true")
	return c, g, fixture, server.Close
}

func singleSessionFile(t *testing.T, dir, name string) []byte {
	t.Helper()
	return testutil.AuditFile(t, dir, "sessions.jsonl", "", name)
}

func runEngine(t *testing.T, c config.Config, g git.Client) (engine.Result, error) {
	t.Helper()
	testutil.Must(t, g, "merge", "--abort")
	en, e := engine.New(context.Background(), g, c, New(c))
	if e != nil {
		t.Fatal(e)
	}
	return en.Run(context.Background(), engine.Request{Operation: "merge", Target: "feature"})
}
func TestProductionProvidersExecuteNativeToolsThroughEngine(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			c, g, f, close := setup(t, provider, read("file.txt"), write("file.txt", "combined\n"), finish(.95))
			defer close()
			before := testutil.Must(t, g, "rev-parse", "HEAD")
			r, e := runEngine(t, c, g)
			if e != nil || !r.Integrated || r.ResolverCalls != 1 {
				t.Fatal(r, e)
			}
			if testutil.Must(t, g, "rev-parse", "HEAD^1") != before || testutil.Must(t, g, "status", "--porcelain") != "" {
				t.Fatal("engine topology/state")
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.requests) != 3 {
				t.Fatalf("native calls %d", len(f.requests))
			}
			for _, p := range f.paths {
				if provider == "ollama" && p != "/api/chat" || provider == "openai" && p != "/v1/chat/completions" {
					t.Fatal(p)
				}
			}
			singleSessionFile(t, r.Directory, "session.json")
		})
	}
}

func TestUnknownToolReturnsFeedbackAlongsideValidCall(t *testing.T) {
	for _, tc := range []struct{ provider, key, validID, unknownID string }{
		{"openai", "tool_call_id", "call-1-0", "call-1-1"},
		{"ollama", "tool_name", "execute", "bash"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			unknown := step{name: "bash", args: map[string]any{"command": "touch unexpected"}}
			c, g, model, close := setup(t, tc.provider,
				step{batch: []step{command("printf diagnostic"), unknown}},
				read("file.txt"), write("file.txt", "combined\n"), finish(.95))
			defer close()
			result, err := runEngine(t, c, g)
			if err != nil || !result.Integrated || result.ResolverCalls != 1 {
				t.Fatal(result, err)
			}
			if _, err := os.Stat(filepath.Join(g.Dir, "unexpected")); !os.IsNotExist(err) {
				t.Fatal("unknown tool ran as a shell command", err)
			}
			model.mu.Lock()
			defer model.mu.Unlock()
			if len(model.requests) != 4 {
				t.Fatalf("got %d model requests, want 4", len(model.requests))
			}
			outputs := map[string]string{}
			for _, raw := range model.requests[1]["messages"].([]any) {
				m := raw.(map[string]any)
				if m["role"] != "tool" {
					continue
				}
				id, _ := m[tc.key].(string)
				outputs[id], _ = m["content"].(string)
			}
			var feedback struct{ Error string }
			if len(outputs) != 2 || !strings.Contains(outputs[tc.validID], "diagnostic") ||
				json.Unmarshal([]byte(outputs[tc.unknownID]), &feedback) != nil || !strings.Contains(feedback.Error, "bash") {
				t.Fatal("missing or misattributed tool feedback", outputs)
			}
		})
	}
}

func TestTokenUsageIsAccumulatedIntoEvidenceAndResult(t *testing.T) {
	c, g, f, close := setup(t, "openai", read("file.txt"), write("file.txt", "combined\n"), finish(.95))
	defer close()
	f.mu.Lock()
	f.tokenInput = 25
	f.tokenOutput = 7
	f.mu.Unlock()
	r, e := runEngine(t, c, g)
	if e != nil || !r.Integrated {
		t.Fatal(r, e)
	}
	if r.TokensInput != 75 || r.TokensOutput != 21 {
		t.Fatal(r)
	}
	raw := singleSessionFile(t, r.Directory, "session.json")
	var summary map[string]any
	if e := json.Unmarshal(raw, &summary); e != nil {
		t.Fatal(e)
	}
	if summary["input_tokens"] != float64(75) || summary["output_tokens"] != float64(21) {
		t.Fatal(summary)
	}
}
func TestFinishErrorsAndFeedback(t *testing.T) {
	cases := map[string][]step{
		"missing": {{text: "All done"}}, "low-confidence": {read("file.txt"), write("file.txt", "combined\n"), finish(.1)},
		"marker-repair":         {read("file.txt"), write("file.txt", "<<<<<<< remains\n"), finish(.95), write("file.txt", "combined\n"), finish(.95)},
		"batched-repair":        {read("file.txt"), {batch: []step{write("file.txt", "combined\n"), finish(.95)}}, finish(.95)},
		"metadata-repair":       {read(".git/config"), read("file.txt"), write("file.txt", "combined\n"), finish(.95)},
		"no-edit":               {finish(.95)},
		"invalid-finish-repair": {read("file.txt"), write("file.txt", "combined\n"), {name: "finish", args: map[string]any{"rationale": "why", "confidence": "high"}}, finish(.95)},
		"extra-finish-repair":   {read("file.txt"), write("file.txt", "combined\n"), {name: "finish", args: map[string]any{"rationale": "why", "confidence": .95, "extra": true}}, finish(.95)},
	}
	for name, steps := range cases {
		t.Run(name, func(t *testing.T) {
			c, g, fixture, close := setup(t, "openai", steps...)
			defer close()
			r, e := runEngine(t, c, g)
			good := strings.HasSuffix(name, "repair")
			if good && (e != nil || !r.Integrated) {
				t.Fatal(r, e)
			}
			if !good && (e == nil || r.Integrated) {
				t.Fatal(r, e)
			}
			if name == "missing" && journal.Classify(e).Code != "no_verified_proposal" {
				t.Fatal(journal.Classify(e))
			}
			if name == "low-confidence" && !strings.Contains(e.Error(), "Resolver confidence below threshold") {
				t.Fatal("automatic acceptance should reject the proposal in the engine", e)
			}

			if name == "batched-repair" {
				fixture.mu.Lock()
				if len(fixture.requests) != 3 {
					fixture.mu.Unlock()
					t.Fatal("batched finish ended the session before the required standalone finish")
				}
				feedback, marshalErr := json.Marshal(fixture.requests[2]["messages"])
				fixture.mu.Unlock()
				if marshalErr != nil || !strings.Contains(string(feedback), "finish must be called alone") {
					t.Fatal("batched finish rejection did not reach the next model request", marshalErr, string(feedback))
				}
			}

			started, results := 0, 0
			for _, raw := range runAuditEvents(t, r.Directory) {
				var event map[string]any
				if err := json.Unmarshal(raw, &event); err != nil {
					t.Fatal(err)
				}
				if event["event"] == "tool_started" {
					started++
				}
				if event["event"] == "tool_result" {
					results++
				}
			}
			expected := 0
			for _, scripted := range steps {
				if scripted.name != "" {
					expected++
				}
				expected += len(scripted.batch)
			}
			if started != expected || started != results {
				t.Fatal("tool rejection/result evidence missing or duplicated", started, results)
			}
		})
	}
}
func TestHardBudgetsAndNoRetry(t *testing.T) {
	for _, kind := range []string{"models", "tools", "unknown", "429", "302"} {
		t.Run(kind, func(t *testing.T) {
			c, g, f, close := setup(t, "openai", read("file.txt"), write("file.txt", "combined\n"), finish(.95))
			defer close()
			expectedRequests := 1
			expectedTools := float64(0)
			var reason, limitCode string
			switch kind {
			case "models":
				c.AgentMaxTurns = 1
				expectedTools = 1
				reason = "Actual model request limit exceeded"
				limitCode = "model_request_limit"
			case "tools", "unknown":
				c.AgentMaxToolCalls = 1
				expectedRequests = 2
				expectedTools = 1
				reason = "Tool request budget exceeded"
				limitCode = "tool_request_limit"
				if kind == "unknown" {
					f.steps[0] = step{name: "unknown", args: map[string]any{}}
				}
			case "429":
				f.status = 429
			case "302":
				f.status = 302
			}
			// Match the engine's immutable target spelling in native conflict markers.
			testutil.Must(t, g, "merge", "--abort")
			native, nativeErr := g.Run(context.Background(), "merge", "--no-edit", testutil.Must(t, g, "rev-parse", "feature"))
			if nativeErr != nil || native.ExitCode == 0 {
				t.Fatal(native, nativeErr)
			}
			before := testutil.Must(t, g, "ls-files", "--stage")
			contents, err := os.ReadFile(g.Dir + "/file.txt")
			if err != nil {
				t.Fatal(err)
			}
			r, e := runEngine(t, c, g)
			if e == nil || r.Integrated {
				t.Fatal(r, e)
			}
			sessionRaw := singleSessionFile(t, r.Directory, "session.json")
			var session map[string]any
			if json.Unmarshal(sessionRaw, &session) != nil || session["status"] != "failed" {
				t.Fatal(string(sessionRaw))
			}
			if session["tool_calls"] != expectedTools {
				t.Fatal("wrong tool request count", session)
			}
			if reason != "" && !strings.Contains(string(sessionRaw), reason) {
				t.Fatal("wrong exhaustion reason", string(sessionRaw))
			}
			if limitCode != "" {
				problem := executionSummary(t, r.Directory).Outcome.Failure
				if problem == nil || problem.Category != "resolution" || problem.Code != limitCode {
					t.Fatal("wrong limit in execution summary", problem)
				}
			}
			after, err := os.ReadFile(g.Dir + "/file.txt")
			if err != nil || string(after) != string(contents) || testutil.Must(t, g, "ls-files", "--stage") != before {
				t.Fatal("failed attempt changed tracked conflict or index", err)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.requests) != expectedRequests {
				t.Fatal("budget/retry", len(f.requests))
			}
		})
	}
}
func TestForbiddenGitMutationAndManagedTimeout(t *testing.T) {
	for _, kind := range []string{"forbidden", "hidden-control", "timeout"} {
		t.Run(kind, func(t *testing.T) {
			call := command("git add file.txt")
			if kind == "hidden-control" {
				call = command("printf changed > .git/MERGE_HEAD")
			}
			if kind == "timeout" {
				call = command("printf partial; sleep 5")
				// Keep the default HTTP timeout for the scripted model.
				call.args["timeout"] = .2
			}
			steps := []step{call, read("file.txt"), write("file.txt", "combined\n"), finish(.95)}
			c, g, _, close := setup(t, "openai", steps...)
			defer close()
			r, e := runEngine(t, c, g)
			if kind == "hidden-control" {
				if e == nil || r.Integrated {
					t.Fatal(r, e)
				}
			} else if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
		})
	}
}
func TestCompressionRetainsMissionAndCountsNestedRequests(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			steps := []step{read("file.txt")}
			for i := 0; i < 16; i++ {
				steps = append(steps, command("printf investigate"))
			}
			steps = append(steps, write("file.txt", "combined\n"), finish(.95))
			if provider == "ollama" {
				steps[0].thinking = "Investigate evidence before resolving."
			}
			c, g, f, close := setup(t, provider, steps...)
			defer close()
			c.AgentMaxTurns = 60
			f.tokenInput = c.ModelContextTokens - c.ModelMaxOutputTokens + 1
			r, e := runEngine(t, c, g)
			if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			t.Logf("actual_model_calls=%d nested_summary_calls=%d scripted_tool_turns=%d", len(f.requests), f.summaries, len(steps))
			metrics := executionSummary(t, r.Directory)
			if metrics.LLM.ModelCalls != len(f.requests) || metrics.LLM.GenerationCalls != 1 || *metrics.LLM.Usage["input_tokens"].Value != int64(len(f.requests)*f.tokenInput) {
				t.Fatal("auxiliary usage missing or counted twice", metrics.LLM)
			}
			if f.summaries == 0 || len(f.requests) <= len(steps) {
				t.Fatal("nested summarization absent", f.summaries, len(f.requests))
			}
			for _, req := range f.requests {
				b, _ := json.Marshal(req["messages"])
				if !strings.Contains(string(b), "Authoritative engine mission") || !strings.Contains(string(b), "branch_sha") {
					t.Fatal("permanent mission lost")
				}
			}
			compressed := false
			for _, raw := range runAuditEvents(t, r.Directory) {
				var event map[string]any
				if e := json.Unmarshal(raw, &event); e != nil {
					t.Fatal(e)
				}
				if event["event"] == "context_compression" {
					compressed = true
				}
			}
			if !compressed {
				t.Fatal("native compression evidence was not retained")
			}

		})
	}
}

func TestProactiveCompressionIsAnnouncedInDefaultMode(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			steps := []step{read("file.txt")}
			for i := 0; i < 16; i++ {
				steps = append(steps, command("printf investigate"))
			}
			steps = append(steps, write("file.txt", "combined\n"), finish(.95))
			c, g, f, closeServer := setup(t, provider, steps...)
			defer closeServer()
			c.AgentMaxTurns = 60
			f.tokenInput = c.ModelContextTokens - c.ModelMaxOutputTokens + 1
			var progress bytes.Buffer
			adapter := New(c)
			adapter.Report = terminal.New(&progress, terminal.Default, "")
			testutil.Must(t, g, "merge", "--abort")
			en, e := engine.New(context.Background(), g, c, adapter)
			if e != nil {
				t.Fatal(e)
			}
			r, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "feature"})
			if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.summaries == 0 {
				t.Fatal("nested summarization absent", f.summaries)
			}
			out := progress.String()
			if !strings.Contains(out, "Compressing conversation history to fit the model context") {
				t.Fatal("proactive compression was not announced", out)
			}
		})
	}
}

func TestContextWallRecoveryShrinksSmallWindows(t *testing.T) {
	c := config.Defaults()
	c.Model = "fixture"
	c.ModelContextTokens, c.ModelMaxOutputTokens = 8192, 2048
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	r := newContextRecovery(c.ModelContextTokens, c.ModelMaxOutputTokens)
	for _, want := range []int{3072, 1536} {
		r.rejection.Store(&contextWallRejection{status: 400})
		if _, retry := r.next(true); !retry || r.trigger != want {
			t.Fatal(retry, r.trigger)
		}
	}
	for _, tc := range []struct {
		last  int64
		want  int
		retry bool
	}{{1000, 500, true}, {1, 6144, false}} {
		r := newContextRecovery(c.ModelContextTokens, c.ModelMaxOutputTokens)
		r.lastInput.Store(tc.last)
		r.rejection.Store(&contextWallRejection{status: 400})
		if _, retry := r.next(true); retry != tc.retry || r.trigger != tc.want {
			t.Fatal(tc, retry, r.trigger)
		}
	}
}

func TestContextWallRecoveryCompressesAndIntegrates(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		for _, window := range []int{8192, 262144} {
			t.Run(fmt.Sprintf("%s/%d", provider, window), func(t *testing.T) {
				// After the wall the model resumes: it retries the write (rejected
				// until the restarted session re-reads the file), re-reads, writes,
				// and finishes.
				steps := []step{read("file.txt"), write("file.txt", "combined\n"), read("file.txt"), write("file.txt", "combined\n"), finish(.95)}
				c, g, f, closeServer := setup(t, provider, steps...)
				defer closeServer()
				c.ModelContextTokens = window
				f.tokenInput = 180000
				if window == 8192 {
					c.ModelMaxOutputTokens = 2048
					f.tokenInput = 5000
				}
				f.wallAt, f.wallUntil = 2, 2
				r, e := runEngine(t, c, g)
				if e != nil || !r.Integrated {
					t.Fatal(r, e)
				}
				f.mu.Lock()
				defer f.mu.Unlock()
				if f.summaries < 1 {
					t.Fatal("no summarization after the context wall", f.summaries)
				}
				resent := false
				for _, req := range f.requests {
					b, _ := json.Marshal(req["messages"])
					if strings.Contains(string(b), "Historical evidence only") && strings.Contains(string(b), "Authoritative engine mission") {
						resent = true
					}
				}
				if !resent {
					t.Fatal("resent conversation lost the summary or the permanent mission")
				}
				recoveries, classified := 0, false
				for _, raw := range runAuditEvents(t, r.Directory) {
					var event map[string]any
					if e := json.Unmarshal(raw, &event); e != nil {
						t.Fatal(e)
					}
					data, _ := event["data"].(map[string]any)
					switch event["event"] {
					case "context_recovery":
						recoveries++
					case "model_http_failure":
						if data["classification"] == "context_too_long" && data["status_code"] == float64(400) {
							classified = true
						}
					}
				}
				if generations := executionSummary(t, r.Directory).LLM.GenerationCalls; generations != 2 {
					t.Fatal("expected one initial and one recovery generation", generations)
				}
				if recoveries != 1 || !classified {
					t.Fatal("context wall recovery evidence missing", recoveries, classified)
				}
			})
		}
	}
}

func TestContextWallExhaustionFailsWithAdvice(t *testing.T) {
	c, g, f, closeServer := setup(t, "openai", read("file.txt"), write("file.txt", "combined\n"), finish(.95))
	defer closeServer()
	c.ModelContextTokens = 262144
	f.tokenInput = 180000
	f.wallAt, f.wallUntil = 2, 0 // every request from the second on is too long
	r, e := runEngine(t, c, g)
	if e == nil || r.Integrated {
		t.Fatal(r, e)
	}
	chain := errorMessageChain(e)
	if problem := executionSummary(t, r.Directory).Outcome.Failure; problem == nil || problem.Code != "context_wall_exceeded" {
		t.Fatal(problem)
	}
	if !strings.Contains(chain, "context limit") || !strings.Contains(chain, "ez.modelContextTokens") {
		t.Fatal("actionable context wall advice missing", chain)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.summaries < 1 {
		t.Fatal("recovery summarization missing", f.summaries)
	}
	recoveries, classified := 0, false
	for _, raw := range runAuditEvents(t, r.Directory) {
		var event map[string]any
		if e := json.Unmarshal(raw, &event); e != nil {
			t.Fatal(e)
		}
		data, _ := event["data"].(map[string]any)
		switch event["event"] {
		case "context_recovery":
			recoveries++
		case "model_http_failure":
			if data["classification"] == "context_too_long" {
				classified = true
			}
		}
	}
	if recoveries != maxContextWallAttempts || !classified {
		t.Fatal("bounded recovery evidence missing", recoveries, classified)
	}
	raw := singleSessionFile(t, r.Directory, "session.json")
	var summary map[string]any
	if e := json.Unmarshal(raw, &summary); e != nil {
		t.Fatal(e)
	}
	errorText, _ := summary["error"].(string)
	if summary["status"] != "failed" || !strings.Contains(errorText, "ez.modelContextTokens") {
		t.Fatal("session audit lost the context wall diagnosis", summary)
	}
}

// errorMessageChain renders every message in an error chain, joined errors
// included, for assertions that must survive wrapping.
func errorMessageChain(err error) string {
	var parts []string
	seen := map[error]bool{}
	var walk func(error)
	walk = func(err error) {
		if err == nil || seen[err] {
			return
		}
		seen[err] = true
		parts = append(parts, err.Error())
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, cause := range joined.Unwrap() {
				walk(cause)
			}
			return
		}
		walk(errors.Unwrap(err))
	}
	walk(err)
	return strings.Join(parts, "\n")
}

func TestClassifyContextRejection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   bool
	}{
		{"vllm", 400, `{"error":{"message":"This model's maximum context length is 185000 tokens. However, your request requires 186000 tokens in the prompt and 1024 new tokens.","type":"invalid_request_error","code":"context_length_exceeded"}}`, true},
		{"openai", 400, `{"error":{"message":"This model's maximum context length is 32768 tokens. However, you requested 100 output tokens and your prompt contains at least 32769 input tokens","type":"invalid_request_error"}}`, true},
		{"anthropic", 400, `{"error":{"type":"invalid_request_error","message":"prompt is too long: 185000 tokens > 180000 maximum"}}`, true},
		{"ollama", 400, `{"error":"context length exceeded"}`, true},
		{"plain", 413, `Too many tokens in input`, true},
		{"tencent", 400, `{"error":{"message":"Input tokens exceeds the model's context limit","code":"400003"}}`, true},
		{"input limit", 400, `{"error":{"message":"The request is too large for the model's configured input limit of 128000 tokens"}}`, true},
		{"bedrock", 400, `{"message":"The number of input tokens exceeds maximum length."}`, true},
		{"deepinfra", 400, `{"error":"Requested input length 50000 exceeds maximum input length 32768"}`, true},
		{"novita", 400, `{"error":{"message":"Input (50000 tokens) is longer than the model's context length"}}`, true},
		{"tgi", 400, `{"error":"Your prompt (30000 tokens) + max_new_tokens (100) must be <= 32768."}`, true},
		{"litellm", 400, `{"error":{"message":"litellm.ContextWindowExceededError: Context window exceeded"}}`, true},
		{"zai", 400, `{"error":{"message":"Prompt exceeds max length","code":"1261"}}`, true},
		{"zai cjk", 400, `{"error":{"message":"Prompt 超长","code":"1261"}}`, true},
		{"configured size", 400, `{"error":{"type":"invalid_request_error","message":"prompt has 190000 tokens, but the configured context size is 200000 tokens"}}`, true},
		{"input range", 400, `{"error":{"message":"range of input length should be between 1 and 32768"}}`, true},
		{"limit of", 400, `{"error":{"message":"Your request exceeds the limit of 128000 tokens"}}`, true},
		{"nginx 413", 413, `<html><head><title>413 Request Entity Too Large</title></head><body>nginx</body></html>`, true},
		{"payload 413", 413, `Payload Too Large`, true},
		{"request too large", 400, `{"error":{"code":"request_too_large"}}`, true},
		{"other 400", 400, `{"error":{"message":"Invalid value for max_tokens","type":"invalid_request_error"}}`, false},
		{"server error", 500, `{"error":{"message":"This model's maximum context length is 185000 tokens","code":"context_length_exceeded"}}`, false},
		{"rate limit", 429, `{"error":{"message":"Too many tokens requested in a short window","type":"rate_limit_error"}}`, false},
		{"wording only", 400, `{"error":{"message":"Internal error while computing the context","type":"server_error"}}`, false},
		{"no body 400", 400, ``, true},
		{"no body 413", 413, "   \n\t", true},
		{"cohere output cap", 400, `{"error":{"message":"max_tokens must be less than the model maximum of 8192","type":"invalid"}}`, false},
		{"bedrock throttle 400", 400, `{"message":"Too many tokens, please wait before sending new requests."}`, false},
		{"rate limit 400", 400, `{"error":{"message":"rate limit exceeded for your plan","type":"rate_limit_error"}}`, false},
		{"no body 422", 422, ``, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyContextRejection(tc.status, []byte(tc.body)); (got != nil) != tc.want {
				t.Fatalf("classify = %+v, want matched=%t", got, tc.want)
			}
		})
	}
}

func TestAdapterCancellation(t *testing.T) {
	c, g, f, close := setup(t, "openai", read("file.txt"))
	defer close()
	f.delay = time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	parent := filepath.Join(t.TempDir(), "run")
	if e := os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	_, e := New(c).Resolve(ctx, resolver.Stop{Operation: "merge", Worktree: g.Dir, ArtifactDirectory: parent, Conflicts: []resolver.Conflict{{Path: "file.txt"}}})
	if e == nil {
		t.Fatal("cancellation ignored")
	}
}

func TestMain(m *testing.M) {
	_ = os.Setenv("GORACE", "atexit_sleep_ms=0")
	if len(os.Args) > 1 && os.Args[1] == sequence.Helper {
		os.Exit(sequence.Main(os.Args[2:]))
	}
	os.Exit(m.Run())
}

func TestCompressionUsesConfiguredContextAndOutputReservation(t *testing.T) {
	c := config.Defaults()
	c.ModelContextTokens = 64000
	c.ModelMaxOutputTokens = 4000
	s := newContextRecovery(c.ModelContextTokens, c.ModelMaxOutputTokens)
	ref := ai.NewModelRef("fixture", nil)
	compression := s.compression(ref)
	if compression.MaxInputTokens != 60000 || compression.MaxMessages != 0 || compression.TruncateToolResponses != nil || compression.MaxToolResponseChars != 0 {
		t.Fatalf("unexpected custom context policy: %+v", compression)
	}
	s.lastInput.Store(70000)
	s.rejection.Store(&contextWallRejection{status: 400})
	if _, retry := s.next(true); !retry || s.compression(ref).MaxInputTokens != 30000 {
		t.Fatal("recovery must lower the trigger even above the declared window")
	}
}

func TestNativeAgentAndEngineAgreeOnHintedEditsAndOpaqueSymlinks(t *testing.T) {
	c, g, _, closeServer := setup(t, "openai", read("file.txt"), write("file.txt", "combined\n"), read("support.txt"), write("support.txt", "new\n"), finish(.95))
	defer closeServer()
	testutil.Must(t, g, "merge", "--abort")
	testutil.Commit(t, g, "support.txt", "old\n", "Add support file")
	testutil.Must(t, g, "update-index", "--assume-unchanged", "support.txt")
	testutil.Must(t, g, "checkout", "feature")
	if err := os.Symlink("file.txt", filepath.Join(g.Dir, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	testutil.Must(t, g, "add", "alias.txt")
	testutil.Must(t, g, "commit", "-m", "Add unrelated symlink")
	testutil.Must(t, g, "checkout", "main")
	ctx := context.Background()
	en, err := engine.New(ctx, g, c, New(c))
	if err != nil {
		t.Fatal(err)
	}
	result, err := en.Run(ctx, engine.Request{Operation: "merge", Target: "feature"})
	if err != nil || !result.Integrated {
		t.Fatalf("expected the native agent proposal to integrate: %+v %v", result, err)
	}
	if got := testutil.Must(t, g, "show", "HEAD:support.txt"); got != "new" {
		t.Fatalf("hinted edit was omitted: %q", got)
	}
	if got := testutil.Must(t, g, "ls-tree", "HEAD", "alias.txt"); !strings.HasPrefix(got, "120000 ") {
		t.Fatalf("native symlink was not preserved: %s", got)
	}
}

func runAuditEvents(t *testing.T, directory string) [][]byte {
	t.Helper()
	return readAuditEvents(t, filepath.Join(directory, "events.jsonl"))
}

func readAuditEvents(t *testing.T, path string) [][]byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		t.Fatalf("Incomplete event log: %s", path)
	}
	lines := bytes.Split(raw[:len(raw)-1], []byte{'\n'})
	for i, line := range lines {
		var event struct {
			Sequence int `json:"sequence"`
		}
		if err := json.Unmarshal(line, &event); err != nil || event.Sequence != i+1 {
			t.Fatalf("Invalid event %d in %s: sequence %d, error %v", i+1, path, event.Sequence, err)
		}
	}
	return lines
}

func TestArbitrationStopsAndPreservesCurrentState(t *testing.T) {
	request := step{name: "request_arbitration", args: map[string]any{
		"kind": "conflicting_intents", "ours_intent": "Reject backorders",
		"theirs_intent": "Allow backorders", "reason": "The policies are mutually exclusive",
		"question": "Should backorders be allowed?",
	}}
	for _, provider := range []string{"openai", "ollama"} {
		for _, mode := range []string{"before_edit", "after_edit", "budget_exhausted", "batch", "invalid", "invalid_schema"} {
			t.Run(provider+"/"+mode, func(t *testing.T) {
				steps := []step{request}
				want := "arbitration_required"
				switch mode {
				case "after_edit":
					steps = []step{read("file.txt"), write("file.txt", "partial\n"), write("new.txt", "draft\n"), request}
				case "budget_exhausted":
					steps = []step{read("file.txt"), write("file.txt", "partial\n"), request}
				case "batch":
					steps = []step{{batch: []step{write("file.txt", "must not run\n"), finish(.99), request}}}
					want = "failed"
				case "invalid":
					steps = []step{read("file.txt"), write("file.txt", "partial\n"), {name: request.name, args: map[string]any{"kind": "invalid"}}}
					want = "failed"
				case "invalid_schema":
					bad := arbitrationQuestion("Allow backorders?")
					bad.args["unexpected"] = "invalid"
					steps = []step{command("printf diagnostic"), bad}
					want = "failed"
				}
				c, g, model, closeServer := setup(t, provider, append(steps, finish(.99))...)
				defer closeServer()
				if mode == "budget_exhausted" {
					c.AgentMaxToolCalls = 2
				}
				if mode == "invalid_schema" {
					// Another turn would trigger a summary before the next model call.
					model.tokenInput = c.ModelContextTokens - c.ModelMaxOutputTokens + 1
				}
				testutil.Must(t, g, "merge", "--abort")
				target := testutil.Must(t, g, "rev-parse", "feature")
				native, err := g.Run(context.Background(), "-c", "merge.conflictStyle=diff3", "merge", "--no-autostash", "--no-edit", target)
				if err != nil || native.ExitCode != 1 {
					t.Fatalf("expected native conflict: %+v, %v", native, err)
				}
				path := filepath.Join(g.Dir, "file.txt")
				marked, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				index := testutil.Must(t, g, "ls-files", "--stage")
				head := testutil.Must(t, g, "rev-parse", "HEAD")
				result, err := runEngine(t, c, g)
				if err == nil || result.Status != want || result.Integrated {
					t.Fatalf("unexpected result %+v, %v", result, err)
				}
				data, readErr := os.ReadFile(path)
				expected := marked
				if mode == "after_edit" || mode == "invalid" || mode == "budget_exhausted" {
					expected = []byte("partial\n")
				}
				if readErr != nil || !bytes.Equal(data, expected) || testutil.Must(t, g, "ls-files", "--stage") != index || testutil.Must(t, g, "rev-parse", "HEAD") != head {
					t.Fatalf("conflict changed: %q, %v", data, readErr)
				}
				if mode == "after_edit" {
					draft, err := os.ReadFile(filepath.Join(g.Dir, "new.txt"))
					if err != nil || string(draft) != "draft\n" {
						t.Fatalf("tool-created file changed: %q, %v", draft, err)
					}
				}
				model.mu.Lock()
				calls := len(model.requests)
				model.mu.Unlock()
				if calls != len(steps) {
					t.Fatalf("expected %d model requests, got %d", len(steps), calls)
				}
				if mode == "batch" {
					raw, err := os.ReadFile(filepath.Join(result.Directory, "events.jsonl"))
					if err != nil || bytes.Contains(raw, []byte(`"event":"tool_started"`)) {
						t.Fatalf("arbitration batch executed a tool: %s (%v)", raw, err)
					}
				}
			})
		}
	}
}

func TestRecoveryConsumesOnlyRetriableRejections(t *testing.T) {
	r := newContextRecovery(8192, 2048)
	rejection := &contextWallRejection{status: 400}
	r.rejection.Store(rejection)
	if w, retry := r.next(false); w != rejection || retry || r.wallAttempts != 0 {
		t.Fatal(w, retry)
	}
	if w, retry := r.next(true); w != nil || retry {
		t.Fatal("stale rejection")
	}
	for i := 0; i < maxContextWallAttempts; i++ {
		r.rejection.Store(rejection)
		before := r.trigger
		w, retry := r.next(true)
		if w != rejection || !retry || r.trigger <= 0 || r.trigger >= before {
			t.Fatal(w, retry)
		}
	}
	r.rejection.Store(rejection)
	if w, retry := r.next(true); w != rejection || retry {
		t.Fatal("exhausted recovery", w, retry)
	}
}
