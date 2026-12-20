// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func setupRepo(t *testing.T) git.Client {
	t.Helper()
	g := testutil.Repo(t)
	global := filepath.Join(t.TempDir(), "user.gitconfig")
	g.Env = testutil.SetEnv(g.Env, "GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("LOCAL_MODEL_API_KEY", "")
	t.Setenv("OPENROUTER_API_KEY", "")
	t.Chdir(g.Dir)
	return g
}

func setupAnswers(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

func setupCLI(t *testing.T, input string, want int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	s := cli.Streams{In: strings.NewReader(input), Out: &out, Err: &diag}
	code := cli.RunCLI(t.Context(), append([]string{"setup"}, args...), "test", s, application.Application{})
	text := diag.String() + out.String()
	if strings.Contains(text, "fixture-secret") || strings.Contains(text, "private-path") {
		t.Fatal("setup exposed a key or URL path")
	}
	if code != want {
		t.Fatalf("exit %d, want %d: %s", code, want, text)
	}
	return text
}

func TestSetupLocalAndGlobal(t *testing.T) {
	g := setupRepo(t)
	global := os.Getenv("GIT_CONFIG_GLOBAL")
	t.Chdir(t.TempDir())
	if text := setupCLI(t, "", 2); !strings.Contains(text, "setup --global") {
		t.Fatal(text)
	}
	if _, err := os.Stat(global); !os.IsNotExist(err) {
		t.Fatal("unexpected global write")
	}
	setupCLI(t, setupAnswers("3", "vendor/model", "s"), 0, "--global")
	if testutil.Must(t, g, "config", "--global", "ez.apiKeyEnv") != "OPENROUTER_API_KEY" ||
		testutil.Must(t, g, "config", "--global", "ez.model") != "vendor/model" {
		t.Fatal("wrong global defaults")
	}
	t.Chdir(g.Dir)
	testutil.Must(t, g, "config", "--global", "ez.requestOptions", `{"provider":{"require_parameters":true}}`)
	before := testutil.Must(t, g, "config", "--global", "--list")
	text := setupCLI(t, setupAnswers("1", "r", "first", "e", "m", "final", "s", "n"), 0, "--ui=plain")
	if !strings.Contains(text, "--local") || !strings.Contains(text, "Settings saved") ||
		testutil.Must(t, g, "config", "--global", "--list") != before ||
		testutil.Must(t, g, "config", "--local", "ez.model") != "final" ||
		testutil.Must(t, g, "config", "--local", "ez.endpoint") != "http://localhost:11434/api/chat" ||
		testutil.Must(t, g, "config", "--local", "ez.apiKeyEnv") != "LOCAL_MODEL_API_KEY" ||
		testutil.Must(t, g, "config", "--local", "ez.requestOptions") != "{}" {
		t.Fatal(text)
	}
	local := testutil.Must(t, g, "config", "--local", "--list")
	text = setupCLI(t, setupAnswers("", "new-global", "s"), 0, "--global")
	if strings.Contains(text, "localhost") || !strings.Contains(text, "vendor/model") ||
		testutil.Must(t, g, "config", "--local", "--list") != local ||
		testutil.Must(t, g, "config", "--global", "ez.model") != "new-global" ||
		testutil.Must(t, g, "config", "ez.model") != "final" {
		t.Fatal(text)
	}
}

func TestSetupStopsBeforeWriting(t *testing.T) {
	g := setupRepo(t)
	before := testutil.Must(t, g, "config", "--local", "--list")
	for _, input := range []string{
		"", setupAnswers("1", "model"), setupAnswers("1", "model", ""),
		setupAnswers("1", "model", "q"), setupAnswers("1", "model", "e", "s", "https://bad:port/private-path"),
		setupAnswers("2", "model", "e", "a", "e", "not-a-variable"),
	} {
		setupCLI(t, input, 130, "--ui=rich")
		if testutil.Must(t, g, "config", "--local", "--list") != before {
			t.Fatal("setup wrote before confirmation")
		}
	}
	testutil.Must(t, g, "config", "--global", "ez.apiKey", "fixture-secret")
	if text := setupCLI(t, setupAnswers("1", "model", "e", "a", "g", ""), 130); !strings.Contains(text, "API key") ||
		testutil.Must(t, g, "config", "--local", "--list") != before {
		t.Fatal(text)
	}
}

func TestSetupProbesOnlyOnExplicitConsent(t *testing.T) {
	g := setupRepo(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture-secret" {
			t.Error("wrong credential")
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	t.Setenv("FIXTURE_TOKEN", "fixture-secret")
	testutil.Must(t, g, "config", "--local", "ez.endpoint", "https://example.invalid/local")
	text := setupCLI(t, setupAnswers("2", "model", "e", "s", server.URL+"/private-path", "e", "FIXTURE_TOKEN", "s", ""), 0, "--global")
	if calls.Load() != 0 || !strings.Contains(text, "FIXTURE_TOKEN") {
		t.Fatal(text)
	}
	saved := testutil.Must(t, g, "config", "--global", "--list")
	if strings.Contains(saved, "fixture-secret") {
		t.Fatal("saved the token")
	}
	text = setupCLI(t, setupAnswers("", "updated", "s", "y"), 1, "--global")
	if calls.Load() != 1 || !strings.Contains(text, "HTTP status: 401") || !strings.Contains(text, "Settings kept.") || !strings.Contains(text, "git ez setup --global") ||
		testutil.Must(t, g, "config", "--global", "ez.model") != "updated" {
		t.Fatal(text)
	}
}

func TestSetupRejectsDuplicateBeforeChangingProvider(t *testing.T) {
	g := setupRepo(t)
	for _, name := range []string{"OLD_TOKEN", "OTHER_TOKEN"} {
		testutil.Must(t, g, "config", "--local", "--add", "ez.apiKeyEnv", name)
	}
	before := testutil.Must(t, g, "config", "--local", "--list")
	text := setupCLI(t, setupAnswers("1", "model", "s"), 2)
	if !strings.Contains(text, "ez.apiKeyEnv") || testutil.Must(t, g, "config", "--local", "--list") != before {
		t.Fatal(text)
	}
}

func TestSetupAuthenticationScopes(t *testing.T) {
	g := setupRepo(t)
	t.Setenv("LOCAL_MODEL_API_KEY", "ambient")
	t.Setenv("FIXTURE_TOKEN", "environment-secret")
	key := `fixture-secret#"\\;=`
	read := func(want string) {
		t.Helper()
		c, err := config.Load(t.Context(), g)
		if err != nil || c.ResolvedAPIKey(nil) != want {
			t.Fatal("wrong credential after setup", err)
		}
	}
	text := setupCLI(t, setupAnswers("1", "fixture", "e", "a", "g", key, "s", "n"), 0, "--global")
	if !strings.Contains(text, "plain text") || !strings.Contains(text, "recommended") {
		t.Fatal("expected clear storage warning and recommended default")
	}
	read(key)
	global, err := os.ReadFile(os.Getenv("GIT_CONFIG_GLOBAL"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(os.Getenv("GIT_CONFIG_GLOBAL"))
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("global credential is not owner-only")
	}

	// Keeping a global key for a model edit must not copy it into this repository.
	setupCLI(t, setupAnswers("", "local-model", "s", "n"), 0)
	if r, err := g.Run(t.Context(), "config", "--local", "--get", "ez.apiKey"); err != nil || r.ExitCode != 1 {
		t.Fatal("copied the inherited key")
	}
	read(key)
	text = setupCLI(t, setupAnswers("", "", "e", "a", "e", "FIXTURE_TOKEN", "s", "n"), 0)
	if !strings.Contains(text, "inherited") || strings.Contains(text, "environment-secret") {
		t.Fatal("unsafe inherited credential preview")
	}
	read("environment-secret")
	text = setupCLI(t, setupAnswers("", "", "e", "a", "n", "s", "n"), 0)
	if !strings.Contains(text, "No authentication") {
		t.Fatal("missing anonymous preview")
	}
	read("")
	after, err := os.ReadFile(os.Getenv("GIT_CONFIG_GLOBAL"))
	if err != nil || !bytes.Equal(global, after) {
		t.Fatal("local setup modified global credentials")
	}
}

func TestSetupConfirmsStoredKeyChanges(t *testing.T) {
	g := setupRepo(t)
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	setupCLI(t, setupAnswers("1", "fixture", "e", "a", "g", "fixture-secret-old", "s", "n"), 0)
	text := setupCLI(t, setupAnswers("", "", "e", "a", "g", "fixture-secret-new", "q"), 130)
	if !strings.Contains(text, "replace the stored key") || testutil.Must(t, g, "config", "ez.apiKey") != "fixture-secret-old" {
		t.Fatal("unconfirmed replacement")
	}
	setupCLI(t, setupAnswers("", "", "e", "a", "g", "fixture-secret-new", "s", "n"), 0)
	if testutil.Must(t, g, "config", "ez.apiKey") != "fixture-secret-new" {
		t.Fatal("missing replacement")
	}
	text = setupCLI(t, setupAnswers("", "", "e", "a", "n", "s", "n"), 0)
	if !strings.Contains(text, "clear the stored key") || testutil.Must(t, g, "config", "ez.apiKey") != "" {
		t.Fatal("key not cleared")
	}
	raw, err := os.ReadFile(trace)
	if err != nil || len(raw) == 0 || bytes.Contains(raw, []byte("fixture-secret")) {
		t.Fatal("Git trace missing or contains an API key")
	}
}

func TestSetupRespectsConfigLockAndOverrides(t *testing.T) {
	g := setupRepo(t)
	before := testutil.Must(t, g, "config", "--local", "--list")
	testutil.Write(t, g, ".git/config.lock", "owned by git")
	input := setupAnswers("1", "fixture", "e", "a", "g", "fixture-secret", "s", "y")
	setupCLI(t, input, 2)
	data, err := os.ReadFile(filepath.Join(g.Dir, ".git/config.lock"))
	if err != nil || string(data) != "owned by git" {
		t.Fatal("overwrote a lock")
	}
	if err := os.Remove(filepath.Join(g.Dir, ".git/config.lock")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "ez.apiKey")
	t.Setenv("GIT_CONFIG_VALUE_0", "fixture-secret-injected")
	setupCLI(t, input, 2)
	if testutil.Must(t, g, "config", "--local", "--list") != before {
		t.Fatal("partial save")
	}
}

func TestSetupRejectsIncludedKeyThatWouldOverrideSelection(t *testing.T) {
	g := setupRepo(t)
	testutil.Must(t, g, "config", "ez.model", "original")
	testutil.Write(t, g, ".git/credentials", "[ez]\napiKey = fixture-secret\n")
	testutil.Must(t, g, "config", "include.path", "credentials")
	before := testutil.Must(t, g, "config", "--local", "--list")
	text := setupCLI(t, setupAnswers("1", "model", "e", "a", "n", "s", "n"), 2)
	if !strings.Contains(text, "include") || testutil.Must(t, g, "config", "--local", "--list") != before {
		t.Fatal("an included credential could override the new server")
	}
}

func TestSetupKeepsLocalCredentialsWithTheirServer(t *testing.T) {
	g := setupRepo(t)
	const server = "https://first.example.invalid/v1"
	testutil.Must(t, g, "config", "--global", "ez.endpoint", server)
	testutil.Must(t, g, "config", "--global", "ez.model", "fixture")
	t.Setenv("MY_MODEL_TOKEN", "fixture-secret")
	setupCLI(t, setupAnswers("", "", "e", "a", "e", "MY_MODEL_TOKEN", "s", "n"), 0)
	testutil.Must(t, g, "config", "--global", "ez.endpoint", "https://second.example.invalid/v1")
	testutil.Must(t, g, "config", "--global", "ez.provider", "ollama")
	c, err := config.Load(t.Context(), g)
	if err != nil || c.Provider != "openai" || c.Endpoint != server || c.ResolvedAPIKey(nil) != "fixture-secret" {
		t.Fatal("global changes redirected a local credential", err)
	}

	// A custom server can have the same suggested variable as the last one.
	// Pressing Enter must not transfer the existing token.
	text := setupCLI(t, setupAnswers("", "", "e", "s", "https://third.example.invalid/v1", "e", ""), 130)
	if !strings.Contains(text, "environment variable name") || testutil.Must(t, g, "config", "ez.endpoint") != server {
		t.Fatal("accepted the previous server's variable implicitly")
	}
}

func TestSetupOllamaAutomaticLimits(t *testing.T) {
	g := setupRepo(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Options map[string]int
			Think   json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil ||
			body.Options["num_ctx"] != 32768 || body.Options["num_predict"] != 4096 || body.Think != nil {
			t.Error("expected limits from git-ez and model-default reasoning", err, body)
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	text := setupCLI(t, setupAnswers("1", "fixture", "e", "s", server.URL, "n", "e", "o", "32768", "4096", "", "s", "y"), 1)
	if calls.Load() != 1 || !strings.Contains(text, "Context window: 32768") ||
		!strings.Contains(text, "Reasoning: Model default") {
		t.Fatal(text)
	}
	if r, err := g.Run(t.Context(), "config", "--get", "ez.requestOptions"); err != nil || r.ExitCode != 1 {
		t.Fatal("automatic limits must work without request options")
	}
}

func TestSetupOllamaCustomOptions(t *testing.T) {
	g := setupRepo(t)
	const original = `{"num_ctx":16384,"reasoning":true,"options":{"num_ctx":8192,"num_predict":2048,"think":"low","temperature":0.25},"metadata":{"note":"fixture-secret","id":9007199254740993}}`
	testutil.Must(t, g, "config", "--global", "ez.provider", "ollama")
	testutil.Must(t, g, "config", "--global", "ez.model", "fixture")
	testutil.Must(t, g, "config", "--global", "ez.requestOptions", original)
	trace := filepath.Join(t.TempDir(), "git-trace")
	t.Setenv("GIT_TRACE", trace)
	text := setupCLI(t, setupAnswers("", "", "e", "o", "", "", "", "", "n"), 0)
	if !strings.Contains(text, "Ollama uses 16384") || !strings.Contains(text, "Reasoning: low") ||
		!strings.Contains(text, "No changes needed") {
		t.Fatal(text)
	}
	if r, err := g.Run(t.Context(), "config", "--local", "--get", "ez.requestOptions"); err != nil || r.ExitCode != 1 {
		t.Fatal("keeping an inherited JSON value must not copy it")
	}

	// Editing again before saving must keep the draft, without touching unrelated fields.
	text = setupCLI(t, setupAnswers("", "", "e", "o", "32768", "", "n", "e", "b", "s", "n"), 0)
	if !strings.Contains(text, "Reasoning: Off") || !strings.Contains(text, "Ollama uses 2048") {
		t.Fatal(text)
	}
	if testutil.Must(t, g, "config", "--global", "ez.requestOptions") != original {
		t.Fatal("changed the inherited options")
	}
	local := testutil.Must(t, g, "config", "--local", "ez.requestOptions")
	if local != `{"metadata":{"id":9007199254740993,"note":"fixture-secret"},"options":{"num_predict":2048,"temperature":0.25},"reasoning":false}` {
		t.Fatal("unrelated options changed or stale aliases survived")
	}
	data, err := os.ReadFile(trace)
	if err != nil || bytes.Contains(data, []byte("fixture-secret")) {
		t.Fatal("private JSON leaked into Git tracing")
	}

	setupCLI(t, setupAnswers("", "", "e", "o", "", "4096", "d", "s", "n"), 0)
	if testutil.Must(t, g, "config", "--local", "ez.requestOptions") != `{"metadata":{"id":9007199254740993,"note":"fixture-secret"},"options":{"temperature":0.25}}` {
		t.Fatal("expected automatic output and reasoning, with custom settings intact")
	}
}

func TestSetupOllamaRejectsInvalidLimitsAndCancels(t *testing.T) {
	g := setupRepo(t)
	before := testutil.Must(t, g, "config", "--local", "--list")
	for _, answers := range []string{
		"not-a-number\n", "4095\n", "4096\n4096\n", "8192\n1024\n", "8192\n1024\ny\nq\n",
	} {
		setupCLI(t, setupAnswers("1", "fixture", "e", "o")+answers, 130)
		if testutil.Must(t, g, "config", "--local", "--list") != before {
			t.Fatal("wrote settings before validation or confirmation")
		}
	}
}

func TestSetupOllamaReviewChangesProvider(t *testing.T) {
	g := setupRepo(t)
	text := setupCLI(t, setupAnswers("1", "fixture", "e", "o", "32768", "4096", "y", "e", "p", "3", "other", "s"), 0)
	if !strings.Contains(text, "Reasoning: On") || !strings.Contains(text, "Settings saved") {
		t.Fatal(text)
	}
	for _, name := range []string{"ez.requestOptions", "ez.modelContextTokens", "ez.modelMaxOutputTokens"} {
		if r, err := g.Run(t.Context(), "config", "--local", "--get", name); err != nil || r.ExitCode != 1 {
			t.Fatal("saved a discarded Ollama draft", name)
		}
	}
}

func TestSetupOllamaKeepsCustomJSONWhenOnlyLimitsChange(t *testing.T) {
	g := setupRepo(t)
	const raw = `{ "temperature": 0.125, "think": "high", "stop": ["STOP"] }`
	testutil.Must(t, g, "config", "--local", "ez.requestOptions", raw)
	setupCLI(t, setupAnswers("1", "k", "fixture", "e", "o", "32768", "4096", "", "s", "n"), 0)
	if testutil.Must(t, g, "config", "--local", "ez.requestOptions") != raw {
		t.Fatal("rewrote unrelated JSON when only the limits changed")
	}
}

func TestSetupShortPathAndTargetedModelEdit(t *testing.T) {
	g := setupRepo(t)
	text := setupCLI(t, setupAnswers("", "my-own-model", "s", ""), 0)
	if !strings.Contains(text, "ollama ls") || strings.Count(text, "Choice [") != 3 ||
		strings.Contains(text, "Endpoint URL") || strings.Contains(text, "Token environment variable") ||
		!strings.Contains(text, "No provider contacted") || !strings.Contains(text, "git ez probe") {
		t.Fatal(text)
	}
	if testutil.Must(t, g, "config", "ez.model") != "my-own-model" {
		t.Fatal("expected free-form model")
	}
	text = setupCLI(t, setupAnswers("", "", "e", "m", "changed", "s", "n"), 0)
	if strings.Count(text, "[1] Ollama") != 1 || strings.Count(text, "Model ID (") != 2 ||
		!strings.Contains(text, "Update: ez.model\n") || testutil.Must(t, g, "config", "ez.model") != "changed" {
		t.Fatal(text)
	}
}

func TestSetupRetriesOnlyInvalidFields(t *testing.T) {
	g := setupRepo(t)
	text := setupCLI(t, setupAnswers("1", "", "custom", "e", "s", "not-a-url", "https://bad:port/private-path", "https://bad:99999/private-path", "https://host.example.invalid/private-path",
		"e", "not-valid", "CUSTOM_VAR", "e", "o", "8k", "4095", "8192", "8192", "", "2048", "y", "s", "n"), 0)
	for _, want := range []string{"Enter a model ID", "HTTPS server URL", "Invalid provider endpoint", "between 1 and 65535", "environment variable name", "between 4096 and 2000000", "between 1 and 8191"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	c, err := config.Load(t.Context(), g)
	if err != nil || c.Model != "custom" || c.ModelContextTokens != 8192 || c.ModelMaxOutputTokens != 2048 ||
		c.RequestOptions["reasoning"] != true || c.APIKeyEnv != "CUSTOM_VAR" || strings.Count(text, "[1] Ollama") != 1 {
		t.Fatal("failed to preserve prior answers", err)
	}
}

func TestSetupOpenRouterNextSteps(t *testing.T) {
	g := setupRepo(t)
	text := setupCLI(t, setupAnswers("3", "vendor/model", "s"), 0)
	for _, want := range []string{"provider/model format", "OpenRouter (OpenAI-compatible)", "Settings saved", "Authentication is not ready", "Set OPENROUTER_API_KEY", "git ez probe"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	if strings.Contains(text, "Run a live probe") || testutil.Must(t, g, "config", "ez.apiKeyEnv") != "OPENROUTER_API_KEY" {
		t.Fatal(text)
	}
	t.Setenv("OPENROUTER_API_KEY", "fixture-secret")
	text = setupCLI(t, setupAnswers("", "", "", "n"), 0)
	if !strings.Contains(text, "Run a live probe") || !strings.Contains(text, "No changes needed") {
		t.Fatal(text)
	}
}

func TestSetupIncompatibleOptionsAllowBack(t *testing.T) {
	g := setupRepo(t)
	const raw = `{"provider":{"require_parameters":true}}`
	testutil.Must(t, g, "config", "ez.requestOptions", raw)
	text := setupCLI(t, setupAnswers("1", "b", "3", "k", "vendor/model", "s"), 0)
	if !strings.Contains(text, "incompatible") || testutil.Must(t, g, "config", "ez.requestOptions") != raw || testutil.Must(t, g, "config", "ez.model") != "vendor/model" {
		t.Fatal(text)
	}
}

func TestSetupRepairsInvalidInheritedFields(t *testing.T) {
	g := setupRepo(t)
	for name, value := range map[string]string{"ez.provider": "ollama", "ez.model": "fixture", "ez.endpoint": "https://bad:port/private-path", "ez.modelContextTokens": "1024", "ez.apiKey": "fixture-secret"} {
		testutil.Must(t, g, "config", "--global", name, value)
	}
	before := testutil.Must(t, g, "config", "--global", "--list")
	text := setupCLI(t, setupAnswers("", "", "http://localhost:11434/api/chat", "n", "16384", "4096", "", "s", "n"), 0)
	c, err := config.Load(t.Context(), g)
	if err != nil || c.ModelContextTokens != 16384 || c.ModelMaxOutputTokens != 4096 ||
		c.ResolvedAPIKey(nil) != "" || !strings.Contains(text, "configured server URL is invalid") ||
		testutil.Must(t, g, "config", "--global", "--list") != before {
		t.Fatal(text, err)
	}
}

func TestSetupRetriesMaskedKeyWithoutLeakingIt(t *testing.T) {
	g := setupRepo(t)
	text := setupCLI(t, setupAnswers("3", "vendor/model", "e", "a", "g", "", "fixture-secret invalid", "fixture-secret", "s", "n"), 0)
	if strings.Count(text, "API key (hidden input") != 3 || strings.Count(text, "[3] OpenRouter") != 1 ||
		testutil.Must(t, g, "config", "--local", "ez.apiKey") != "fixture-secret" {
		t.Fatal(text)
	}
}

func TestSetupEmptyLocalKeyRejectsInheritedSelectorBeforeProbe(t *testing.T) {
	g := setupRepo(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	t.Setenv("TEAM_TOKEN", "fixture-secret")
	testutil.Must(t, g, "config", "--global", "ez.apiKeyEnv", "TEAM_TOKEN")
	testutil.Must(t, g, "config", "--local", "ez.model", "fixture")
	testutil.Must(t, g, "config", "--local", "ez.endpoint", server.URL+"/v1")
	testutil.Must(t, g, "config", "--local", "ez.apiKey", "")
	var out bytes.Buffer
	code := cli.RunCLI(t.Context(), []string{"probe"}, "test", cli.Streams{Out: &out, Err: &out}, application.Application{})
	if code != 2 || calls.Load() != 0 || !strings.Contains(out.String(), "api_key") || strings.Contains(out.String(), "fixture-secret") {
		t.Fatalf("unexpected probe result: exit %d, calls %d", code, calls.Load())
	}
	if text := setupCLI(t, setupAnswers("", "", "e", ""), 130); strings.Contains(text, "[TEAM_TOKEN]") {
		t.Fatal("repair suggested the inherited variable without a fresh selection")
	}
	setupCLI(t, setupAnswers("", "", "e", "TEAM_TOKEN", "s", "n"), 0)
	if testutil.Must(t, g, "config", "--local", "ez.apiKeyEnv") != "TEAM_TOKEN" {
		t.Fatal("explicit credential selection was not saved locally")
	}
}

func TestSetupGlobalFiles(t *testing.T) {
	g := setupRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	if err := os.Unsetenv("GIT_CONFIG_GLOBAL"); err != nil {
		t.Fatal(err)
	}
	g.Env = nil // Let native Git and the CLI see the same isolated HOME.
	xdg := filepath.Join(home, "xdg", "git", "config")
	if err := os.MkdirAll(filepath.Dir(xdg), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(xdg, []byte("[ez]\nprovider = ollama\nendpoint = https://private.example.invalid/api/chat\nmodel = first\napiKey = fixture-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	setupCLI(t, setupAnswers("", "xdg-only", "s", "n"), 0, "--global")
	if testutil.Must(t, g, "config", "--file", xdg, "ez.model") != "xdg-only" {
		t.Fatal("Git writes to XDG when it is the only file")
	}
	user := filepath.Join(home, ".gitconfig")
	testutil.Must(t, g, "config", "--file", user, "ez.model", "second")
	text := setupCLI(t, setupAnswers("", "updated", "s", "n"), 0, "--global")
	for _, want := range []string{"[second]", "Provider: ollama", "https://private.example.invalid", "Git config (plain text)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	c, err := config.Load(t.Context(), g)
	if err != nil || c.Model != "updated" || c.Provider != "ollama" || c.Endpoint != "https://private.example.invalid/api/chat" ||
		c.ResolvedAPIKey(nil) != "fixture-secret" || testutil.Must(t, g, "config", "--file", xdg, "ez.model") != "xdg-only" {
		t.Fatal("saved settings differ from the global preview", err)
	}
}

func TestSetupFirstGlobalSaveRespectsExistingLock(t *testing.T) {
	setupRepo(t)
	path := os.Getenv("GIT_CONFIG_GLOBAL")
	if err := os.WriteFile(path+".lock", []byte("busy"), 0600); err != nil {
		t.Fatal(err)
	}
	text := setupCLI(t, setupAnswers("1", "fixture", "s"), 2, "--global")
	lock, err := os.ReadFile(path + ".lock")
	if err != nil || string(lock) != "busy" || !strings.Contains(text, "Cannot lock") {
		t.Fatal("existing lock was not respected", err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("failed first save created the global file")
	}
}

func TestSetupEquivalentEndpoints(t *testing.T) {
	for _, tc := range []struct{ endpoint, variable, provider string }{
		{"https://openrouter.ai/api/v1", "OPENROUTER_API_KEY", "OpenRouter"},
		{"https://openrouter.ai/api/v1/chat/completions/", "OPENROUTER_API_KEY", "OpenRouter"},
		{"https://api.openai.com/v1/", "OPENAI_API_KEY", "openai"},
		{"https://openrouter.ai/api/v1/custom", "MY_MODEL_TOKEN", "openai"},
	} {
		t.Run(tc.endpoint, func(t *testing.T) {
			g := setupRepo(t)
			testutil.Must(t, g, "config", "ez.model", "fixture")
			testutil.Must(t, g, "config", "ez.endpoint", tc.endpoint)
			testutil.Must(t, g, "config", "ez.apiKeyEnv", "")
			t.Setenv("MY_MODEL_TOKEN", "")
			text := setupCLI(t, setupAnswers("", "", "e", "a", "e", "", "s", "n"), 0)
			custom := tc.variable == "MY_MODEL_TOKEN"
			if !strings.Contains(text, "Provider: "+tc.provider) || !strings.Contains(text, "["+tc.variable+"]") ||
				strings.Contains(text, "Run a live probe") != custom || strings.Contains(text, "Set "+tc.variable) == custom ||
				strings.Contains(text, "provider/model format") != (tc.provider == "OpenRouter") {
				t.Fatal(text)
			}
		})
	}
}

func TestSetupRepairsUnknownProvider(t *testing.T) {
	g := setupRepo(t)
	testutil.Must(t, g, "config", "--global", "ez.provider", "broken")
	testutil.Must(t, g, "config", "--global", "ez.model", "old")
	setupCLI(t, setupAnswers("2", "fixture", "s"), 0)
	if testutil.Must(t, g, "config", "--local", "ez.provider") != "openai" ||
		testutil.Must(t, g, "config", "--global", "ez.provider") != "broken" {
		t.Fatal("wrong provider or scope")
	}
}
