// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/firebase/genkit/go/ai"
	aix "github.com/firebase/genkit/go/ai/exp"
	"github.com/firebase/genkit/go/core/tracing"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/compat_oai"
	"github.com/firebase/genkit/go/plugins/ollama"
	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/failure"
)

const maxModelResponseBytes = 16 << 20

// summarizeRequestMarker identifies Genkit's nested summarization requests so
// the terminal can announce context compression. It matches Genkit's default
// summarization prompt, which this adapter never overrides.
var summarizeRequestMarker = []byte("Summarize the following conversation concisely")

var localInstrumentation sync.Once

func baseURL(endpoint, provider string) string {
	suffix := "/chat/completions"
	if provider == "ollama" {
		suffix = "/api/chat"
	}
	return strings.TrimSuffix(strings.TrimRight(endpoint, "/"), suffix)
}

// SameEndpoint compares the request bases used by the adapter. A custom
// path on a known host is still a different destination.
func SameEndpoint(endpoint, preset, provider string) bool {
	return baseURL(endpoint, provider) == baseURL(preset, provider)
}

func providerEndpoint(endpoint, provider string) (string, *url.URL, error) {
	base := baseURL(endpoint, provider)
	if strings.HasSuffix(base, "/responses") {
		return "", nil, fail("Chat Completions is required; Responses endpoints are unsupported")
	}
	suffix := "/chat/completions"
	if provider == "ollama" {
		suffix = "/api/chat"
	}
	target, e := url.Parse(base + suffix)
	if e != nil || target.Host == "" {
		return "", nil, fail("Invalid provider endpoint")
	}
	// net/url accepts numeric ports outside the TCP range and empty ports.
	if port := target.Port(); port != "" || strings.HasSuffix(target.Host, ":") {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return "", nil, fail("Provider port must be between 1 and 65535")
		}
	}
	return base, target, nil
}

func loadCABundle(path *string) (*x509.CertPool, error) {
	if path == nil {
		return nil, nil
	}
	roots := x509.NewCertPool()
	data, err := os.ReadFile(*path)
	if err != nil || !roots.AppendCertsFromPEM(data) {
		return nil, fail("Cannot load custom CA bundle")
	}
	return roots, nil
}

// CheckProviderSettings runs the adapter's local checks without creating a
// model or recording metadata. Only the origin is safe to report.
func CheckProviderSettings(c config.Config) (string, error) {
	origin, err := ProviderOrigin(c)
	if err != nil {
		return "", err
	}
	if _, err := loadCABundle(c.CABundle); err != nil {
		return "", failure.Wrap(failure.Configuration, "Check ez.caBundle. Provide a readable PEM file containing CA certificates.", err)
	}
	if c.Provider == "ollama" {
		if _, err := InspectOllama(c); err != nil {
			return "", err
		}
	}
	return origin, nil
}

// ProviderOrigin validates the adapter URL and omits potentially private paths.
func ProviderOrigin(c config.Config) (string, error) {
	_, target, err := providerEndpoint(c.Endpoint, c.Provider)
	if err != nil {
		return "", failure.Wrap(failure.Configuration, "Check ez.endpoint. "+err.Error(), err)
	}
	return target.Scheme + "://" + target.Host, nil
}

// OllamaSettings contains the effective request values after native overrides.
// A nil limit means the request leaves that limit up to the server.
type OllamaSettings struct {
	Context, Output *int
	Reasoning       any // bool, model-specific string, or nil
}

// InspectOllama uses the same normalization as a live request, without a model.
func InspectOllama(c config.Config) (OllamaSettings, error) {
	wire, err := nativeOptions(c, func(string, any) error { return nil })
	if err != nil {
		// Native errors can contain arbitrary option names from Git config.
		return OllamaSettings{}, failure.Wrap(failure.Configuration, "Check ez.requestOptions. Use supported Ollama options and value types.", err)
	}
	options := wire["options"].(map[string]any)
	limit := func(key string) *int {
		if n, ok := options[key].(int); ok {
			return &n
		}
		return nil
	}
	return OllamaSettings{Context: limit("num_ctx"), Output: limit("num_predict"), Reasoning: wire["think"]}, nil
}

type chatConfig struct {
	compat_oai.RequestConfig
	MaxCompletionTokens int64 `json:"maxCompletionTokens"`
}

func (c chatConfig) ApplyToChatCompletion(p *openai.ChatCompletionNewParams) {
	p.MaxCompletionTokens = openai.Int(c.MaxCompletionTokens)
}

