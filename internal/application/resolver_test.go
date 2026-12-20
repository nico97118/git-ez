// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestCLIResolvesUsingActualGenkitAdapter(t *testing.T) {
	for _, tc := range []struct {
		name   string
		manual bool
	}{
		{"integration", false},
		{"detached manual resolution without operation markers", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testCLIResolvesUsingActualGenkitAdapter(t, tc.manual)
		})
	}
}

func testCLIResolvesUsingActualGenkitAdapter(t *testing.T, manual bool) {
	t.Helper()
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input map[string]any
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			t.Error("invalid request")
		}
		calls++
		name := "read_file"
		args := map[string]any{"filePath": "file.txt"}
		if calls == 2 {
			name = "write_file"
			args["content"] = "combined\n"
		}
		if calls == 3 {
			name = "finish"
			args = map[string]any{"rationale": "hidden-reasoning authorization-secret", "confidence": .95}
		}
		payload, _ := json.Marshal(args)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "fixture", "object": "chat.completion", "model": "fixture", "choices": []any{map[string]any{"index": 0, "finish_reason": "tool_calls", "message": map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "tool", "type": "function", "function": map[string]any{"name": name, "arguments": string(payload)}}}}}}, "usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 1}})
	}))
	defer server.Close()
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--abort")
	t.Chdir(g.Dir)
	args := []string{"merge", "feature", "--assume-yes"}
	success := "Merge completed successfully."
	if manual {
		testutil.Must(t, g, "checkout", "--detach")
		conflict, err := g.Run(context.Background(), "merge", "--no-edit", "feature")
		if err != nil || conflict.ExitCode != 1 {
			t.Fatal(conflict, err)
		}
		testutil.Must(t, g, "merge", "--quit")
		args = []string{"resolve", "-y", "--verbose"}
		success = "Resolutions staged."
	}
	head := testutil.Must(t, g, "rev-parse", "HEAD")
	testutil.Must(t, g, "config", "ez.model", "fixture")
	testutil.Must(t, g, "config", "ez.endpoint", server.URL+"/v1/chat/completions")
	testutil.Must(t, g, "config", "ez.apiKey", "authorization-secret")
	var out, err bytes.Buffer
	code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &err}, application.Application{})
	if code != 0 || calls != 3 || !bytes.Contains(err.Bytes(), []byte(success)) || bytes.Contains(out.Bytes(), []byte("git-ez:")) {
		t.Fatal(code, calls, out.String(), err.String())
	}
	wantLines := []string{"Model: fixture (openai)", "Resolution attempt 1 · Preparing proposal"}
	details := []string{"Model for resolution proposal: fixture (openai)", `Read "file.txt"`, `Edited "file.txt"`, "Checked the submitted resolution"}
	if manual {
		wantLines = append(wantLines, details...)
		wantLines = append(wantLines, "Tool 1: read_file", "Reported tokens:", "Model request finished")
	} else {
		for _, detail := range details {
			if strings.Contains(err.String(), detail) {
				t.Fatal("standard output exposed verbose progress", detail, err.String())
			}
		}
	}
	for _, want := range wantLines {
		if !bytes.Contains(err.Bytes(), []byte(want)) {
			t.Fatal(want, err.String())
		}
	}
	for _, forbidden := range []string{"authorization-secret", "hidden-reasoning", "filePath", "combined", "Waiting for model response", "Applying or investigating resolution", "\x1b"} {
		if bytes.Contains(err.Bytes(), []byte(forbidden)) {
			t.Fatal("verbose exposed payload", err.String())
		}
	}

	if manual && (testutil.Must(t, g, "rev-parse", "HEAD") != head ||
		testutil.Must(t, g, "show", ":file.txt") != "combined" ||
		testutil.Must(t, g, "ls-files", "--unmerged") != "") {
		t.Fatal("expected staged resolution on the original detached HEAD")
	}
}

