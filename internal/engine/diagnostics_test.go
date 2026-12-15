// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/audit"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/validation"
)

func TestOptionalValidationDiagnosticsPreserveCheckAndIntegrationStatus(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		for _, stream := range []string{"stdout", "stderr"} {
			for _, exit := range []int{0, 7} {
				t.Run(fmt.Sprintf("interactive=%v/%s/exit=%d", interactive, stream, exit), func(t *testing.T) {
					g, f := fixture(t)
					wrapped := resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
						if err := os.MkdirAll(filepath.Join(stop.ArtifactDirectory, "validation."+stream), 0700); err != nil {
							return resolver.Decision{}, err
						}
						return f.Resolve(ctx, stop)
					})
					e := newEngine(t, g, wrapped)
					e.Config.ValidationAttempts = 1
					key := "diagnostic-secret"
					e.Config.APIKey = &key
					e.In = strings.NewReader("a\nq\n")
					var warnings bytes.Buffer
					e.Err = &warnings
					e.Report = terminal.New(&warnings, terminal.Quiet, "")
					result, err := e.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: interactive, Validation: []string{"/bin/sh", "-c", fmt.Sprintf("printf 'available diagnostic-secret'; printf 'available diagnostic-secret' >&2; exit %d", exit)}})
					if (result.FinalValidation == validation.Failed) != (exit != 0) {
						t.Fatal("diagnostic loss changed final check status", result, err)
					}
					if exit == 0 && strings.Contains(warnings.String(), "Validation failed") {
						t.Fatal(warnings.String())
					}
					if (err == nil) != (exit == 0) {
						t.Fatal(result, err)
					}
					if !result.Integrated {
						t.Fatal(result, err)
					}
					data := view(t, result)
					v := data["validation"].(map[string]any)
					want := "passed"
					if exit != 0 {
						want = "failed"
					}
					if v["status"] != want || v["returncode"] != float64(exit) || v["diagnostics_incomplete"] != true || v[stream+"_available"] != false {
						t.Fatal(v)
					}
					preview, _ := v[stream+"_preview"].(string)
					if !strings.Contains(preview, "available <redacted>") || strings.Contains(preview, key) || !strings.Contains(warnings.String(), "Rerun") {
						t.Fatal(v, warnings.String())
					}
					if exit == 0 && data["status"] != "succeeded" {
						t.Fatal(data)
					}
					if interactive && exit != 0 {
						record := data["reviews"].([]any)[0].(map[string]any)
						if result.ResolverCalls != 1 || record["decision"] != "accept" || record["application"] != "staged" ||
							record["validation"].(map[string]any)["status"] != "failed" {
							t.Fatal("explicit approval must preserve the failed check in the audit", result, record)
						}
					}
				})
			}
		}
	}
}

func TestOptionalAttemptDiagnosticLossDoesNotBlockAcceptance(t *testing.T) {
	for _, stream := range []string{"stdout", "stderr"} {
		t.Run(stream, func(t *testing.T) {
			g, f := fixture(t)
			wrapped := resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
				data, err := os.ReadFile(filepath.Join(stop.ArtifactDirectory, "run.json"))
				if err != nil {
					return resolver.Decision{}, err
				}
				var run map[string]any
				if err = json.Unmarshal(data, &run); err != nil {
					return resolver.Decision{}, err
				}
				reviews := run["reviews"].([]any)
				attempt := reviews[len(reviews)-1].(map[string]any)["artifacts"].(string)
				if err = os.Mkdir(filepath.Join(stop.ArtifactDirectory, attempt, "validation."+stream), 0700); err != nil {
					return resolver.Decision{}, err
				}
				return f.Resolve(ctx, stop)
			})
			e := newEngine(t, g, wrapped)
			e.In = strings.NewReader("a\n")
			var warnings bytes.Buffer
			e.Err = &warnings
			e.Report = terminal.New(&warnings, terminal.Quiet, "")
			result, err := e.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true, Validation: []string{"/bin/sh", "-c", "printf stdout; printf stderr >&2"}})
			if err != nil || !result.Integrated {
				t.Fatal(result, err)
			}
			data := view(t, result)
			attempt := data["reviews"].([]any)[0].(map[string]any)
			v := attempt["validation"].(map[string]any)
			if v["status"] != "passed" || v[stream+"_available"] != false || v["diagnostics_incomplete"] != true || !strings.Contains(warnings.String(), "incomplete") {
				t.Fatal(v, warnings.String())
			}
			if data["validation"].(map[string]any)[stream+"_available"] != true {
				t.Fatal("Available root evidence was discarded")
			}
		})
	}
}

