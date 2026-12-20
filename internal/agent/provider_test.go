// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"compress/gzip"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestTransportOptionsAndCredentialSelection(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			c, g, f, close := setup(t, provider, read("file.txt"), write("file.txt", "combined\n"), finish(.95))
			defer close()
			t.Setenv("OLLAMA_API_KEY", "ambient-must-not-be-used")
			t.Setenv("OPENAI_API_KEY", "wrong-ambient")
			t.Setenv("SELECTED_TOKEN", "selected-token")
			c.APIKeyEnv = "SELECTED_TOKEN"
			key := "explicit-key"
			c.APIKey = &key
			if provider == "openai" {
				c.RequestOptions = map[string]any{"temperature": .2, "n": 2, "chat_template_kwargs": map[string]any{"enable_thinking": false}}
			} else {
				c.RequestOptions = map[string]any{"options": map[string]any{"temperature": .2, "num_predict": 512}, "think": true, "keep_alive": "5m", "logprobs": true, "top_logprobs": 2}
			}
			r, e := runEngine(t, c, g)
			if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			for i, req := range f.requests {
				if f.auth[i] != "Bearer explicit-key" {
					t.Fatal(f.auth)
				}
				if provider == "openai" {
					if req["n"] != float64(2) || req["chat_template_kwargs"] == nil {
						t.Fatal(req)
					}
				} else {
					opts, _ := req["options"].(map[string]any)
					if req["think"] != true || opts["num_predict"] != float64(512) || req["keep_alive"] != "5m" {
						t.Fatal(req)
					}
				}
			}
			files, _ := filepath.Glob(filepath.Join(r.Directory, "*.jsonl"))
			if len(files) == 0 {
				t.Fatal("missing audit logs")
			}
			for _, p := range files {
				b, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(b), key) || strings.Contains(string(b), "wrong-ambient") {
					t.Fatal("credential persisted", p)
				}
			}
		})
	}
}
func TestTLSVerificationAndCustomCA(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		for _, trusted := range []bool{false, true} {
			t.Run(provider+map[bool]string{true: "-trusted", false: "-untrusted"}[trusted], func(t *testing.T) {
				c, g, _, close := setup(t, provider)
				close()
				f := &modelFixture{steps: []step{read("file.txt"), write("file.txt", "combined\n"), finish(.95)}}
				server := httptest.NewTLSServer(f)
				defer server.Close()
				c.Endpoint = server.URL + "/v1/chat/completions"
				if provider == "ollama" {
					c.Endpoint = server.URL + "/api/chat"
				}
				if trusted {
					cert, e := x509.ParseCertificate(server.TLS.Certificates[0].Certificate[0])
					if e != nil {
						t.Fatal(e)
					}
					path := filepath.Join(t.TempDir(), "ca.pem")
					if e = os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0600); e != nil {
						t.Fatal(e)
					}
					c.CABundle = &path
				}
				r, e := runEngine(t, c, g)
				if trusted && (e != nil || !r.Integrated) {
					t.Fatal(r, e)
				}
				if !trusted && (e == nil || r.Integrated) {
					t.Fatal("TLS bypassed", r, e)
				}
			})
		}
	}
}
func TestProductionTelemetryPolicy(t *testing.T) {
	var external atomic.Int32
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { external.Add(1); w.WriteHeader(200) }))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	t.Setenv("OTEL_TRACES_EXPORTER", "otlp")
	t.Setenv("GENKIT_TELEMETRY_SERVER", collector.URL)
	t.Setenv("GENKIT_ENV", "prod")
	c, g, _, close := setup(t, "openai", read("file.txt"), write("file.txt", "combined\n"), finish(.95))
	defer close()
	r, e := runEngine(t, c, g)
	if e != nil || !r.Integrated || external.Load() != 0 {
		t.Fatal(r, e, external.Load())
	}
	for _, setting := range []string{"GENKIT_ENV", "GENKIT_REFLECTION_ENABLED"} {
		t.Run(setting, func(t *testing.T) {
			value := "true"
			if setting == "GENKIT_ENV" {
				value = "dev"
			}
			t.Setenv(setting, value)
			c, g, f, close := setup(t, "openai", read("file.txt"))
			defer close()
			r, e := runEngine(t, c, g)
			if e == nil || r.Integrated || len(f.requests) != 0 || external.Load() != 0 {
				t.Fatal("unsafe initialization", r, e)
			}
		})
	}
}
func TestLargeOutputArtifactRetrieval(t *testing.T) {
	steps := []step{read("file.txt"), command(`awk 'BEGIN { for (i=0;i<1400000;i++) printf "x"; printf "LATE_EVIDENCE"; for (i=0;i<10000;i++) printf "y" }'`), {name: "read_artifact", args: map[string]any{"path": "command-000002.stdout", "offset": 1400000}}, write("file.txt", "combined\n"), finish(.95)}
	c, g, f, close := setup(t, "openai", steps...)
	defer close()
	c.ToolOutputBytes = 1024
	r, e := runEngine(t, c, g)
	if e != nil || !r.Integrated {
		t.Fatal(r, e)
	}
	raw := singleSessionFile(t, r.Directory, "stdout")
	if len(raw) != 1410013 {
		t.Fatal("retention length", len(raw))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	b, _ := json.Marshal(f.requests)
	if !strings.Contains(string(b), "LATE_EVIDENCE") {
		t.Fatal("retrieved evidence not in native message history")
	}
}
func TestMultiFileInvestigationAndSupportingEdit(t *testing.T) {
	c, g, _, close := setup(t, "openai")
	close()
	testutil.Must(t, g, "merge", "--abort")
	base := testutil.Must(t, g, "rev-parse", "feature~1")
	testutil.Must(t, g, "checkout", "-b", "base", base)
	testutil.Commit(t, g, "b.txt", "base\n", "base B")
	testutil.Must(t, g, "checkout", "-b", "left")
	testutil.Commit(t, g, "file.txt", "left A\n", "left A")
	testutil.Commit(t, g, "b.txt", "left B\n", "left B")
	testutil.Must(t, g, "checkout", "-b", "right", "base")
	testutil.Commit(t, g, "file.txt", "right A\n", "right A")
	testutil.Commit(t, g, "b.txt", "right B\n", "right B")
	fixture := &modelFixture{steps: []step{read("file.txt"), read("b.txt"), command("git log --oneline --all"), write("file.txt", "combined A\n"), write("b.txt", "combined B\n"), write("support.txt", "Both branch intentions are preserved.\n"), command("test -f support.txt"), finish(.95)}}
	server := httptest.NewServer(fixture)
	defer server.Close()
	c.Endpoint = server.URL + "/v1/chat/completions"
	en, e := engine.New(context.Background(), g, c, New(c))
	if e != nil {
		t.Fatal(e)
	}
	r, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "left"})
	if e != nil || !r.Integrated || r.ResolverCalls != 1 {
		t.Fatal(r, e)
	}
	if testutil.Must(t, g, "show", "HEAD:support.txt") != "Both branch intentions are preserved." {
		t.Fatal("supporting edit")
	}
}
func TestProviderProbeBothProtocols(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			var count atomic.Int32
			markerPattern := regexp.MustCompile(`ez-[a-f0-9]{32}`)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req map[string]any
				if json.NewDecoder(r.Body).Decode(&req) != nil {
					t.Error("bad probe JSON")
				}
				b, _ := json.Marshal(req)
				marker := markerPattern.FindString(string(b))
				current := count.Add(1)
				response := step{text: marker}
				if current == 2 {
					response = step{name: "compatibility_echo", args: map[string]any{"value": marker}}
					if provider == "ollama" {
						response.thinking = "Native probe reasoning"
					}
				}
				if provider == "ollama" && current == 3 {
					messages := req["messages"].([]any)
					assistant := messages[1].(map[string]any)
					toolResult := messages[2].(map[string]any)
					if assistant["thinking"] != "Native probe reasoning" || assistant["content"] != "" || toolResult["tool_name"] != "compatibility_echo" {
						t.Error("Native reasoning/tool history lost", messages)
					}
				}
				localFixture := &modelFixture{steps: []step{response}}
				body, _ := json.Marshal(req)
				r.Body = io.NopCloser(strings.NewReader(string(body)))
				localFixture.ServeHTTP(w, r)
			}))
			defer server.Close()
			c := config.Defaults()
			c.Provider = provider
			// A short key can also occur in public enum values.
			key := "a"
			c.APIKey = &key
			c.Model = "fixture-a"
			c.Endpoint = server.URL + "/v1/chat/completions"
			if provider == "ollama" {
				c.Endpoint = server.URL + "/api/chat"
			}
			report, problem := Probe(context.Background(), c)
			var result struct {
				Version                 int `json:"schema_version"`
				Provider, Model, Status string
				Checks                  []struct{ Name string }
			}
			if problem != nil || count.Load() != 3 || json.Unmarshal(report, &result) != nil ||
				result.Version != 1 || result.Provider != provider || result.Status != "compatible" ||
				result.Model != "fixture-<redacted>" || len(result.Checks) != 3 || result.Checks[0].Name != "chat" {
				t.Fatal(problem, count.Load(), string(report))
			}
		})
	}
}