func TestFirstModelSetup(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	t.Setenv("LOCAL_MODEL_API_KEY", "")
	g := testutil.Repo(t)
	t.Chdir(g.Dir)
	var out, diag bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		diag.Reset()
		return cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{})
	}
	if code := run("probe", "--offline", "--format=json"); code != 2 || out.Len() != 0 ||
		!strings.Contains(diag.String(), "git config --local ez.model MODEL_ID") || !strings.Contains(diag.String(), "git ez probe --help") {
		t.Fatal(code, out.String(), diag.String())
	}
	if code := run("probe", "--help"); code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), "git ez probe --offline") {
		t.Fatal(code, out.String(), diag.String())
	}
	for _, cmd := range []string{"git config --local ez.provider ollama", "git config --local ez.model MODEL_ID"} {
		if !strings.Contains(out.String(), cmd) {
			t.Fatal("missing setup command", cmd)
		}
		testutil.Must(t, g, strings.Fields(strings.ReplaceAll(cmd, "MODEL_ID", "fixture"))[1:]...)
	}
	if code := run("probe", "--offline"); code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), "Model: fixture") ||
		!strings.Contains(out.String(), "Server: http://localhost:11434") || !strings.Contains(out.String(), "None found") {
		t.Fatal(code, out.String(), diag.String())
	}
}

func TestOfflineProbeReportsEffectiveSettingsWithoutRequests(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	g := testutil.Repo(t)
	t.Chdir(g.Dir)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	testutil.Must(t, g, "config", "ez.endpoint", server.URL+"/private-path/v1")
	testutil.Must(t, g, "config", "ez.requestOptions", "{\"private\":\"hidden-option\"}")
	for _, tc := range []struct{ source, detail, key string }{
		{"none", "FIXTURE_TOKEN is unset or empty", ""},
		{"environment", "Environment variable FIXTURE_TOKEN", "environment-secret"},
		{"git", "ez.apiKey overrides ez.apiKeyEnv", "inherited-secret"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			t.Setenv("FIXTURE_TOKEN", "environment-secret")
			if tc.source == "none" {
				t.Setenv("FIXTURE_TOKEN", "")
			}
			settings := "[ez]\napiKeyEnv = FIXTURE_TOKEN\n"
			if tc.source == "git" {
				settings += "apiKey = inherited-secret\n"
			}
			testutil.Write(t, g, ".git/fixture-global", settings)
			t.Setenv("GIT_CONFIG_GLOBAL", g.Dir+"/.git/fixture-global")
			testutil.Must(t, g, "config", "ez.model", "fixture\n\x1b"+tc.key)
			before := testutil.Must(t, g, "config", "--local", "--list")
			for _, format := range []string{"text", "json"} {
				var out, diag bytes.Buffer
				code := cli.RunCLI(t.Context(), []string{"probe", "--offline", "--format=" + format}, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{})
				if code != 0 || diag.Len() != 0 || calls.Load() != 0 || testutil.Must(t, g, "config", "--local", "--list") != before {
					t.Fatal(code, diag.String(), calls.Load())
				}
				for _, secret := range []string{"environment-secret", "inherited-secret", "private-path", "hidden-option", "\x1b"} {
					if strings.Contains(out.String(), secret) {
						t.Fatal("unexpected private or control data", format)
					}
				}
				if strings.Contains(out.String(), "FIXTURE_TOKEN") != (format == "text" && tc.source != "git") {
					t.Fatal("unexpected visibility of the environment variable name", format, tc.source)
				}
				if format == "text" {
					for _, want := range []string{server.URL, tc.detail, "No provider contacted", "git ez probe", "fixture\\n"} {
						if !strings.Contains(out.String(), want) {
							t.Fatal(want, out.String())
						}
					}
					continue
				}
				wantModel := "fixture\n\x1b"
				if tc.key != "" {
					wantModel += "<redacted>"
				}
				var report map[string]any
				if json.Unmarshal(out.Bytes(), &report) != nil || report["schema_version"] != float64(1) || report["mode"] != "offline" ||
					report["provider"] != "openai" || report["credential_source"] != tc.source || report["origin"] != server.URL ||
					report["model"] != wantModel || report["status"] != nil || report["checks"] != nil {
					t.Fatal(out.String())
				}
			}
		})
	}
}

