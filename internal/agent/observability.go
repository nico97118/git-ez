// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/firebase/genkit/go/ai"
	aix "github.com/firebase/genkit/go/ai/exp"
	"github.com/firebase/genkit/go/core/status"
	"github.com/firebase/genkit/go/core/tracing"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/openai/openai-go"
)

// Delegate model selection and response interpretation to Genkit's observer.
// The span wrapper adds monotonic elapsed timing without reading requests.
type executionInstrumentation struct{ execution *journal.Execution }

func (o executionInstrumentation) StartSpan(ctx context.Context, info *tracing.SpanInfo) (context.Context, tracing.Span) {
	started := time.Now()
	observer := aix.Observer{ModelDone: func(_ context.Context, c *aix.ModelCall) {
		values := map[string]int64{}
		if c.Response != nil && c.Response.Usage != nil {
			u := c.Response.Usage
			values = usageValues(u)
		}
		o.execution.Model(c.Model, c.Err != nil, time.Since(started), values)
	}}
	return observer.StartSpan(ctx, info)
}
func usageValues(u *ai.GenerationUsage) map[string]int64 {
	return map[string]int64{"input_tokens": int64(u.InputTokens), "output_tokens": int64(u.OutputTokens), "total_tokens": int64(u.TotalTokens), "reasoning_tokens": int64(u.ThoughtsTokens), "cached_input_tokens": int64(u.CachedContentTokens), "cache_write_tokens": int64(u.CacheWriteTokens)}
}
func providerFailure(err error, httpStatus int) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return transportFailure(err)
	}
	if errors.Is(err, status.ErrInvalidOutput) {
		return journal.Attribute(err, "resolution", "invalid_model_output", "resolution")
	}
	var api *openai.Error
	// Ollama returns an untyped error for HTTP failures. Use the status
	// observed by our transport, never an error string or response body.
	if errors.As(err, &api) {
		httpStatus = api.StatusCode
	} else if httpStatus < 400 {
		return err
	}
	code := "unknown"
	switch httpStatus {
	case 401:
		code = "authentication_failed"
	case 403:
		code = "authorization_failed"
	case 404:
		code = "resource_not_found"
	case 429:
		code = "rate_or_quota_limited"
	case 503:
		code = "service_unavailable"
	}
	return journal.Attribute(err, "provider", code, "resolution")
}

func transportFailure(err error) error {
	code := "network_error"
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		code = "timeout"
	}
	return journal.Attribute(err, "provider", code, "resolution")
}
