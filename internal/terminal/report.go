// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package terminal provides best-effort presentation, independent of operation policy.
package terminal

import (
	"context"
	"fmt"
	"io"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

type Level int

const (
	Default Level = iota
	Quiet
	Verbose
)

// Reporter serializes progress and owns at most one animation. It never returns
// presentation errors into Git or resolver policy.
type Reporter struct {
	mu        sync.Mutex
	out       io.Writer
	level     Level
	tty       bool
	color     termstyle.Color
	secret    string
	tokensIn  int
	tokensOut int
	active    *activity
}
type activity struct {
	label  string
	start  time.Time
	cancel context.CancelFunc
	done   chan struct{}
}

func New(out io.Writer, level Level, secret string) *Reporter {
	if out == nil {
		out = io.Discard
	}
	return &Reporter{out: out, level: level, secret: secret, tty: termstyle.Capable(out), color: termstyle.For(out)}
}
func (r *Reporter) safe(s string) string {
	if r.secret != "" {
		s = strings.ReplaceAll(s, r.secret, "<redacted>")
	}
	return review.SafeText(s)
}
func (r *Reporter) clear() {
	if r.tty && r.active != nil {
		fmt.Fprint(r.out, "\r\x1b[2K")
	}
}
func (r *Reporter) line(style termstyle.Style, s string) {
	r.clear()
	fmt.Fprintln(r.out, r.color.Text(style, r.safe(s)))
}
func (r *Reporter) Info(format string, args ...any) {
	r.Highlight("", format, args...)
}

// Highlight adds emphasis to a progress or summary line.
func (r *Reporter) Highlight(style termstyle.Style, format string, args ...any) {
	if r == nil || r.level == Quiet {
		return
	}
	r.DiagnosticStyle(style, format, args...)
}
func (r *Reporter) Success(format string, args ...any) {
	r.Highlight(termstyle.Success, format, args...)
}
func (r *Reporter) Warning(format string, args ...any) {
	r.DiagnosticStyle(termstyle.Warning, format, args...)
}
func (r *Reporter) Detail(format string, args ...any) {
	if r == nil || r.level != Verbose {
		return
	}
	r.Info(format, args...)
}
func (r *Reporter) Diagnostic(format string, args ...any) {
	r.DiagnosticStyle("", format, args...)
}

// DiagnosticStyle adds emphasis to a line that is also visible in quiet mode.
func (r *Reporter) DiagnosticStyle(style termstyle.Style, format string, args ...any) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.line(style, fmt.Sprintf(format, args...))
}

// Begin emits one line for pipes, and an elapsed-time spinner for capable TTYs.
// The returned stop is idempotent and joins the animation goroutine.
func (r *Reporter) Begin(ctx context.Context, label string) func() {
	return r.begin(ctx, label, true)
}

// BeginTransient shows activity on a terminal without adding a permanent line.
func (r *Reporter) BeginTransient(ctx context.Context, label string) func() {
	return r.begin(ctx, label, false)
}

func (r *Reporter) begin(ctx context.Context, label string, persistent bool) func() {
	if r == nil || r.level == Quiet || (!persistent && !r.tty) {
		return func() {}
	}
	r.Stop()
	ctx, cancel := context.WithCancel(ctx)
	a := &activity{label: label, start: time.Now(), cancel: cancel, done: make(chan struct{})}
	r.mu.Lock()
	if persistent {
		r.line("", "git-ez: "+label+"...")
	}
	r.active = a
	if !persistent {
		fmt.Fprintf(r.out, "\r\x1b[2K  %s (0s)%s", r.safe(label), r.usageSuffix())
	}
	r.mu.Unlock()
	if !r.tty {
		close(a.done)
	} else {
		go func() {
			defer close(a.done)
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			frames := []string{"|", "/", "-", "\\"}
			i := 0
			for {
				select {
				case <-ctx.Done():
					r.mu.Lock()
					if r.active == a {
						r.clear()
					}
					r.mu.Unlock()
					return
				case <-ticker.C:
					r.mu.Lock()
					if r.active == a {
						fmt.Fprintf(r.out, "\r\x1b[2K  %s %s (%s)%s", frames[i%len(frames)], r.safe(a.label), time.Since(a.start).Truncate(time.Second), r.usageSuffix())
						i++
					}
					r.mu.Unlock()
				}
			}
		}()
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			cancel()
			<-a.done
			r.mu.Lock()
			if r.active == a {
				r.clear()
				r.active = nil
			}
			r.mu.Unlock()
		})
	}
}
func (r *Reporter) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	a := r.active
	r.mu.Unlock()
	if a != nil {
		a.cancel()
		<-a.done
		r.mu.Lock()
		if r.active == a {
			r.clear()
			r.active = nil
		}
		r.mu.Unlock()
	}
}

// Command formats literal argv for display; no shell evaluation takes place.
func Command(args []string) string {
	out := make([]string, len(args))
	for i, arg := range args {
		if arg != "" && strings.IndexFunc(arg, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_@%+=:,./-", r))
		}) < 0 {
			out[i] = arg
		} else {
			out[i] = "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
		}
	}
	return strings.Join(out, " ")
}

// NoteUsage accumulates per-request token counts so the spinner can display
// the cumulative usage of the current operation.
func (r *Reporter) NoteUsage(input, output int) {
	if r == nil || (input == 0 && output == 0) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tokensIn += input
	r.tokensOut += output
}

// usageSuffix renders the cumulative usage; callers must hold r.mu.
func (r *Reporter) usageSuffix() string {
	total := r.tokensIn + r.tokensOut
	if total == 0 {
		return ""
	}
	return " · " + FormatTokens(total) + " tokens"
}

// FormatTokens renders a token count compactly: 980, 12.4k, 3.2M, 1.1B.
// A value that rounds up to the next unit (999.999k) is promoted to it.
func FormatTokens(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	for _, tier := range [3]struct {
		limit  int
		unit   float64
		suffix string
	}{
		{1_000_000, 1_000, "k"},
		{1_000_000_000, 1_000_000, "M"},
		{0, 1_000_000_000, "B"},
	} {
		if tier.limit != 0 && n >= tier.limit {
			continue
		}
		value := math.Round(float64(n)/tier.unit*10) / 10
		if value < 1000 {
			return fmt.Sprintf("%.1f%s", value, tier.suffix)
		}
	}
	return fmt.Sprintf("%d", n)
}

// SetSecret updates redaction after native continuation loads model configuration.
func (r *Reporter) SetSecret(secret string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.secret = secret
}

func Count(n int, singular string) string {
	word := singular
	if n != 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}
