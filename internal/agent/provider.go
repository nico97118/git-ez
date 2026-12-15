// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/firebase/genkit/go/ai"
	aix "github.com/firebase/genkit/go/ai/exp"
	"github.com/firebase/genkit/go/core/tracing"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/compat_oai"
	"github.com/firebase/genkit/go/plugins/ollama"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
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

type chatConfig struct {
	compat_oai.RequestConfig
	MaxCompletionTokens int64 `json:"maxCompletionTokens"`
}

func (c chatConfig) ApplyToChatCompletion(p *openai.ChatCompletionNewParams) {
	p.MaxCompletionTokens = openai.Int(c.MaxCompletionTokens)
}

type providerTransport struct {
	base   *http.Transport
	s      *session
	target *url.URL
	native map[string]any
}

func (s *session) model(ctx context.Context) (*genkit.Genkit, ai.ModelRef, error) {
	if e := safeInitEnvironment(); e != nil {
		return nil, ai.ModelRef{}, e
	}
	// Replace Genkit's implicit process-global OTel provider. Context-local
	// observers remain active. No exporter/development plugin is registered.
	localInstrumentation.Do(func() { tracing.SetInstrumentation(aix.Observer{}) })
	base := baseURL(s.config.Endpoint, s.config.Provider)
	if strings.HasSuffix(base, "/responses") {
		return nil, ai.ModelRef{}, fail("Chat Completions is required; Responses endpoints are unsupported")
	}
	suffix := "/chat/completions"
	if s.config.Provider == "ollama" {
		suffix = "/api/chat"
	}
	target, e := url.Parse(base + suffix)
	if e != nil || target.Host == "" {
		return nil, ai.ModelRef{}, fail("Invalid provider endpoint")
	}
	var roots *x509.CertPool
	if s.config.CABundle != nil {
		roots = x509.NewCertPool()
		b, e := os.ReadFile(*s.config.CABundle)
		if e != nil || !roots.AppendCertsFromPEM(b) {
			return nil, ai.ModelRef{}, fail("Cannot load custom CA bundle")
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	s.closeTransport = transport.CloseIdleConnections
	tr := &providerTransport{base: transport, s: s, target: target}
	s.transport = tr
	client := &http.Client{Transport: tr, Timeout: s.config.TimeoutDuration(), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if s.config.Provider == "openai" {
		plugin := &compat_oai.OpenAICompatible{Provider: "git-ez", APIKey: s.authorizationKey(), BaseURL: base, Opts: []option.RequestOption{option.WithHTTPClient(client), option.WithMaxRetries(0)}}
		g := genkit.Init(ctx, genkit.WithPlugins(plugin), genkit.WithExperimental(), genkit.WithPromptFS(promptFS), genkit.WithPromptDir("."))
		action := compat_oai.NewChatModel[chatConfig](plugin, s.config.Model, ai.ModelOptions{Supports: &ai.ModelSupports{Tools: true, Multiturn: true, SystemRole: true, Output: []string{"text"}}})
		genkit.RegisterAction(g, action)
		return g, ai.NewModelRef("git-ez/"+s.config.Model, chatConfig{RequestConfig: compat_oai.RequestConfig{Extra: s.config.RequestOptions}, MaxCompletionTokens: int64(s.config.ModelMaxOutputTokens)}), nil
	}
	tr.native, e = nativeOptions(s.config, s.record)
	if e != nil {
		return nil, ai.ModelRef{}, e
	}
	plugin := &ollama.Ollama{ServerAddress: base, Timeout: int(s.config.Timeout) + 1, HTTPClient: client, Headers: http.Header{"Authorization": []string{""}}}
	g := genkit.Init(ctx, genkit.WithPlugins(plugin), genkit.WithExperimental(), genkit.WithPromptFS(promptFS), genkit.WithPromptDir("."))
	plugin.DefineModel(g, ollama.ModelDefinition{Name: s.config.Model, Type: "chat"}, &ai.ModelOptions{Supports: &ai.ModelSupports{Tools: true, Multiturn: true, SystemRole: true, Output: []string{"text"}}})
	cfg := ollama.GenerateContentConfig{NumCtx: &s.config.ModelContextTokens, NumPredict: &s.config.ModelMaxOutputTokens}
	return g, ai.NewModelRef("ollama/"+s.config.Model, cfg), nil
}
func (t *providerTransport) RoundTrip(original *http.Request) (*http.Response, error) {
	s := t.s
	r := original.Clone(original.Context())
	if r.URL.Scheme != t.target.Scheme || r.URL.Host != t.target.Host {
		return nil, s.abort(fail("Provider attempted a different endpoint"))
	}
	defer r.Body.Close()
	protocol := providerProtocol{provider: s.config.Provider, mission: s.permanent, native: t.native}
	request, raw, e := protocol.prepare(r.Context(), r.Body)
	if e != nil {
		return nil, s.abort(e)
	}
	s.mu.Lock()
	if s.calls >= s.config.AgentMaxTurns {
		s.mu.Unlock()
		return nil, s.abort(fail("Actual model request limit exceeded"))
	}
	s.calls++
	index := s.calls
	s.mu.Unlock()
	if e = s.record("model_request", map[string]any{"number": index, "provider": s.config.Provider, "request": request, "input_bytes": len(raw)}); e != nil {
		return nil, e
	}
	r.Header.Del("Authorization")
	if key := s.authorizationKey(); key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	r.URL = t.target
	r.Body = io.NopCloser(bytes.NewReader(raw))
	r.ContentLength = int64(len(raw))
	r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil }
	if s.report != nil {
		if index == 1 {
			s.report.Detail("git-ez: Model for %s: %s (%s)", s.phaseLabel(), s.config.Model, s.config.Provider)
		}
		if bytes.Contains(raw, summarizeRequestMarker) {
			s.report.Info("git-ez: Compressing conversation history to fit the model context (trigger: %d input tokens)", s.trigger())
		}
		done := s.report.BeginTransient(r.Context(), fmt.Sprintf("Waiting for model response · request %d", index))
		defer done()
	}
	started := time.Now()
	response, e := t.base.RoundTrip(r)
	if e != nil {
		_ = s.record("model_http_failure", map[string]any{"number": index, "duration_seconds": time.Since(started).Seconds(), "error_type": fmt.Sprintf("%T", e)})
		if r.Context().Err() != nil {
			return nil, r.Context().Err()
		}
		return nil, transportFailure(failure.Wrap(failure.Execution, "Model HTTP transport failed", e))
	}
	s.lastStatus = response.StatusCode
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		// Classify the real provider error before it is scrubbed. A context
		// rejection is recorded so the session can recover; the body itself
		// still never leaves the transport beyond bounded local diagnostics.
		errorBody, _ := io.ReadAll(io.LimitReader(response.Body, maxContextWallProbeBytes))
		_ = response.Body.Close()
		event := map[string]any{"number": index, "duration_seconds": time.Since(started).Seconds(), "status_code": response.StatusCode}
		if wall := classifyContextRejection(response.StatusCode, errorBody); wall != nil {
			s.noteContextWall(wall)
			event["classification"] = "context_too_long"
			event["classification_detail"] = wall.message
		}
		_ = s.record("model_http_failure", event)
		response.Body = io.NopCloser(strings.NewReader(`{"error":{"message":"Provider HTTP failure","type":"provider_error"}}`))
		response.Header = response.Header.Clone()
		response.Header.Del("Location")
		response.ContentLength = -1
		return response, nil
	}
	data, e := io.ReadAll(io.LimitReader(response.Body, maxModelResponseBytes+1))
	_ = response.Body.Close()
	if e != nil {
		_ = s.record("model_body_failure", map[string]any{"number": index, "received_bytes": len(data), "duration_seconds": time.Since(started).Seconds(), "error_type": fmt.Sprintf("%T", e)})
		if cancelled := r.Context().Err(); cancelled != nil {
			return nil, s.abort(cancelled)
		}
		return nil, s.abort(failure.Wrap(failure.Execution, "Cannot read complete model response", e))
	}
	if len(data) > maxModelResponseBytes {
		_ = s.record("model_body_failure", map[string]any{"number": index, "received_bytes": len(data), "duration_seconds": time.Since(started).Seconds(), "reason": "response_too_large"})
		return nil, s.abort(fail(fmt.Sprintf("Model response exceeds the %d MiB limit", maxModelResponseBytes>>20)))
	}
	reply, e := protocol.decode(data, request, index)
	if e != nil {
		return nil, e
	}
	if e = s.record("model_http_response", map[string]any{"number": index, "duration_seconds": time.Since(started).Seconds(), "response": reply.value}); e != nil {
		return nil, e
	}
	if reply.usage != nil {
		s.missingWireToolReference = reply.missingReference
		if e = s.record("resource_usage", reply.usage); e != nil {
			return nil, e
		}
	}
	response.Body = io.NopCloser(bytes.NewReader(data))
	response.ContentLength = int64(len(data))
	return response, nil
}
func (s *session) authorizationKey() string {
	key := s.key()
	if key == "" && s.config.Provider == "openai" {
		return "local-no-key"
	}
	return key
}