func TestAnonymousProvidersNeverUseAmbientSDKCredentials(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			t.Setenv("OPENAI_API_KEY", "wrong-openai-key")
			t.Setenv("OLLAMA_API_KEY", "wrong-ollama-key")
			t.Setenv("NO_SELECTED_TOKEN", "")
			c, g, f, close := setup(t, provider, read("file.txt"), write("file.txt", "combined\n"), finish(.95))
			defer close()
			c.APIKeyEnv = "NO_SELECTED_TOKEN"
			r, e := runEngine(t, c, g)
			if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
			expected := ""
			if provider == "openai" {
				expected = "Bearer local-no-key"
			}
			for _, auth := range f.auth {
				if auth != expected {
					t.Fatal("ambient credential or reference sentinel mismatch", auth)
				}
			}
		})
	}
}
func TestNestedSummarizationCannotExceedActualRequestBudget(t *testing.T) {
	steps := []step{read("file.txt")}
	for i := 0; i < 16; i++ {
		steps = append(steps, command("printf evidence"))
	}
	steps = append(steps, write("file.txt", "combined\n"), finish(.95))
	c, g, f, close := setup(t, "openai", steps...)
	defer close()
	c.AgentMaxTurns = 20
	f.tokenInput = c.ModelContextTokens - c.ModelMaxOutputTokens + 1
	r, e := runEngine(t, c, g)
	if e == nil || r.Integrated || len(f.requests) != 20 || f.summaries < 1 {
		t.Fatal("nested requests bypassed budget", r, e, len(f.requests), f.summaries)
	}
	if problem := executionSummary(t, r.Directory).Outcome.Failure; problem == nil || problem.Code != "model_request_limit" {
		t.Fatal(problem)
	}
}

