// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/validation"
)

// A diagnostic storage error must not become a process-copy error or change the
// check's exit status. The bounded preview is filtered before it is clipped.
type optionalDiagnostic struct {
	mu      sync.Mutex
	closed  bool
	capture *journal.Capture
	preview validationCapture
	filter  io.WriteCloser
	err     error
}

func newDiagnostic(j *journal.Journal, name string) *optionalDiagnostic {
	d := &optionalDiagnostic{preview: validationCapture{limit: 8192}}
	d.capture, d.err = j.Capture(name)
	d.filter = j.FilterWriter(&d.preview)
	return d
}
func (d *optionalDiagnostic) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return len(p), nil
	}
	_, _ = d.filter.Write(p)
	if d.capture != nil && d.err == nil {
		_, d.err = d.capture.Write(p)
	}
	return len(p), nil
}
func (d *optionalDiagnostic) finish(started bool) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	_ = d.filter.Close()
	if d.capture != nil {
		if started {
			if err := d.capture.Close(); d.err == nil {
				d.err = err
			}
		} else {
			_ = d.capture.Abort()
		}
	}
	return started && d.err == nil
}
func (s *session) diagnosticWarning(v *validation.Result, stream string) {
	warning := fmt.Sprintf("Validation %s evidence is incomplete; validation status is unchanged. Rerun the validation command to recover missing diagnostics.", stream)
	v.Incomplete = true
	v.Warnings = append(v.Warnings, warning)
	if s.engine.Err != nil {
		terminal.AuditWarning(s.engine.Err, warning)
	}
}

type proposalCheck struct {
	evidence   *validation.Result
	failure    error
	diagnostic string
}

// A revision can address a nonzero test result. Launch errors, signals and
// timeouts do not establish that the proposal failed its tests.
func (c proposalCheck) retryable() bool {
	v := c.evidence
	if v == nil || v.Status != validation.Failed || v.ReturnCode == nil {
		return false
	}
	// Retry ordinary failures only. The shell reports launch errors as
	// 126/127 and can encode child signals as 128 + signal number.
	code := *v.ReturnCode
	return code > 0 && code < 126
}

// A failed check is reviewable. An audit failure or uncertain cleanup stops review.
func (s *session) checkProposal(a *proposalAttempt) (proposalCheck, error) {
	var check proposalCheck
	result, validationErr := s.validate(a)
	check.evidence = result
	check.failure = validationErr
	if cleanupUncertain(validationErr) {
		return check, validationErr
	}
	if s.ctx.Err() != nil {
		return check, s.ctx.Err()
	}
	if validationErr != nil {
		// Publication errors cannot be treated as an ordinary check failure.
		if failure.IsKind(validationErr, failure.Audit) {
			return check, validationErr
		}
		diagnostic := validationErr.Error()
		for _, stream := range []string{"stdout", "stderr"} {
			var raw []byte
			var err error
			available, preview := result.Stream(stream)
			if available {
				raw, err = a.Artifacts.Window("validation."+stream, 0, int64(s.engine.Config.ToolOutputBytes))
			} else {
				err = fmt.Errorf("Current validation diagnostic unavailable")
			}
			if err != nil {
				diagnostic += "\nValidation output incomplete.\n" + preview
			} else {
				diagnostic += "\n" + string(raw)
				if info, err := os.Stat(filepath.Join(a.Artifacts.Directory, "validation."+stream)); err == nil && info.Size() > int64(len(raw)) {
					diagnostic += "\n[Validation diagnostic truncated]"
				}
			}
		}
		check.diagnostic = string(s.journal.Redact([]byte(diagnostic)))
	}
	return check, nil
}
