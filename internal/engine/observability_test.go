// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func summary(t *testing.T, r engine.Result) journal.Summary {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.Directory, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		ID      string          `json:"id"`
		Summary journal.Summary `json:"execution_summary"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if v.ID != v.Summary.ExecutionID || v.Summary.SchemaVersion != 1 {
		t.Fatal(v)
	}
	return v.Summary
}
func TestExecutionSummaryNativeAndFailurePaths(t *testing.T) {
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		for _, mode := range []string{"success", "failure", "quit", "revision", "cancel"} {
			t.Run(op+"/"+mode, func(t *testing.T) {
				g, f := fixture(t)
				rr := resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
					if mode == "failure" {
						return resolver.Decision{}, errors.New("private detail")
					}
					if mode == "cancel" {
						return resolver.Decision{}, context.Canceled
					}
					return f.Resolve(ctx, stop)
				})
				en := newEngine(t, g, rr)
				q := engine.Request{Operation: op, Target: "main", Interactive: mode == "quit" || mode == "revision"}
				en.In = strings.NewReader("q\n")
				if mode == "revision" {
					en.In = strings.NewReader("r\nkeep both\na\n")
				}
				r, err := en.Run(context.Background(), q)
				s := summary(t, r)
				success := mode == "success" || mode == "revision"
				if s.Outcome.IntegrationCompleted != success || (s.Outcome.Status == "success") != success || s.Conflicts.Encountered != 1 || s.Conflicts.Files != 1 {
					t.Fatal(s)
				}
				code := failure.ExitCode(err)
				if mode == "cancel" {
					code = 1
				}
				if s.Outcome.ExitCode != code {
					t.Fatal(s.Outcome, err)
				}
				if success && (s.Conflicts.ResolvedByLLM != 1 || s.Conflicts.Unresolved != 0) {
					t.Fatal(s.Conflicts)
				}
				if !success && (s.Conflicts.ResolvedByLLM != 0 || s.Conflicts.Unresolved != 1) {
					t.Fatal(s.Conflicts)
				}
				if mode == "quit" && (s.Outcome.Status != "interrupted" || s.Outcome.ExitCode != 1) {
					t.Fatal(s.Outcome)
				}
				if mode == "revision" && (s.Resolution.Attempts != 2 || s.Resolution.UserRequestedRevisions != 1 || s.Resolution.AcceptedProposals != 1 || s.Resolution.RejectedProposals != 1) {
					t.Fatal(s.Resolution)
				}
			})
		}
	}
}
func TestNativeOnlySummaryRemainsTransient(t *testing.T) {
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		t.Run(op, func(t *testing.T) {
			g, f := fixture(t)
			testutil.Must(t, g, "checkout", "-b", "clean", "main~1")
			testutil.Commit(t, g, "other", "other\n", "other")
			ctx, m := journal.WithExecution(context.Background(), "fixture-version")
			r, err := newEngine(t, g, f).Run(ctx, engine.Request{Operation: op, Target: "main"})
			if err != nil || !r.Integrated || r.Directory != "" || m.Summary.LLM.ModelCalls != 0 {
				t.Fatal(r, err)
			}
			common, err := g.CommonDir(ctx)
			if err != nil {
				t.Fatal(err)
			}
			paths, _ := filepath.Glob(filepath.Join(common, "ez", "audits", "*", "run.json"))
			if len(paths) != 0 {
				t.Fatal(paths)
			}
		})
	}
}

func TestSummaryFailureAfterAcceptanceAndAfterIntegration(t *testing.T) {
	for _, kind := range []string{"git", "validation"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			q := engine.Request{Operation: "merge", Target: "main"}
			if kind == "git" {
				path := filepath.Join(g.Dir, ".git", "hooks", "pre-commit")
				if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				q.Validation = []string{"/bin/sh", "-c", "exit 17"}
			}
			r, err := newEngine(t, g, f).Run(context.Background(), q)
			if err == nil {
				t.Fatal("expected failure")
			}
			s := summary(t, r)
			if s.Outcome.Status != "failed" || s.Outcome.ExitCode != failure.ExitCode(err) || s.Outcome.Failure.Category != kind || s.Resolution.AcceptedProposals != 1 {
				t.Fatal(s)
			}
			if s.Outcome.IntegrationCompleted != (kind == "validation") {
				t.Fatal(s.Outcome)
			}
			if kind == "git" && s.Conflicts.ResolvedByLLM != 0 {
				t.Fatal("accepted proposal claimed integrated resolution")
			}
			if kind == "validation" && (s.Validation.Executions != 1 || s.Validation.Failed != 1) {
				t.Fatal(s.Validation)
			}
		})
	}
}