func TestProbeDistinguishesProviderTimeoutFromCancellation(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	for _, headers := range []bool{false, true} {
		t.Run(fmt.Sprintf("headers=%t", headers), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				if headers {
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			}))
			defer server.Close()
			c := config.Defaults()
			c.Model, c.Endpoint, c.Timeout = "fixture", server.URL, 0.2
			_, problem := Probe(t.Context(), c)
			if problem == nil || problem.Category != "provider" || problem.Code != "timeout" {
				t.Fatal(problem)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			_, problem = Probe(ctx, c)
			if problem == nil || problem.Code != "canceled" {
				t.Fatal(problem)
			}
		})
	}
}

func TestProviderHTTPFailuresAreSingleAttemptAndFiltered(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		for _, status := range []int{302, 401, 429, 500} {
			t.Run(provider+"/"+fmt.Sprint(status), func(t *testing.T) {
				c, _, f, close := setup(t, provider)
				defer close()
				secret := "fake-secret-never-persist"
				c.APIKey = &secret
				f.secret = secret
				f.status = status
				report, problem := Probe(context.Background(), c)
				if problem == nil || len(f.requests) != 1 || strings.Contains(string(report), secret) {
					t.Fatal(problem, len(f.requests), string(report))
				}
			})
		}
	}
}
func TestReferenceTokenOptionsAreNotRestrictedByAdapter(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		for _, kind := range []string{"larger", "null", "unbounded"} {
			if provider == "openai" && kind == "unbounded" {
				continue
			}
			t.Run(provider+"/"+kind, func(t *testing.T) {
				c, g, f, close := setup(t, provider, read("file.txt"), write("file.txt", "combined\n"), finish(.95))
				defer close()
				var expected any = c.ModelMaxOutputTokens + 1
				if kind == "null" {
					expected = nil
				}
				if kind == "unbounded" {
					expected = -1
				}
				key := "max_completion_tokens"
				if provider == "openai" {
					c.RequestOptions = map[string]any{key: expected}
				} else {
					key = "num_predict"
					c.RequestOptions = map[string]any{"options": map[string]any{key: expected, "num_ctx": c.ModelContextTokens + 1}}
				}
				r, e := runEngine(t, c, g)
				if e != nil || !r.Integrated {
					t.Fatal(r, e)
				}
				for _, request := range f.requests {
					options := request
					if provider == "ollama" {
						options = request["options"].(map[string]any)
					}
					value, exists := options[key]
					// Native Ollama omits null generation fields, matching the reference.
					if expected == nil && provider == "ollama" {
						if exists {
							t.Fatal("null not omitted", value)
						}
						continue
					}
					if !exists || fmt.Sprint(value) != fmt.Sprint(expected) {
						t.Fatal("reference option changed", key, value, expected)
					}
				}
			})
		}
	}
}

