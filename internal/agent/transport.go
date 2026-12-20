// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
)

// One attempt shares admission, evidence and recovery across ordinary calls,
// nested summaries and retries. The HTTP transport has no access to Git tools.
type modelCalls struct {
	sessionEvidence
	budget                   requestBudget
	recovery                 contextRecovery
	lastStatus               int
	lengthLimited            bool
	missingWireToolReference bool
}

func (c *modelCalls) begin(provider string, request map[string]any, size int) (int, error) {
	index, admitted := c.budget.reserveModel()
	if !admitted {
		return 0, c.abort(journal.Attribute(fail("Actual model request limit exceeded"), "resolution", "model_request_limit", "resolution"))
	}
	return index, c.record("model_request", map[string]any{"number": index, "provider": provider, "request": request, "input_bytes": size})
}

func (c *modelCalls) rejected(index, status int, body []byte, started time.Time) {
	event := map[string]any{"number": index, "duration_seconds": time.Since(started).Seconds(), "status_code": status}
	if wall := classifyContextRejection(status, body); wall != nil {
		c.recovery.rejection.Store(wall)
		event["classification"] = "context_too_long"
		event["classification_detail"] = wall.message
	}
	_ = c.record("model_http_failure", event)
}

type providerTransport struct {
	base     http.RoundTripper
	target   *url.URL
	key      func() string
	protocol providerProtocol
	calls    *modelCalls
	progress func(context.Context, int, []byte) func()
}

func (t *providerTransport) RoundTrip(original *http.Request) (*http.Response, error) {
	t.calls.lastStatus = 0
	t.calls.lengthLimited = false
	r := original.Clone(original.Context())
	defer r.Body.Close()
	if r.URL.Scheme != t.target.Scheme || r.URL.Host != t.target.Host {
		return nil, t.calls.abort(fail("Provider attempted a different endpoint"))
	}
	request, raw, e := t.protocol.prepare(r.Context(), r.Body)
	if e != nil {
		return nil, t.calls.abort(e)
	}
	index, e := t.calls.begin(t.protocol.provider, request, len(raw))
	if e != nil {
		return nil, e
	}
	r.Header.Del("Authorization")
	if key := t.key(); key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	r.URL = t.target
	r.Body = io.NopCloser(bytes.NewReader(raw))
	r.ContentLength = int64(len(raw))
	r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil }
	done := t.progress(r.Context(), index, raw)
	defer done()
	started := time.Now()
	response, e := t.base.RoundTrip(r)
	if e != nil {
		_ = t.calls.record("model_http_failure", map[string]any{"number": index, "duration_seconds": time.Since(started).Seconds(), "error_type": fmt.Sprintf("%T", e)})
		if r.Context().Err() != nil {
			return nil, r.Context().Err()
		}
		return nil, transportFailure(failure.Wrap(failure.Execution, "Model HTTP transport failed", e))
	}
	t.calls.lastStatus = response.StatusCode
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		// Classify the real provider error before it is scrubbed. A context
		// rejection is recorded so the session can recover; the body itself
		// still never leaves the transport beyond bounded local diagnostics.
		errorBody, _ := io.ReadAll(io.LimitReader(response.Body, maxContextWallProbeBytes))
		_ = response.Body.Close()
		t.calls.rejected(index, response.StatusCode, errorBody, started)
		response.Body = io.NopCloser(strings.NewReader(`{"error":{"message":"Provider HTTP failure","type":"provider_error"}}`))
		response.Header = response.Header.Clone()
		response.Header.Del("Location")
		response.ContentLength = -1
		return response, nil
	}
	return t.readResponse(r.Context(), response, request, index, started)
}

func (t *providerTransport) readResponse(ctx context.Context, response *http.Response, request map[string]any, index int, started time.Time) (*http.Response, error) {
	data, e := io.ReadAll(io.LimitReader(response.Body, maxModelResponseBytes+1))
	_ = response.Body.Close()
	if e != nil {
		_ = t.calls.record("model_body_failure", map[string]any{"number": index, "received_bytes": len(data), "duration_seconds": time.Since(started).Seconds(), "error_type": fmt.Sprintf("%T", e)})
		if cancelled := ctx.Err(); cancelled != nil {
			return nil, t.calls.abort(cancelled)
		}
		return nil, t.calls.abort(failure.Wrap(failure.Execution, "Cannot read complete model response", e))
	}
	if len(data) > maxModelResponseBytes {
		_ = t.calls.record("model_body_failure", map[string]any{"number": index, "received_bytes": len(data), "duration_seconds": time.Since(started).Seconds(), "reason": "response_too_large"})
		err := fail(fmt.Sprintf("Model response exceeds the %d MiB limit", maxModelResponseBytes>>20))
		return nil, t.calls.abort(journal.Attribute(err, "provider", "response_too_large", "resolution"))
	}
	reply, e := t.protocol.decode(data, request, index)
	if e != nil {
		return nil, e
	}
	if e = t.calls.record("model_http_response", map[string]any{"number": index, "duration_seconds": time.Since(started).Seconds(), "response": reply.value}); e != nil {
		return nil, e
	}
	if reply.usage != nil {
		t.calls.lengthLimited = reply.lengthLimited
		t.calls.missingWireToolReference = reply.missingReference
		if e = t.calls.record("resource_usage", reply.usage); e != nil {
			return nil, e
		}
	}
	response.Body = io.NopCloser(bytes.NewReader(data))
	response.ContentLength = int64(len(data))
	return response, nil
}
