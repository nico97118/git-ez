// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package terminal

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nico97118/git-ez-go/internal/journal"
)

func TestPipedLevelsAndRedaction(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, level := range []Level{Quiet, Default, Verbose} {
		var out bytes.Buffer
		r := New(&out, level, "secret")
		done := r.Begin(context.Background(), "Waiting secret\x1b")
		r.Info("progress")
		r.Detail("tool metadata")
		done()
		done()
		r.Stop()
		r.Diagnostic("warning secret\x1b")
		text := out.String()
		if strings.ContainsAny(text, "\x1b\r") || strings.Contains(text, "secret") || !strings.Contains(text, "warning <redacted>") {
			t.Fatal(text)
		}
		if strings.Contains(text, "progress") != (level != Quiet) || strings.Contains(text, "tool metadata") != (level == Verbose) {
			t.Fatal(level, text)
		}
	}
}
func TestAnimationJoinsOnCancellationAndStop(t *testing.T) {
	for _, cancelFirst := range []bool{false, true} {
		var out bytes.Buffer
		r := New(&out, Default, "")
		r.tty = true
		ctx, cancel := context.WithCancel(context.Background())
		done := r.Begin(ctx, "Waiting")
		if cancelFirst {
			cancel()
		}
		done()
		r.Stop()
		cancel()
		r.Diagnostic("Finished")
		// Read only after joining. No exact frame or wall-clock assertion.
		if !strings.HasSuffix(out.String(), "Finished\n") || r.active != nil {
			t.Fatal(out.String())
		}
	}
}
func TestFormatTokens(t *testing.T) {
	cases := map[int]string{0: "0", 1: "1", 999: "999", 1000: "1.0k", 12400: "12.4k", 999999: "1.0M", 1234567: "1.2M", 999999999: "1.0B", 1100000000: "1.1B"}
	for n, want := range cases {
		if got := FormatTokens(n); got != want {
			t.Fatal(n, got, want)
		}
	}
}

func TestTransientSpinnerShowsCumulativeTokens(t *testing.T) {
	var out bytes.Buffer
	r := New(&out, Default, "")
	r.tty = true
	r.NoteUsage(12400, 5600)
	done := r.BeginTransient(context.Background(), "Waiting")
	time.Sleep(150 * time.Millisecond)
	done()
	if !strings.Contains(out.String(), "· 18.0k tokens") {
		t.Fatal(out.String())
	}
	var empty bytes.Buffer
	e := New(&empty, Default, "")
	e.tty = true
	done = e.BeginTransient(context.Background(), "Waiting")
	time.Sleep(150 * time.Millisecond)
	done()
	if strings.Contains(empty.String(), "tokens") {
		t.Fatal(empty.String())
	}
}

func TestCommandKeepsArgumentBoundaries(t *testing.T) {
	if got := Command([]string{"make", "a b", "x'y", ""}); got != "make 'a b' 'x'\"'\"'y' ''" {
		t.Fatal(got)
	}
}

type unavailableWriter struct{}

func (unavailableWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func TestUnavailableReportingDoesNotBlockLifecycle(t *testing.T) {
	r := New(unavailableWriter{}, Verbose, "")
	r.tty = true
	stop := r.Begin(context.Background(), "Waiting")
	r.Detail("Metadata")
	stop()
	r.Stop()
	r.Diagnostic("Failure remains an operation result, not a reporting decision")
}

func TestCommandQuotingDoesNotExecuteShellSyntax(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "must-not-exist")
	for _, value := range []string{"", "simple", "O'Reilly", "$(touch " + marker + ")", "line\nsecond", "semi;touch " + marker} {
		raw, err := exec.Command("/bin/sh", "-c", "printf '%s' "+Command([]string{value})).Output()
		if err != nil || string(raw) != value {
			t.Fatal(string(raw), err, value)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("shell injection executed", err)
	}
}

func TestModelAdviceUsesOnlyKnownCodes(t *testing.T) {
	for code, want := range map[string]string{
		"network_error": "ez.endpoint", "timeout": "ez.timeout",
		"authentication_failed": "ez.apiKeyEnv", "authorization_failed": "permissions",
		"resource_not_found": "ez.model", "rate_or_quota_limited": "quota",
		"service_unavailable":   "retry later",
		"malformed_response":    "ez.provider",
		"response_truncated":    "ez.modelMaxOutputTokens",
		"response_too_large":    "16 MiB",
		"context_wall_exceeded": "ez.modelContextTokens",
	} {
		if got := ModelAdvice(&journal.Failure{Category: "provider", Code: code}); !strings.Contains(got, want) {
			t.Errorf("%s: %q", code, got)
		}
	}
	for code, want := range map[string]string{
		"invalid_model_output": "invalid response",
		"no_valid_analysis":    "without analysis",
		"no_verified_proposal": "git diff",
		"model_request_limit":  "ez.agentMaxTurns",
		"tool_request_limit":   "ez.agentMaxToolCalls",
	} {
		if got := ModelAdvice(&journal.Failure{Category: "resolution", Code: code}); !strings.Contains(got, want) {
			t.Errorf("%s: %q", code, got)
		}
	}
	for _, problem := range []*journal.Failure{nil, {Category: "validation", Code: "timeout"}, {Category: "provider", Code: "unknown\x1b[2J"}, {Category: "provider", Code: "no_valid_analysis"}, {Category: "resolution", Code: "timeout"}} {
		if got := ModelAdvice(problem); got != "" {
			t.Errorf("%+v: %q", problem, got)
		}
	}
}