func TestOfflineProbeHidesUnsafeCredentialNames(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	g := testutil.Repo(t)
	t.Chdir(g.Dir)
	testutil.Must(t, g, "config", "ez.model", "fixture")
	for _, name := range []string{"TOKEN\nServer: fake\x1b", "TOKEN_PRIVATE_VALUE"} {
		t.Setenv(name, "PRIVATE_VALUE")
		testutil.Must(t, g, "config", "ez.apiKeyEnv", name)
		var out, diag bytes.Buffer
		code := cli.RunCLI(t.Context(), []string{"probe", "--offline"}, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{})
		if code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), "Credential: Environment variable") ||
			strings.Contains(out.String(), "TOKEN") || strings.Contains(out.String(), "PRIVATE_VALUE") {
			t.Fatal("unsafe credential description", code)
		}
	}
}

func TestOfflineProbeChecksProviderSettings(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	t.Setenv("LOCAL_MODEL_API_KEY", "")
	g := testutil.Repo(t)
	t.Chdir(g.Dir)
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("offline check contacted the provider")
	}))
	defer server.Close()
	testutil.Must(t, g, "config", "ez.provider", "ollama")
	testutil.Must(t, g, "config", "ez.model", "fixture")
	testutil.Must(t, g, "config", "ez.endpoint", server.URL)
	testutil.Must(t, g, "config", "ez.caBundle", "private.pem")
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	for _, tc := range []struct{ name, bundle, options, setting string }{
		{"invalid CA", "private contents", `{}`, "ez.caBundle"},
		{"OpenRouter options", string(cert), `{"provider":{"require_parameters":true}}`, "ez.requestOptions"},
		{"wrong type", string(cert), `{"num_ctx":"private"}`, "ez.requestOptions"},
		{"sensitive option name", string(cert), `{"private":true}`, "ez.requestOptions"},
		{"valid", string(cert), `{"num_ctx":32768,"tags":["private"]}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.Write(t, g, "private.pem", tc.bundle)
			testutil.Must(t, g, "config", "ez.requestOptions", tc.options)
			for _, format := range []string{"text", "json"} {
				var out, diag bytes.Buffer
				code := cli.RunCLI(t.Context(), []string{"probe", "--offline", "--format=" + format}, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{})
				if tc.setting == "" {
					if code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), server.URL) {
						t.Fatal(code, out.String(), diag.String())
					}
				} else if code != 2 || out.Len() != 0 || !strings.Contains(diag.String(), tc.setting) {
					t.Fatal(code, out.String(), diag.String())
				}
				if strings.Contains(out.String()+diag.String(), "private") {
					t.Fatal("exposed private configuration")
				}
			}
		})
	}
}

func TestOfflineProbeChecksEndpointBeforeReporting(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	t.Setenv("LOCAL_MODEL_API_KEY", "")
	g := testutil.Repo(t)
	settings := g.Dir + "/.git/fixture-global"
	t.Setenv("GIT_CONFIG_GLOBAL", settings)
	t.Chdir(t.TempDir())
	testutil.Must(t, g, "config", "--file", settings, "ez.provider", "ollama")
	testutil.Must(t, g, "config", "--file", settings, "ez.model", "fixture")
	run := func(endpoint string, want int) string {
		t.Helper()
		if endpoint != "" {
			testutil.Must(t, g, "config", "--file", settings, "ez.endpoint", endpoint)
		}
		var out, diag bytes.Buffer
		code := cli.RunCLI(t.Context(), []string{"probe", "--offline"}, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{})
		if code != want || want != 0 && (out.Len() != 0 || !strings.Contains(diag.String(), "ez.endpoint") || strings.Contains(diag.String(), "private")) {
			t.Fatal(code, out.String(), diag.String())
		}
		return out.String()
	}
	if text := run("", 0); !strings.Contains(text, "Provider: ollama") || !strings.Contains(text, "Server: http://localhost:11434") {
		t.Fatal(text)
	}
	run("https://example.invalid/private/responses", 2)
	run("https://example.invalid:bad/private", 2)
	run("https://example.invalid:/private", 2)
	run("https://example.invalid:0/private", 2)
	run("https://example.invalid:1/private", 0)
	run("http://[::1]:65535/private", 0)
	run("http://[::1]:65536/private", 2)
	run("https://example.invalid:99999/private", 2)
}

func TestProbeRejectsInvalidConfigurationBeforeDispatch(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	g := testutil.Repo(t)
	t.Chdir(g.Dir)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	testutil.Must(t, g, "config", "ez.provider", "ollama")
	testutil.Write(t, g, "invalid.pem", "private-value")
	for _, tc := range []struct{ key, value, diagnostic string }{
		{"ez.endpoint", server.URL + "/private-value/responses", "ez.endpoint"},
		{"ez.endpoint", "http://127.0.0.1:99999/private-value", "ez.endpoint"},
		{"ez.caBundle", "invalid.pem", "ez.caBundle"},
		{"ez.requestOptions", `{"num_ctx":"private-value"}`, "ez.requestOptions"},
		{"ez.model", " ", "ez.model is required"},
		{"ez.requestOptions", "private-value", "ez.requestoptions"},
		{"ez.unsupported", "private-value", "ez.unsupported"},
	} {
		testutil.Must(t, g, "config", "ez.model", "fixture")
		testutil.Must(t, g, "config", "ez.endpoint", server.URL)
		testutil.Must(t, g, "config", tc.key, tc.value)
		for _, args := range [][]string{{"probe"}, {"probe", "--format=json"}, {"probe", "--offline"}, {"probe", "--offline", "--format=json"}} {
			var out, diag bytes.Buffer
			code := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{})
			if code != 2 || out.Len() != 0 || calls.Load() != 0 || !strings.Contains(diag.String(), tc.diagnostic) || strings.Contains(diag.String(), "private-value") {
				t.Fatal(tc.key, args, code, out.String(), diag.String(), calls.Load())
			}
		}
		testutil.Must(t, g, "config", "--unset", tc.key)
	}
}

func TestCLIProbeUsesNativeConfigurationAndJSONStdout(t *testing.T) {
	schemas := schemaDirectory(t)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	t.Setenv("OPENAI_API_KEY", "")
	g := testutil.Repo(t)
	testutil.Must(t, g, "config", "ez.model", "fixture")
	t.Chdir(g.Dir)
	var calls atomic.Int32
	var mismatchAt atomic.Int32
	markerPattern := regexp.MustCompile(`ez-[a-f0-9]{32}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		_ = json.NewDecoder(r.Body).Decode(&request)
		raw, _ := json.Marshal(request)
		marker := markerPattern.FindString(string(raw))
		call := calls.Add(1)
		if call == mismatchAt.Load() {
			marker = "incompatible"
		}
		message := map[string]any{"role": "assistant", "content": marker}
		reason := "stop"
		if call%3 == 2 {
			args, _ := json.Marshal(map[string]any{"value": marker})
			message["tool_calls"] = []any{map[string]any{"id": "echo", "type": "function", "function": map[string]any{"name": "compatibility_echo", "arguments": string(args)}}}
			reason = "tool_calls"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "probe", "model": "fixture", "object": "chat.completion", "choices": []any{map[string]any{"index": 0, "finish_reason": reason, "message": message}}, "usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 1}})
	}))
	defer server.Close()
	testutil.Must(t, g, "config", "ez.endpoint", server.URL+"/v1/chat/completions")
	var out, err bytes.Buffer
	code := cli.RunCLI(context.Background(), []string{"probe", "--format=json"}, "test", cli.Streams{Out: &out, Err: &err}, application.Application{})
	if code != 0 || calls.Load() != 3 || err.Len() != 0 {
		t.Fatal(code, out.String(), err.String())
	}
	checkReport := func(status string, count int) {
		t.Helper()
		checkPublishedJSON(t, schemas, "probe-live-v1", out.Bytes())
		var report map[string]any
		if json.Unmarshal(out.Bytes(), &report) != nil || report["status"] != status ||
			report["provider"] != "openai" || report["model"] != "fixture" || report["base_url"] != server.URL+"/v1" ||
			report["model_calls"] != float64(count) || report["mode"] != nil || (report["error"] != nil) != (status == "failed") {
			t.Fatal(out.String())
		}
		checks, ok := report["checks"].([]any)
		if !ok || len(checks) != count {
			t.Fatal(out.String())
		}
		names := []string{"chat", "tool_call", "tool_result_roundtrip"}
		for i, raw := range checks {
			check, ok := raw.(map[string]any)
			passed := status == "compatible" || i < count-1
			if !ok || check["name"] != names[i] || check["ok"] != passed {
				t.Fatal(out.String())
			}
		}
	}
	checkReport("compatible", 3)

	out.Reset()
	code = cli.RunCLI(context.Background(), []string{"probe"}, "test", cli.Streams{Out: &out, Err: &err}, application.Application{})
	if code != 0 || calls.Load() != 6 || !bytes.Contains(out.Bytes(), []byte("[OK] Native tool calling")) || !bytes.Contains(out.Bytes(), []byte("Conflict-resolution quality was not tested.")) || json.Valid(out.Bytes()) || err.Len() != 0 {
		t.Fatal(code, out.String(), err.String())
	}

	err.Reset()
	code = cli.RunCLI(context.Background(), []string{"probe", "--format=json"}, "test", cli.Streams{Out: failedProbeWriter{}, Err: &err}, application.Application{})
	if code != 2 || calls.Load() != 9 {
		t.Fatal("probe stdout failure status", code, calls.Load(), err.String())
	}
	err.Reset()
	code = cli.RunCLI(context.Background(), []string{"probe"}, "test", cli.Streams{Out: failedProbeWriter{}, Err: &err}, application.Application{})
	if code != 2 || calls.Load() != 12 {
		t.Fatal(code, calls.Load(), err.String())
	}
	// Probe also works outside a checkout, with native Git configuration.
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_0", "ez.model")
	t.Setenv("GIT_CONFIG_VALUE_0", "fixture")
	t.Setenv("GIT_CONFIG_KEY_1", "ez.endpoint")
	t.Setenv("GIT_CONFIG_VALUE_1", server.URL+"/v1/chat/completions")
	out.Reset()
	err.Reset()
	if code := cli.RunCLI(t.Context(), []string{"probe"}, "test", cli.Streams{Out: &out, Err: &err}, application.Application{}); code != 0 || calls.Load() != 15 {
		t.Fatal(code, calls.Load(), err.String())
	}
	for i, check := range []struct{ label, advice string }{
		{"Chat response", "Check ez.model"},
		{"Native tool calling", "support native tool calls"},
		{"Response after tool execution", "preserves tool calls and their results"},
	} {
		mismatchAt.Store(int32(i + 1))
		for _, args := range [][]string{{"probe"}, {"probe", "--format=json"}} {
			calls.Store(0)
			out.Reset()
			err.Reset()
			code = cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &err}, application.Application{})
			if code != 1 || err.Len() != 0 || calls.Load() != mismatchAt.Load() {
				t.Fatal(code, calls.Load(), out.String(), err.String())
			}
			if len(args) > 1 {
				checkReport("failed", i+1)
				if strings.Contains(out.String(), check.advice) {
					t.Fatal(out.String())
				}
			} else if !strings.Contains(out.String(), "[FAIL] "+check.label) || strings.Count(out.String(), "[NOT RUN]") != 2-i ||
				!strings.Contains(out.String(), check.advice) || strings.Contains(out.String(), "incompatible") {
				t.Fatal(out.String())
			}
		}
	}
}