func (s *session) model(ctx context.Context) (*genkit.Genkit, ai.ModelRef, error) {
	if e := safeInitEnvironment(); e != nil {
		return nil, ai.ModelRef{}, e
	}
	// Replace Genkit's implicit process-global OTel provider. Context-local
	// observers remain active. No exporter/development plugin is registered.
	localInstrumentation.Do(func() { tracing.SetInstrumentation(aix.Observer{}) })
	base, target, e := providerEndpoint(s.config.Endpoint, s.config.Provider)
	if e != nil {
		return nil, ai.ModelRef{}, e
	}
	roots, e := loadCABundle(s.config.CABundle)
	if e != nil {
		return nil, ai.ModelRef{}, e
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	s.closeTransport = transport.CloseIdleConnections
	tr := s.newTransport(transport, target)
	client := &http.Client{Transport: tr, Timeout: s.config.TimeoutDuration(), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if s.config.Provider == "openai" {
		plugin := &compat_oai.OpenAICompatible{Provider: "git-ez", APIKey: s.authorizationKey(), BaseURL: base, Opts: []option.RequestOption{option.WithHTTPClient(client), option.WithMaxRetries(0)}}
		g := genkit.Init(ctx, genkit.WithPlugins(plugin), genkit.WithExperimental(), genkit.WithPromptFS(promptFS), genkit.WithPromptDir("."))
		action := compat_oai.NewChatModel[chatConfig](plugin, s.config.Model, ai.ModelOptions{Supports: &ai.ModelSupports{Tools: true, Multiturn: true, SystemRole: true, Output: []string{"text"}}})
		genkit.RegisterAction(g, action)
		return g, ai.NewModelRef("git-ez/"+s.config.Model, chatConfig{RequestConfig: compat_oai.RequestConfig{Extra: s.config.RequestOptions}, MaxCompletionTokens: int64(s.config.ModelMaxOutputTokens)}), nil
	}
	tr.protocol.native, e = nativeOptions(s.config, s.record)
	if e != nil {
		return nil, ai.ModelRef{}, e
	}
	plugin := &ollama.Ollama{ServerAddress: base, Timeout: int(s.config.Timeout) + 1, HTTPClient: client, Headers: http.Header{"Authorization": []string{""}}}
	g := genkit.Init(ctx, genkit.WithPlugins(plugin), genkit.WithExperimental(), genkit.WithPromptFS(promptFS), genkit.WithPromptDir("."))
	plugin.DefineModel(g, ollama.ModelDefinition{Name: s.config.Model, Type: "chat"}, &ai.ModelOptions{Supports: &ai.ModelSupports{Tools: true, Multiturn: true, SystemRole: true, Output: []string{"text"}}})
	cfg := ollama.GenerateContentConfig{NumCtx: &s.config.ModelContextTokens, NumPredict: &s.config.ModelMaxOutputTokens}
	return g, ai.NewModelRef("ollama/"+s.config.Model, cfg), nil
}

// The pinned OpenAI reference explicitly supplies a non-secret local sentinel
// when no selected credential exists. Ollama remains unauthenticated in that case.
func (s *session) authorizationKey() string {
	key := s.key()
	if key == "" && s.config.Provider == "openai" {
		return "local-no-key"
	}
	return key
}

func (s *session) newTransport(base *http.Transport, target *url.URL) *providerTransport {
	s.budget.maxModels, s.budget.maxTools = s.config.AgentMaxTurns, s.config.AgentMaxToolCalls
	key := s.authorizationKey
	if s.config.APIKeyEnv == "" {
		// Explicit anonymous access must also omit the SDK's local sentinel.
		key = s.key
	}
	return &providerTransport{
		base: base, target: target, key: key,
		protocol: providerProtocol{provider: s.config.Provider, mission: s.permanent},
		calls:    &s.modelCalls, progress: s.providerProgress,
	}
}

func (s *session) providerProgress(ctx context.Context, index int, raw []byte) func() {
	if s.report != nil {
		if index == 1 {
			s.report.Detail("git-ez: Model for %s: %s (%s)", s.phaseLabel(), s.config.Model, s.config.Provider)
		}
		if bytes.Contains(raw, summarizeRequestMarker) {
			s.report.Info("git-ez: Compressing conversation history to fit the model context (trigger: %d input tokens)", s.recovery.trigger)
		}
		return s.report.BeginTransient(ctx, fmt.Sprintf("Waiting for model response · request %d", index))
	}
	return func() {}
}