func TestReportedUsageIsEvidenceNotCustomTokenAdmission(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			c, g, f, close := setup(t, provider, read("file.txt"), write("file.txt", "combined\n"), finish(.95))
			defer close()
			f.tokenInput = c.ModelContextTokens + 1
			f.tokenOutput = c.ModelMaxOutputTokens + 1
			r, e := runEngine(t, c, g)
			if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
		})
	}
}

func TestRequestBytesAreNotTreatedAsTokens(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			c, g, f, close := setup(t, provider, read("file.txt"), write("file.txt", "combined\n"), finish(.95))
			defer close()
			c.ModelContextTokens = 4096
			c.ModelMaxOutputTokens = 512
			r, e := runEngine(t, c, g)
			if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
			data, e := json.Marshal(f.requests[0])
			if e != nil || len(data) <= c.ModelContextTokens-c.ModelMaxOutputTokens {
				t.Fatal("fixture did not exceed removed byte-to-token ceiling", len(data), e)
			}
		})
	}
}

// OpenRouter needs no provider branch: exercise its documented configuration
// through native Git loading, Genkit tools and real conflict admission.
func TestOpenRouterCompatibleConfiguration(t *testing.T) {
	for _, suffix := range []string{"/api/v1", "/api/v1/chat/completions"} {
		t.Run(suffix, func(t *testing.T) {
			t.Setenv("OPENROUTER_API_KEY", "fixture-router-token")
			t.Setenv("OPENAI_API_KEY", "fixture-wrong-token")
			c, g, f, close := setup(t, "openai", read("file.txt"), write("file.txt", "combined\n"), finish(.95))
			defer close()
			endpoint := strings.TrimSuffix(c.Endpoint, "/v1/chat/completions") + suffix
			for _, setting := range [][2]string{
				{"provider", "openai"}, {"model", "openai/gpt-4o-mini"},
				{"endpoint", endpoint}, {"apiKeyEnv", "OPENROUTER_API_KEY"},
				{"requestOptions", `{"max_completion_tokens":null,"max_tokens":8192,"provider":{"require_parameters":true}}`},
			} {
				testutil.Must(t, g, "config", "--local", "ez."+setting[0], setting[1])
			}
			var err error
			c, err = config.Load(context.Background(), g)
			if err != nil {
				t.Fatal(err)
			}
			r, err := runEngine(t, c, g)
			if err != nil || !r.Integrated {
				t.Fatal("compatible configuration failed")
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.requests) != 3 {
				t.Fatal("unexpected request count", len(f.requests))
			}
			for i, req := range f.requests {
				routing, _ := req["provider"].(map[string]any)
				completion, exists := req["max_completion_tokens"]
				if f.auth[i] != "Bearer fixture-router-token" || f.paths[i] != "/api/v1/chat/completions" || req["model"] != c.Model || req["max_tokens"] != float64(8192) || !exists || completion != nil || routing["require_parameters"] != true {
					t.Fatalf("OpenRouter wire configuration changed: path=%s model=%v max_tokens=%v completion=%v present=%t routing=%v credential_match=%t", f.paths[i], req["model"], req["max_tokens"], completion, exists, routing, f.auth[i] == "Bearer fixture-router-token")
				}
			}
			messages := f.requests[1]["messages"].([]any)
			matched := false
			for _, value := range messages {
				message := value.(map[string]any)
				if message["role"] == "tool" && message["tool_call_id"] == "call-1-0" {
					matched = true
				}
			}
			if !matched {
				t.Fatal("native tool result reference lost")
			}
			if testutil.Must(t, g, "show", "HEAD:file.txt") != "combined" {
				t.Fatal("proposal was not applied")
			}
			if err := filepath.WalkDir(r.Directory, func(path string, entry os.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				data, err := os.ReadFile(path)
				if strings.Contains(string(data), "fixture-router-token") || strings.Contains(string(data), "fixture-wrong-token") {
					t.Error("credential persisted in audit")
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIncompleteReplyLengthLimit(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	for provider, reply := range map[string]string{
		"openai": `{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":"partial"}}]}`,
		"ollama": `{"done":true,"done_reason":"length","message":{"role":"assistant","content":"partial"}}`,
	} {
		t.Run(provider, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if calls.Add(1) == 1 {
					http.Error(w, "context length exceeded", 400)
					return
				}
				_, _ = io.WriteString(w, reply)
			}))
			defer server.Close()
			c := config.Defaults()
			c.Provider, c.Endpoint, c.Model = provider, server.URL, "fixture"
			for _, code := range []string{"context_wall_exceeded", "response_truncated"} {
				_, problem := Probe(t.Context(), c)
				if problem == nil || problem.Code != code {
					t.Fatal(code, problem)
				}
			}
			g := testutil.Conflicted(t)
			before := testutil.Must(t, g, "ls-files", "-u")
			result, err := runEngine(t, c, g)
			if err == nil || result.Integrated || calls.Load() != 3 || testutil.Must(t, g, "ls-files", "-u") != before {
				t.Fatal(result, err, calls.Load())
			}
			problem := executionSummary(t, result.Directory).Outcome.Failure
			if problem == nil || problem.Category != "provider" || problem.Code != "response_truncated" {
				t.Fatal(problem)
			}
		})
	}
}

func TestProviderResponseLimitAfterDecompression(t *testing.T) {
	block := strings.Repeat(" ", 1<<20)
	for _, extra := range []int{0, 1} {
		t.Run(fmt.Sprint(maxModelResponseBytes+extra), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Encoding", "gzip")
				body := gzip.NewWriter(w)
				defer body.Close()
				_, _ = io.WriteString(body, "{}")
				for remaining := maxModelResponseBytes + extra - 2; remaining > 0; remaining -= len(block) {
					if _, err := io.WriteString(body, block[:min(remaining, len(block))]); err != nil {
						return
					}
				}
			}))
			defer server.Close()
			target, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			base := http.DefaultTransport.(*http.Transport).Clone()
			defer base.CloseIdleConnections()
			key := "test-key"
			s := &session{config: config.Config{Provider: "openai", AgentMaxTurns: 1, APIKey: &key}}
			transport := s.newTransport(base, target)
			request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL, strings.NewReader(`{"messages":[]}`))
			if err != nil {
				t.Fatal(err)
			}
			response, err := transport.RoundTrip(request)
			if extra > 0 {
				if response != nil || err == nil || !strings.Contains(err.Error(), "response exceeds the 16 MiB limit") || journal.Classify(s.failure()).Code != "response_too_large" {
					t.Fatalf("expected a terminal size error, got %v, %v", response, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.ContentLength != maxModelResponseBytes {
				t.Fatalf("unexpected response size: %d", response.ContentLength)
			}
		})
	}
}

func TestExplicitAnonymousProbeOmitsAuthorization(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "ambient")
	t.Setenv("LOCAL_MODEL_API_KEY", "ambient")
	t.Setenv("OLLAMA_API_KEY", "ambient")
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if _, exists := r.Header["Authorization"]; exists {
					t.Error("anonymous request included Authorization")
				}
				w.WriteHeader(http.StatusUnauthorized)
			}))
			defer server.Close()
			c := config.Defaults()
			c.Model, c.Provider, c.Endpoint, c.APIKeyEnv = "fixture", provider, server.URL, ""
			Probe(t.Context(), c)
			if calls.Load() != 1 {
				t.Fatal("expected one request to the local fixture")
			}
		})
	}
}