func TestReviewStoppedBeforeFinalCheck(t *testing.T) {
	g, f := fixture(t)
	e := newEngine(t, g, f)
	e.In = strings.NewReader("q\n")
	r, err := e.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true, Validation: []string{"true"}})
	if err == nil || r.Integrated || !strings.Contains(err.Error(), "stopped by user") {
		t.Fatalf("expected user stop before integration: %+v %v", r, err)
	}
	data := view(t, r)
	attempt := data["reviews"].([]any)[0].(map[string]any)
	if r.Status != "interrupted" || data["status"] != r.Status || attempt["status"] != r.Status || summary(t, r).Outcome.Status != r.Status {
		t.Fatal("inconsistent quit status", r, data)
	}
	if data["validation"].(map[string]any)["status"] != "not_reached" || attempt["validation"].(map[string]any)["status"] != "passed" {
		t.Fatal("proposal check leaked into final validation", data)
	}
	if _, err := os.Stat(filepath.Join(r.Directory, "validation.stdout")); !os.IsNotExist(err) {
		t.Fatal("unexpected final diagnostics", err)
	}
	if r.FinalValidation != validation.NotReached {
		t.Fatalf("unexpected final check status %q", r.FinalValidation)
	}
}

func TestConflictAuditMatchesFilteredUserFeedback(t *testing.T) {
	g, f := fixture(t)
	en := newEngine(t, g, f)
	// A second pass would also match the text inside the replacement marker.
	key := "redacted"
	en.Config.APIKey = &key
	en.In = strings.NewReader("r\nkeep redacted in the file\na\n")
	r := run(t, en, engine.Request{Operation: "merge", Target: "main", Interactive: true})
	var out bytes.Buffer
	if err := audit.Conflicts(t.Context(), g, nil, &r.Directory, "1", "", true, &out); err != nil {
		t.Fatal(err)
	}
	var data struct {
		Detail struct{ Reviews []map[string]any }
	}
	if err := json.Unmarshal(out.Bytes(), &data); err != nil || len(data.Detail.Reviews) != 2 || len(f.Calls) != 2 {
		t.Fatal(err, out.String())
	}
	reviews := data.Detail.Reviews
	want := f.Calls[1].Review.Feedback
	if want != "keep <redacted> in the file" || reviews[0]["user_feedback"] != want || reviews[1]["feedback"] != want {
		t.Fatalf("resolver received %q, audit recorded %q and replayed %q", want, reviews[0]["user_feedback"], reviews[1]["feedback"])
	}
}

