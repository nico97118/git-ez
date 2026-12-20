// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package config

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestModelOnlyGitDefaults(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Must(t, g, "config", "ez.model", "fixture")
	c, err := Load(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	if c.Provider != "openai" || c.Model != "fixture" || c.Endpoint != "https://api.openai.com/v1/chat/completions" ||
		c.APIKey != nil || c.APIKeyEnv != "OPENAI_API_KEY" || c.CABundle != nil || c.AllowInsecureHTTP || len(c.RequestOptions) != 0 {
		t.Fatal("unexpected provider or credential defaults")
	}
	if !c.CommitTrailer || c.Timeout != 120 || c.MinConfidence != 0.8 || c.MaxFileBytes != 32<<20 ||
		c.ValidationAttempts != 3 || c.MaxRounds != 100 || c.ModelContextTokens != 65536 || c.ModelMaxOutputTokens != 8192 ||
		c.AgentMaxTurns != 40 || c.AgentMaxToolCalls != 100 || c.ToolOutputBytes != 32768 {
		t.Fatal("unexpected integration or model limits")
	}
}

func TestDefaultsAndBounds(t *testing.T) {
	c := Defaults()
	c.Model = "test"
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
	changes := []struct {
		name   string
		change func(*Config)
	}{{"model", func(c *Config) { c.Model = " " }}, {"provider", func(c *Config) { c.Provider = "command" }}, {"timeout-min", func(c *Config) { c.Timeout = .099 }}, {"timeout-max", func(c *Config) { c.Timeout = 3601 }}, {"confidence", func(c *Config) { c.MinConfidence = 1.01 }}, {"nan", func(c *Config) { c.Timeout = math.NaN() }}, {"infinity", func(c *Config) { c.MinConfidence = math.Inf(1) }}, {"files", func(c *Config) { c.MaxFileBytes = 0 }}, {"rounds", func(c *Config) { c.MaxRounds = 10001 }}, {"attempts", func(c *Config) { c.ValidationAttempts = 0 }}, {"context-min", func(c *Config) { c.ModelContextTokens = 4095 }}, {"output-max", func(c *Config) { c.ModelMaxOutputTokens = 128001 }}, {"output-reservation", func(c *Config) { c.ModelMaxOutputTokens = c.ModelContextTokens }}, {"turns", func(c *Config) { c.AgentMaxTurns = 0 }}, {"tools", func(c *Config) { c.AgentMaxToolCalls = 10001 }}, {"tool-bytes", func(c *Config) { c.ToolOutputBytes = 1023 }}, {"nil-options", func(c *Config) { c.RequestOptions = nil }}, {"nonfinite-options", func(c *Config) { c.RequestOptions = map[string]any{"temperature": math.NaN()} }}, {"unsupported-options", func(c *Config) { c.RequestOptions = map[string]any{"value": func() {}} }}}
	for _, test := range changes {
		t.Run(test.name, func(t *testing.T) {
			c := Defaults()
			c.Model = "test"
			test.change(&c)
			if c.Validate() == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	for _, key := range []string{"model", "messages", "stream", "format", "response_format", "tools", "tool_choice"} {
		t.Run("reserved-"+key, func(t *testing.T) {
			c := Defaults()
			c.Model = "test"
			c.RequestOptions = map[string]any{key: true}
			if c.Validate() == nil {
				t.Fatal("reserved option accepted")
			}
		})
	}
}
func TestEndpointPolicy(t *testing.T) {
	for _, tc := range []struct {
		url     string
		allowed bool
	}{{"https://internal.example/v1", true}, {"http://localhost:11434/api/chat", true}, {"http://127.0.0.1/v1", true}, {"http://[::1]/api/chat", true}, {"http://internal.example/v1", false}, {"https://u:p@internal.example/v1", false}, {"https://internal.example/v1?key=value", false}, {"https://internal.example/v1#fragment", false}, {"file:///tmp/model", false}} {
		t.Run(tc.url, func(t *testing.T) {
			c := Defaults()
			c.Model = "test"
			c.Endpoint = tc.url
			if (c.Validate() == nil) != tc.allowed {
				t.Fatal("endpoint policy mismatch")
			}
		})
	}
	c := Defaults()
	c.Model = "test"
	c.Endpoint = "http://internal.example/v1"
	c.AllowInsecureHTTP = true
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
}
func TestCredentialPrecedenceAndIndependentRedaction(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, env := range []bool{false, true} {
			c := Defaults()
			c.Model = "test"
			if direct {
				k := "git-key"
				c.APIKey = &k
			}
			lookup := func(string) (string, bool) {
				if env {
					return "env-key", true
				}
				return "", false
			}
			want := ""
			if env {
				want = "env-key"
			}
			if direct {
				want = "git-key"
			}
			if c.ResolvedAPIKey(lookup) != want {
				t.Fatal("token precedence changed")
			}
			c.RequestOptions = map[string]any{"nested": map[string]any{"v": "original"}}
			c.RequestOptions["numbers"] = []any{json.Number("9007199254740993")}
			copy := c.Redacted()
			if c.ResolvedAPIKey(lookup) != want {
				t.Fatal("redaction modified the live configuration")
			}
			numbers := copy.RequestOptions["numbers"].([]any)
			if numbers[0] != json.Number("9007199254740993") {
				t.Fatal("redaction changed numeric precision")
			}
			numbers[0] = nil
			if c.RequestOptions["numbers"].([]any)[0] == nil {
				t.Fatal("snapshot shares mutable slice")
			}
			copy.RequestOptions["nested"].(map[string]any)["v"] = "changed"
			if c.RequestOptions["nested"].(map[string]any)["v"] != "original" {
				t.Fatal("snapshot shares mutable state")
			}
			b, e := json.Marshal(copy)
			if e != nil || strings.Contains(string(b), "git-key") || strings.Contains(string(b), "env-key") {
				t.Fatal("credential archived")
			}
		}
	}
}
func TestNativeGitSettingsAndCABundle(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Write(t, g, "ca.pem", "path validation only")
	testutil.Must(t, g, "config", "ez.model", "generic-model")
	for key, value := range map[string]string{
		"endpoint": "http://internal.example/v1", "allowInsecureHttp": "yes", "caBundle": "ca.pem",
		"commitTrailer": "no", "timeout": "12.5", "minConfidence": "0.9", "maxFileBytes": "64m",
		"maxRounds": "500", "validationAttempts": "4", "modelContextTokens": "32768",
		"modelMaxOutputTokens": "4096", "agentMaxTurns": "41", "agentMaxToolCalls": "200",
		"toolOutputBytes": "64k", "requestOptions": `{"integer":9007199254740993,"chat_template_kwargs":{"enable_thinking":false}}`,
	} {
		testutil.Must(t, g, "config", "ez."+key, value)
	}
	dir := filepath.Join(g.Dir, "src")
	_ = os.Mkdir(dir, 0700)
	sub := git.Client{Dir: dir, Env: g.Env}
	c, e := Load(context.Background(), sub)
	if e != nil {
		t.Fatal(e)
	}
	if c.CABundle == nil || *c.CABundle != filepath.Join(g.Dir, "ca.pem") || c.Timeout != 12.5 || c.MaxFileBytes != 64<<20 ||
		!c.AllowInsecureHTTP || c.CommitTrailer || c.MinConfidence != 0.9 || c.ValidationAttempts != 4 || c.MaxRounds != 500 ||
		c.ModelContextTokens != 32768 || c.ModelMaxOutputTokens != 4096 || c.AgentMaxTurns != 41 ||
		c.AgentMaxToolCalls != 200 || c.ToolOutputBytes != 64<<10 {
		t.Fatalf("native parsing %+v", c)
	}
	b, e := json.Marshal(c.Redacted())
	if e != nil || !strings.Contains(string(b), "9007199254740993") {
		t.Fatal("large JSON integer was rounded")
	}
}
func TestGitScopesIncludesAndWorktree(t *testing.T) {
	g := testutil.Repo(t)
	global := filepath.Join(t.TempDir(), "global.gitconfig")
	testutil.Must(t, g, "config", "--file", global, "ez.model", "global")
	testutil.Must(t, g, "config", "--file", global, "ez.endpoint", "https://models.example/v1")
	g.Env = testutil.SetEnv(g.Env, "GIT_CONFIG_GLOBAL", global)
	c, e := Load(context.Background(), g)
	if e != nil || c.Model != "global" {
		t.Fatal(c, e)
	}
	testutil.Must(t, g, "config", "ez.model", "local")
	c, e = Load(context.Background(), g)
	if e != nil || c.Model != "local" || c.Endpoint != "https://models.example/v1" {
		t.Fatal(c, e)
	}
	included := filepath.Join(t.TempDir(), "include.gitconfig")
	testutil.Must(t, g, "config", "--file", included, "ez.MODEL", "included")
	testutil.Must(t, g, "config", "include.path", included)
	c, e = Load(context.Background(), g)
	if e != nil || c.Model != "included" {
		t.Fatal(c, e)
	}
	testutil.Must(t, g, "config", "extensions.worktreeConfig", "true")
	testutil.Must(t, g, "config", "--worktree", "ez.model", "worktree")
	c, e = Load(context.Background(), g)
	if e != nil || c.Model != "worktree" {
		t.Fatal(c, e)
	}
	g.Env = testutil.SetEnv(g.Env, "GIT_CONFIG_COUNT", "1")
	g.Env = testutil.SetEnv(g.Env, "GIT_CONFIG_KEY_0", "ez.model")
	g.Env = testutil.SetEnv(g.Env, "GIT_CONFIG_VALUE_0", "command-line")
	c, e = Load(context.Background(), g)
	if e != nil || c.Model != "command-line" {
		t.Fatal(c, e)
	}
	// Provider options replace the complete object at a higher scope.
	testutil.Must(t, g, "config", "--file", global, "ez.requestOptions", `{"a":1,"b":2}`)
	testutil.Must(t, g, "config", "ez.requestOptions", `{"a":3}`)
	c, e = Load(context.Background(), g)
	if e != nil || len(c.RequestOptions) != 1 {
		t.Fatal(c, e)
	}
}
func TestOllamaDefaultsAndExplicitOverrides(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Must(t, g, "config", "ez.provider", "ollama")
	testutil.Must(t, g, "config", "ez.model", "local:tag")
	c, e := Load(context.Background(), g)
	if e != nil || c.Endpoint != "http://localhost:11434/api/chat" || c.APIKeyEnv != "LOCAL_MODEL_API_KEY" {
		t.Fatal(c, e)
	}
	testutil.Must(t, g, "config", "ez.endpoint", "https://internal.example/api/chat")
	testutil.Must(t, g, "config", "ez.apiKeyEnv", "EXPLICIT_TOKEN")
	c, e = Load(context.Background(), g)
	if e != nil || c.APIKeyEnv != "EXPLICIT_TOKEN" || c.Endpoint != "https://internal.example/api/chat" {
		t.Fatal(c, e)
	}
}
func TestInvalidSettingsNeverEchoValues(t *testing.T) {
	for _, test := range []struct{ key, value string }{{"unknown", "sensitive-value"}, {"config", "unused"}, {"resolver", "unused"}, {"command", `["python", 1]`}, {"apiKey", ""}, {"caBundle", ""}, {"caBundle", "/nonexistent/git-ez-ca.pem"}, {"allowInsecureHttp", "sometimes"}, {"maxRounds", "1.5"}, {"timeout", "forever"}, {"requestOptions", "not-json"}, {"requestOptions", "[]"}, {"requestOptions", `{"value":1e999}`}, {"requestOptions", `{"model":"secret-value"}`}, {"apiKey", " "}} {
		t.Run(test.key+test.value, func(t *testing.T) {
			g := testutil.Repo(t)
			testutil.Must(t, g, "config", "ez.model", "test")
			testutil.Must(t, g, "config", "ez."+test.key, test.value)
			_, e := Load(context.Background(), g)
			if e == nil || (strings.TrimSpace(test.value) != "" && strings.Contains(e.Error(), test.value)) {
				t.Fatalf("invalid setting exposed: %v", e)
			}
		})
	}
	g := testutil.Repo(t)
	testutil.Write(t, g, ".git/config", "[private-token-never-echo\n")
	_, e := Load(context.Background(), g)
	if e == nil || strings.Contains(e.Error(), "private-token") {
		t.Fatal("malformed config exposed")
	}
}
func TestOutsideRepositoryAndNoImplicitDotenv(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Must(t, g, "config", "ez.model", "test")
	testutil.Must(t, g, "config", "ez.apiKeyEnv", "EZ_NO_DOTENV")
	testutil.Write(t, g, ".env", "EZ_NO_DOTENV=project-secret\n")
	c, e := Load(context.Background(), g)
	if e != nil || c.ResolvedAPIKey(func(string) (string, bool) { return "", false }) != "" {
		t.Fatal(c, e)
	}
	global := filepath.Join(t.TempDir(), "settings")
	testutil.Must(t, g, "config", "--file", global, "ez.model", "outside")
	outside := git.Client{Dir: t.TempDir(), Env: testutil.SetEnv(g.Env, "GIT_CONFIG_GLOBAL", global)}
	c, e = Load(context.Background(), outside)
	if e != nil || c.Model != "outside" {
		t.Fatal(c, e)
	}
	home, e := os.UserHomeDir()
	if e != nil {
		t.Fatal(e)
	}
	path, e := expandHome(context.Background(), g, "~/ca.pem")
	if e != nil || path != filepath.Join(home, "ca.pem") {
		t.Fatal(path, e)
	}
}

func TestStandardGitExampleCanBeIncluded(t *testing.T) {
	g := testutil.Repo(t)
	example, e := filepath.Abs("../../examples/ez.gitconfig")
	if e != nil {
		t.Fatal(e)
	}
	testutil.Must(t, g, "config", "include.path", example)
	c, e := Load(context.Background(), g)
	if e != nil || c.Model != "exact-model-id-on-your-server" || c.MaxFileBytes != Defaults().MaxFileBytes {
		t.Fatal(c, e)
	}
}

func TestNativeHomeCAAndLiteralNonGitPathInterpolation(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Must(t, g, "config", "ez.model", "test")
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ca := filepath.Join(home, "ca.pem")
	if e := os.WriteFile(ca, []byte("fixture CA path"), 0600); e != nil {
		t.Fatal(e)
	}
	g.Env = testutil.SetEnv(g.Env, "HOME", home)
	testutil.Must(t, g, "config", "ez.caBundle", "~/ca.pem")
	c, e := Load(context.Background(), g)
	if e != nil || c.CABundle == nil || *c.CABundle != ca {
		t.Fatal(c, e)
	}
	testutil.Write(t, g, "%(prefix)/ca.pem", "literal path")
	testutil.Must(t, g, "config", "ez.caBundle", "%(prefix)/ca.pem")
	c, e = Load(context.Background(), g)
	if e != nil || *c.CABundle != filepath.Join(g.Dir, "%(prefix)/ca.pem") {
		t.Fatal("new Git path expansion introduced", c, e)
	}
}
func TestEveryIntegerBudgetBoundary(t *testing.T) {
	fields := []struct {
		name     string
		field    func(*Config) *int
		min, max int
	}{
		{"max_file_bytes", func(c *Config) *int { return &c.MaxFileBytes }, 1, 64 << 20},
		{"max_rounds", func(c *Config) *int { return &c.MaxRounds }, 1, 10000},
		{"validation_attempts", func(c *Config) *int { return &c.ValidationAttempts }, 1, 1000},
		{"model_context_tokens", func(c *Config) *int { return &c.ModelContextTokens }, 4096, 2_000_000},
		{"model_max_output_tokens", func(c *Config) *int { return &c.ModelMaxOutputTokens }, 1, 128000},
		{"agent_max_turns", func(c *Config) *int { return &c.AgentMaxTurns }, 1, 1000},
		{"agent_max_tool_calls", func(c *Config) *int { return &c.AgentMaxToolCalls }, 1, 10000},
		{"tool_output_bytes", func(c *Config) *int { return &c.ToolOutputBytes }, 1024, 1_000_000},
	}
	for _, field := range fields {
		for _, value := range []int{field.min - 1, field.min, field.max, field.max + 1} {
			t.Run(field.name+"/"+strconv.Itoa(value), func(t *testing.T) {
				c := Defaults()
				c.Model = "test"
				c.ModelContextTokens = 2_000_000
				c.ModelMaxOutputTokens = 1
				*field.field(&c) = value
				valid := value >= field.min && value <= field.max
				if (c.Validate() == nil) != valid {
					t.Fatal("budget boundary", value)
				}
			})
		}
	}
}

func TestRemovedContextByteSettingDoesNotRestrictResolution(t *testing.T) {
	g := testutil.Repo(t)
	testutil.Must(t, g, "config", "ez.model", "fixture")
	testutil.Must(t, g, "config", "ez.agentMaxContextBytes", "obsolete-invalid-value")
	c, err := Load(context.Background(), g)
	if err != nil || c.Model != "fixture" {
		t.Fatal(c, err)
	}
	raw, err := json.Marshal(c.Redacted())
	if err != nil || strings.Contains(strings.ToLower(string(raw)), "agentmaxcontextbytes") {
		t.Fatal(string(raw), err)
	}
}

func TestCABundleMissingComponentParentPreservesReferenceResolution(t *testing.T) {
	g := testutil.Repo(t)
	physical := t.TempDir()
	if err := os.Mkdir(physical+"/child", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(physical+"/child", g.Dir+"/link"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(physical+"/ca.pem", []byte("configured file"), 0600); err != nil {
		t.Fatal(err)
	}
	testutil.Must(t, g, "config", "ez.model", "fixture")
	for _, path := range []string{"link/../missing/../ca.pem", "missing/../link/../ca.pem"} {
		testutil.Must(t, g, "config", "ez.caBundle", path)
		c, err := Load(context.Background(), g)
		want, _ := filepath.EvalSymlinks(physical + "/ca.pem")
		if err != nil || c.CABundle == nil || *c.CABundle != want {
			t.Fatal(c.CABundle, err, want)
		}
	}
}

func TestCABundleUsesExactWorktreeName(t *testing.T) {
	parent := t.TempDir()
	for _, name := range []string{"repo", "repo "} {
		path := filepath.Join(parent, name)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		g, err := git.New(path)
		if err != nil {
			t.Fatal(err)
		}
		g.Env = testutil.Environment()
		testutil.Must(t, g, "init", "-b", "main")
		testutil.Must(t, g, "config", "ez.model", "fixture")
		testutil.Must(t, g, "config", "ez.caBundle", "ca.pem")
		testutil.Write(t, g, "ca.pem", "path validation only")
		c, err := Load(context.Background(), g)
		if err != nil || c.CABundle == nil || *c.CABundle != filepath.Join(g.Dir, "ca.pem") {
			t.Fatalf("incorrect CA bundle for %q: %+v %v", g.Dir, c.CABundle, err)
		}
	}
}

func TestSetupReadsTypedValuesFromBothGlobalFiles(t *testing.T) {
	g := testutil.Repo(t)
	home := t.TempDir()
	g.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_NOSYSTEM=1"}
	testutil.Write(t, git.Client{Dir: home}, ".config/git/config", "[ez]\nmodelContextTokens = 32k\ncommitTrailer = off\nmaxRounds = 2\n")
	testutil.Must(t, g, "config", "--file", filepath.Join(home, ".gitconfig"), "ez.maxRounds", "5")
	testutil.Must(t, g, "config", "--local", "ez.commitTrailer", "on")
	testutil.Must(t, g, "config", "--local", "ez.modelContextTokens", "bad")
	c, err := ReadSetup(t.Context(), g, true)
	if err != nil || c.ModelContextTokens != 32768 || c.CommitTrailer || c.MaxRounds != 5 {
		t.Fatal("global setup must parse typed values from the winning global file", err)
	}
}

func TestSetupReadsGlobalDefaultsWithoutRepositoryOverrides(t *testing.T) {
	g := testutil.Repo(t)
	global := filepath.Join(t.TempDir(), "gitconfig")
	g.Env = testutil.SetEnv(g.Env, "GIT_CONFIG_GLOBAL", global)
	ctx := t.Context()
	c, err := ReadSetup(ctx, g, true)
	if err != nil || c.Model != "" {
		t.Fatal("first setup needs no existing global file", err)
	}
	testutil.Write(t, g, "included", "[ez]\nmodel = global\nprovider = ollama\nmaxRounds = 4\ncommitTrailer = off\n")
	testutil.Must(t, g, "config", "--global", "include.path", filepath.Join(g.Dir, "included"))
	testutil.Must(t, g, "config", "--local", "ez.model", "local")
	testutil.Must(t, g, "config", "--local", "ez.apiKey", "private")
	testutil.Must(t, g, "config", "--local", "ez.maxRounds", "2")
	testutil.Must(t, g, "config", "--local", "ez.commitTrailer", "on")
	c, err = ReadSetup(ctx, g, true)
	if err != nil || c.Model != "global" || c.Provider != "ollama" || c.APIKey != nil || c.MaxRounds != 4 || c.CommitTrailer {
		t.Fatal("global setup included local settings", err)
	}
	c, err = ReadSetup(ctx, g, false)
	if err != nil || c.Model != "local" || c.Provider != "ollama" || c.APIKey == nil || c.MaxRounds != 2 || !c.CommitTrailer {
		t.Fatal("local setup did not read effective settings", err)
	}
}

func TestSetupCanMaskAnInheritedKey(t *testing.T) {
	g := testutil.Repo(t)
	g.Env = testutil.SetEnv(g.Env, "GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	testutil.Must(t, g, "config", "--global", "ez.apiKey", "inherited")
	testutil.Must(t, g, "config", "--local", "ez.model", "fixture")
	testutil.Must(t, g, "config", "--local", "ez.apiKeyEnv", "SELECTED_TOKEN")
	check := func(want string) {
		t.Helper()
		c, err := Load(t.Context(), g)
		if err != nil {
			t.Fatal(err)
		}
		got := c.ResolvedAPIKey(func(name string) (string, bool) {
			if name != "SELECTED_TOKEN" {
				t.Fatal("unexpected credential lookup")
			}
			return "selected", true
		})
		if got != want {
			t.Fatal("unexpected credential source")
		}
	}
	check("inherited")
	testutil.Must(t, g, "config", "--local", "ez.apiKey", "")
	check("selected")
	testutil.Must(t, g, "config", "--local", "ez.apiKeyEnv", "")
	check("")
	testutil.Must(t, g, "config", "--local", "--unset", "ez.apiKey")
	check("inherited")
	testutil.Must(t, g, "config", "--global", "ez.apiKey", "")
	testutil.Must(t, g, "config", "--local", "ez.apiKeyEnv", "SELECTED_TOKEN")
	check("selected")
	testutil.Must(t, g, "config", "--global", "ez.apiKeyEnv", "INHERITED_TOKEN")
	testutil.Must(t, g, "config", "--local", "--unset", "ez.apiKeyEnv")
	testutil.Must(t, g, "config", "--local", "ez.apiKey", "")
	c, err := ReadSetup(t.Context(), g, false)
	if err != nil || c.Validate() == nil || c.ResolvedAPIKey(func(string) (string, bool) {
		t.Fatal("an invalid empty key must not resolve an inherited token")
		return "", false
	}) != "" {
		t.Fatal("expected an invalid local mask", err)
	}
}