type failedProbeWriter struct{}

func (failedProbeWriter) Write([]byte) (int, error) { return 0, errors.New("fixture output failure") }

func TestAuditConsultationDoesNotLoadModelConfiguration(t *testing.T) {
	t.Setenv("GENKIT_ENV", "dev")
	t.Setenv("GENKIT_REFLECTION_SERVER", "true")
	t.Setenv("OPENAI_API_KEY", "")
	g := testutil.Repo(t)
	testutil.Must(t, g, "config", "ez.provider", "unsupported")
	testutil.Must(t, g, "config", "ez.endpoint", "not a URL")
	var out, diagnostics bytes.Buffer
	t.Chdir(g.Dir)
	code := cli.RunCLI(context.Background(), []string{"audit", "list"}, "test", cli.Streams{Out: &out, Err: &diagnostics}, application.Application{})
	if code != 0 || !bytes.Contains(out.Bytes(), []byte("No audit runs")) {
		t.Fatal(code, out.String(), diagnostics.String())
	}
}

func TestProviderAdviceAcrossConflictAndProbe(t *testing.T) {
	schemas := schemaDirectory(t)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			var calls atomic.Int32
			var status atomic.Int32
			status.Store(http.StatusUnauthorized)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				code := int(status.Load())
				w.WriteHeader(code)
				switch code {
				case http.StatusOK:
					_, _ = w.Write([]byte("private response"))
				case http.StatusBadRequest:
					_, _ = w.Write([]byte(`{"error":"context length exceeded: private response"}`))
				case http.StatusRequestEntityTooLarge:
					// A gateway may reject the payload before it reaches the model.
					return
				default:
					_, _ = w.Write([]byte(`{"error":{"message":"private response","type":"fixture"}}`))
				}
			}))
			defer server.Close()
			g := testutil.Conflicted(t)
			t.Chdir(g.Dir)
			testutil.Must(t, g, "config", "ez.model", "fixture")
			testutil.Must(t, g, "config", "ez.provider", provider)
			testutil.Must(t, g, "config", "ez.endpoint", server.URL)
			testutil.Must(t, g, "config", "ez.apiKey", "private-key")
			unmerged := testutil.Must(t, g, "ls-files", "-u")
			run := func(want int, args ...string) (string, string) {
				t.Helper()
				var out, diag bytes.Buffer
				streams := cli.Streams{In: strings.NewReader("q\n"), Out: &out, Err: &diag}
				code := cli.RunCLI(t.Context(), args, "test", streams, application.Application{})
				if code != want || strings.Contains(out.String()+diag.String(), "private-key") || strings.Contains(out.String()+diag.String(), "private response") || strings.Contains(diag.String(), server.URL) {
					t.Fatal(args, code, out.String(), diag.String())
				}
				return out.String(), diag.String()
			}
			const advice = "Provider authentication failed. Check ez.apiKeyEnv"
			out, diag := run(1, "resolve")
			if out != "" || !strings.Contains(diag, "Conflict analysis failed.\n"+advice) || !strings.Contains(diag, "[r] Retry analysis") {
				t.Fatal(out, diag)
			}
			out, diag = run(1, "resolve", "-y", "--quiet")
			if out != "" || strings.Count(diag, advice) != 1 || testutil.Must(t, g, "ls-files", "-u") != unmerged {
				t.Fatal(out, diag)
			}
			out, _ = run(0, "audit", "show")
			if !strings.Contains(out, advice) {
				t.Fatal(out)
			}
			out, _ = run(0, "audit", "show", "--format=json")
			if !json.Valid([]byte(out)) || !strings.Contains(out, `"code":"authentication_failed"`) || strings.Contains(out, advice) {
				t.Fatal(out)
			}
			out, diag = run(1, "probe")
			if !strings.Contains(out, advice) || !strings.Contains(out, "HTTP status: 401") || strings.Contains(out, server.URL) || diag != "" {
				t.Fatal(out, diag)
			}
			out, diag = run(1, "probe", "--format=json")
			checkPublishedJSON(t, schemas, "probe-live-v1", []byte(out))
			if !strings.Contains(out, `"status_code":401`) || strings.Contains(out, advice) || diag != "" || calls.Load() != 4 {
				t.Fatal(out, diag, calls.Load())
			}
			status.Store(http.StatusOK)
			out, diag = run(1, "probe")
			if !strings.Contains(out, "invalid JSON. Check ez.endpoint") || diag != "" {
				t.Fatal(out, diag)
			}
			out, diag = run(1, "resolve", "-y")
			if out != "" || !strings.Contains(diag, "invalid JSON. Check ez.endpoint") || testutil.Must(t, g, "ls-files", "-u") != unmerged {
				t.Fatal(out, diag)
			}
			status.Store(http.StatusBadRequest)
			out, diag = run(1, "resolve", "-y")
			if out != "" || strings.Count(diag, "ez.modelContextTokens") != 1 || !strings.Contains(diag, "HTTP 400") {
				t.Fatal(out, diag)
			}
			status.Store(http.StatusRequestEntityTooLarge)
			out, diag = run(1, "probe")
			if !strings.Contains(out, "HTTP status: 413") || !strings.Contains(out, "request size limit") ||
				strings.Contains(out, "Lower ez.modelContextTokens") || diag != "" {
				t.Fatal(out, diag)
			}
			server.Close()
			out, diag = run(1, "resolve")
			if !strings.Contains(diag, "Cannot reach the model provider. Check ez.endpoint") || strings.Contains(diag, advice) {
				t.Fatal(out, diag)
			}
		})
	}
}