func TestConflictAuditRestoresRetryFeedback(t *testing.T) {
	g, f := fixture(t)
	en := newEngine(t, g, f)
	en.In = strings.NewReader("a\n")
	en.Config.ValidationAttempts = 2
	en.Config.ToolOutputBytes = 1024
	key := "diagnostic-secret"
	en.Config.APIKey = &key
	check := "if test -f .git/MERGE_HEAD; then echo retry-output; printf '%02000d' 0; echo OUTSIDE_WINDOW; echo diagnostic-secret >&2; exit 7; fi"
	r := run(t, en, engine.Request{Operation: "merge", Target: "main", Interactive: true, Validation: []string{"/bin/sh", "-c", check}})
	want := f.Calls[1].Review.Feedback
	if strings.Contains(want, "OUTSIDE_WINDOW") || !strings.Contains(want, "[Validation diagnostic truncated]") || !strings.Contains(want, "retry-output") || !strings.Contains(want, "<redacted>") {
		t.Fatal(want)
	}
	verify := func(path string) {
		t.Helper()
		var out bytes.Buffer
		if err := audit.Conflicts(t.Context(), g, nil, &path, "1", "", true, &out); err != nil {
			t.Fatal(err)
		}
		var data struct {
			Detail struct{ Reviews []map[string]any }
		}
		if err := json.Unmarshal(out.Bytes(), &data); err != nil || len(data.Detail.Reviews) != 2 {
			t.Fatal(err, out.String())
		}
		if got := data.Detail.Reviews[1]["feedback"]; got != want || strings.Contains(out.String(), key) {
			t.Errorf("audit feedback differs from resolver input (%d bytes)", len(want))
		}
		out.Reset()
		var err error
		if strings.HasSuffix(path, ".audit") {
			err = audit.ShowArchive(t.Context(), path, false, true, &out, nil)
		} else {
			err = audit.ConsultTo(t.Context(), g, "inspect", nil, &path, true, nil, &out, nil)
		}
		first, second, found := strings.Cut(out.String(), "## Attempt 2")
		second, _, _ = strings.Cut(second, "Final/run validation")
		if err != nil || !found || !strings.Contains(first, "validation_diagnostic: Validation failed with code 7") ||
			!strings.Contains(second, "feedback: "+want) || !strings.Contains(second, "validation_diagnostic: Validation failed with code 7") || strings.Contains(out.String(), key) {
			t.Errorf("inspect lost or misattributed the diagnostic or feedback in %s: %v", path, err)
		}
	}
	verify(r.Directory)
	gitdir, err := g.GitDir(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(r.Directory, "run.json")
	report := journal.ExecutionReport{SchemaVersion: 1, AuditPath: &manifest, Summary: summary(t, r)}
	var warnings bytes.Buffer
	if err := audit.Publish(t.Context(), gitdir, report, &warnings); err != nil || warnings.Len() > 0 {
		t.Fatal(err, warnings.String())
	}
	verify(filepath.Join(r.Directory, "evidence.audit"))
}

func TestRetryDiagnosticLossPreservesCheckAndResolverInput(t *testing.T) {
	g, f := fixture(t)
	rr := resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		if len(f.Calls) == 0 {
			if err := os.Mkdir(filepath.Join(stop.ArtifactDirectory, "proposal-0001", "validation.json"), 0700); err != nil {
				return resolver.Decision{}, err
			}
		}
		return f.Resolve(ctx, stop)
	})
	en := newEngine(t, g, rr)
	en.Config.ValidationAttempts = 2
	en.In = strings.NewReader("a\n")
	var warnings bytes.Buffer
	en.Err = &warnings
	r := run(t, en, engine.Request{Operation: "merge", Target: "main", Interactive: true, Validation: []string{"/bin/sh", "-c", "if test -f .git/MERGE_HEAD; then echo retry-marker; exit 7; fi"}})
	first := view(t, r)["reviews"].([]any)[0].(map[string]any)
	check := first["validation"].(map[string]any)
	if !r.Integrated || r.FinalValidation != validation.Passed || len(f.Calls) != 2 || !strings.Contains(f.Calls[1].Review.Feedback, "retry-marker") ||
		check["status"] != "failed" || check["diagnostics_incomplete"] != true || first["diagnostic_sha256"] != nil || !strings.Contains(warnings.String(), "evidence is incomplete") {
		t.Fatal(r, first, warnings.String())
	}
	var out bytes.Buffer
	if err := audit.Conflicts(t.Context(), g, nil, &r.Directory, "1", "", true, &out); err != nil || !strings.Contains(out.String(), "review_feedback_unavailable") || strings.Contains(out.String(), `"feedback":`) {
		t.Fatal(err, out.String())
	}
}

func TestRepeatedLargeCheckOutputsLeaveReadableAudit(t *testing.T) {
	g, f := fixture(t)
	en := newEngine(t, g, f)
	en.Config.ToolOutputBytes = 1_000_000
	en.Config.ValidationAttempts = 6
	en.In = strings.NewReader("a\n")
	en.Err = &bytes.Buffer{}
	q := engine.Request{Operation: "merge", Target: "main", Interactive: true, Validation: []string{"/bin/sh", "-c", "if test -f .git/MERGE_HEAD; then awk 'BEGIN{for(i=0;i<100000;i++)print \"123456789\"}' ; awk 'BEGIN{for(i=0;i<100000;i++)print \"123456789\"}' >&2; exit 1;fi"}}
	r, err := en.Run(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	readErr := audit.Conflicts(context.Background(), g, nil, &r.Directory, "1", "", true, &out)
	data, err := os.Stat(filepath.Join(r.Directory, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Integrated || r.FinalValidation != "passed" || r.ResolverCalls != 6 || readErr != nil || data.Size() > 1<<20 {
		t.Fatal(r, readErr, data.Size())
	}
	second := view(t, r)["reviews"].([]any)[1].(map[string]any)
	t.Logf("six checks with 12 MB of diagnostics, manifest %d bytes", data.Size())
	if !bytes.Contains(out.Bytes(), []byte(`"feedback_truncated":true`)) || !bytes.Contains(out.Bytes(), []byte("123456789")) || out.Len() > 200_000 {
		t.Fatalf("expected bounded retry previews, got %d bytes", out.Len())
	}
	if second["feedback_from_review_id"] == nil || second["feedback"] != nil || second["validation_diagnostic"] != nil || second["resolution"] != nil || second["decision_sha256"] == nil || bytes.Contains(out.Bytes(), []byte("proposal_decision_unavailable")) {
		t.Fatal("missing or duplicated review evidence", second)
	}
}
