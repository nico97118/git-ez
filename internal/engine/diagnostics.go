// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"sync"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/pager"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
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
func (s *session) diagnosticWarning(v map[string]any, stream string) {
	warning := fmt.Sprintf("Validation %s evidence is incomplete; validation status is unchanged. Rerun the validation command to recover missing diagnostics.", stream)
	v["diagnostics_incomplete"] = true
	warnings, _ := v["diagnostic_warnings"].([]string)
	v["diagnostic_warnings"] = append(warnings, warning)
	if s.engine.Err != nil {
		fmt.Fprintln(s.engine.Err, "git-ez: warning:", warning)
	}
}

func (s *session) showCheckLogs(ctx context.Context, out io.Writer, attempt *journal.Journal, command string, validation map[string]any) error {
	return pager.DisplayRendered(ctx, s.engine.Git, out, func(dst io.Writer, _ termstyle.Color) error {
		if _, err := fmt.Fprintln(dst, "Check logs\n  Command: "+review.SafeText(command)); err != nil {
			return err
		}
		if code, ok := validation["returncode"].(int); ok {
			if _, err := fmt.Fprintf(dst, "  Exit code: %d\n", code); err != nil {
				return err
			}
		}
		for _, stream := range []string{"stdout", "stderr"} {
			if validation[stream+"_available"] == true {
				file, err := attempt.OpenEvidence("validation." + stream)
				if err == nil {
					_, err = fmt.Fprintln(dst, "\n"+stream)
					if err == nil {
						err = review.WriteSafe(dst, file)
					}
					file.Close()
					if err != nil {
						return err
					}
					continue
				}
			}
			preview, _ := validation[stream+"_preview"].(string)
			if _, err := fmt.Fprintf(dst, "\n%s (incomplete evidence)\n%s\n", stream, review.SafeText(preview)); err != nil {
				return err
			}
		}
		return nil
	})
}

type proposalCheck struct {
	status     string
	failed     bool
	diagnostic string
}

// A failed check is reviewable. An audit failure or uncertain cleanup stops review.
func (s *session) checkProposal(j *journal.Journal, record map[string]any) (proposalCheck, error) {
	var check proposalCheck
	if len(s.request.Validation) == 0 {
		return check, nil
	}
	status, validationErr := s.validate(true)
	check.status = status
	validation := maps.Clone(s.journal.View["validation"].(map[string]any))
	record["validation"] = validation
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
		check.failed = true
		diagnostic := validationErr.Error()
		for _, stream := range []string{"stdout", "stderr"} {
			var raw []byte
			var err error
			if validation[stream+"_available"] == true {
				raw, err = s.journal.Window("validation."+stream, 0, int64(s.engine.Config.ToolOutputBytes))
			} else {
				err = fmt.Errorf("Current validation diagnostic unavailable")
			}
			if err != nil {
				preview, _ := validation[stream+"_preview"].(string)
				diagnostic += "\nValidation output incomplete.\n" + preview
			} else {
				diagnostic += "\n" + string(raw)
				if info, err := os.Stat(filepath.Join(s.journal.Directory, "validation."+stream)); err == nil && info.Size() > int64(len(raw)) {
					diagnostic += "\n[Validation diagnostic truncated]"
				}
			}
		}
		check.diagnostic = string(s.journal.Redact([]byte(diagnostic)))
	}
	// Per-attempt streams remain distinct even when the next validation runs.
	for _, stream := range []string{"stdout", "stderr"} {
		if validation[stream+"_available"] != true {
			continue
		}
		if e := s.journal.CopyTo(j, "validation."+stream); e != nil {
			validation[stream+"_available"] = false
			s.diagnosticWarning(validation, stream)
		}
	}
	record["validation_diagnostic"] = check.diagnostic
	return check, nil
}
