// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nico97118/git-ez-go/internal/audit"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/locking"
	"github.com/nico97118/git-ez-go/internal/process"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestGlobalInteractiveProposalActions(t *testing.T) {
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		for _, choice := range []string{"accept", "stop", "eof", "revise", "low-confidence", "resolver-error"} {
			t.Run(op+"/"+choice, func(t *testing.T) {
				g, f := fixture(t)
				var index string
				calls := 0
				rr := resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
					calls++
					content, e := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
					if e != nil {
						t.Fatal(e)
					}
					if calls == 1 {
						index = testutil.Must(t, g, "ls-files", "--stage")
					} else if string(content) != fmt.Sprintf("revision %d\n", calls-1) || testutil.Must(t, g, "ls-files", "--stage") != index {
						t.Fatal("revision lost the last proposal or changed the conflict index")
					}
					if stop.Review == nil || stop.Review.Round != calls {
						t.Fatal("missing authoritative review mission")
					}
					if calls > 1 && (stop.Review.Feedback != "keep both" || len(stop.Review.Previous) != calls-1) {
						t.Fatal("lost user feedback/history", stop.Review)
					}
					for _, prev := range stop.Review.Previous {
						if _, err := os.Stat(filepath.Join(prev.Directory, "file-0001.txt")); err != nil {
							t.Fatal("proposal removed during revision", err)
						}
					}
					// The checkout remains locked throughout the resolver and every review.
					lockCtx, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
					defer cancel()
					if lock, e := locking.Acquire(lockCtx, g); e == nil {
						lock.Close()
						t.Fatal("checkout lock lost")
					}
					decision, e := f.Resolve(ctx, stop)
					if choice == "revise" {
						testutil.Write(t, g, "file.txt", fmt.Sprintf("revision %d\n", calls))
					}
					if choice == "low-confidence" {
						decision.Confidence = .01
					}
					if choice == "resolver-error" {
						return decision, errors.New("fixture resolver failure")
					}
					return decision, e
				})
				en := newEngine(t, g, rr)
				var out, diagnostics bytes.Buffer
				en.Out = &out
				en.Err = &diagnostics
				answers := "a\n"
				if choice == "stop" {
					answers = "q\n"
				}
				if choice == "eof" {
					answers = ""
				}
				if choice == "revise" {
					answers = "r\nkeep both\nr\nkeep both\na\n"
				}
				en.In = strings.NewReader(answers)
				r, e := en.Run(context.Background(), engine.Request{Operation: op, Target: "main", Interactive: true})
				success := choice == "accept" || choice == "revise" || choice == "low-confidence"
				if success != (e == nil && r.Integrated) {
					t.Fatal(r, e)
				}
				if !success {
					content, _ := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
					if string(content) != "combined\n" || index == "" || testutil.Must(t, g, "ls-files", "--stage") != index {
						t.Fatal("stop changed the last proposal or index")
					}
				}
				reviews := view(t, r)["reviews"].([]any)
				want := 1
				if choice == "revise" {
					want = 3
				}
				if len(reviews) != want {
					t.Fatal("separate proposal evidence lost", len(reviews))
				}
				for _, item := range reviews {
					record := item.(map[string]any)
					testutil.AuditFile(t, r.Directory, "proposals.jsonl", record["artifacts"].(string), "decision.json")
				}
				if choice == "low-confidence" {
					record := reviews[0].(map[string]any)
					if record["decision"] != "accept" || record["application"] != "staged" {
						t.Fatal("explicit approval did not stage the low-confidence proposal", record)
					}
					if output := diagnostics.String(); !strings.Contains(output, "[a] Accept 1 file") ||
						!strings.Contains(output, "Reported confidence: 1% · below 80% auto threshold") {
						t.Fatal("unexpected low-confidence review", output)
					}
				}
				lock, e := locking.Acquire(context.Background(), g)
				if e != nil {
					t.Fatal(e)
				}
				lock.Close()
			})
		}
	}
}

type reviewReader struct {
	action func()
	reader io.Reader
	called bool
}

func (r *reviewReader) Read(p []byte) (int, error) {
	if !r.called {
		r.called = true
		r.action()
	}
	return r.reader.Read(p)
}
func TestReviewRejectsAndPreservesConcurrentMutation(t *testing.T) {
	for _, kind := range []string{"content", "index", "mode", "metadata", "new-file", "new-symlink", "evidence", "target-ref"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			en := newEngine(t, g, f)
			en.Out = io.Discard
			var index, worktree, message []byte
			read := func(name string) []byte {
				t.Helper()
				raw, err := os.ReadFile(filepath.Join(g.Dir, name))
				if err != nil {
					t.Fatal(err)
				}
				return raw
			}
			var mode os.FileMode
			answer := "a\n"
			if kind == "new-file" || kind == "index" || kind == "metadata" {
				answer = "r\ntry again\n"
			}
			en.In = &reviewReader{reader: strings.NewReader(answer), action: func() {
				switch kind {
				case "content":
					testutil.Write(t, g, "file.txt", "concurrent\n")
				case "index":
					testutil.Must(t, g, "add", "file.txt")
				case "mode":
					if e := os.Chmod(filepath.Join(g.Dir, "file.txt"), 0755); e != nil {
						t.Fatal(e)
					}
				case "metadata":
					testutil.Write(t, g, ".git/MERGE_MSG", "tampered")
				case "new-file":
					testutil.Write(t, g, "new-file", "concurrent supporting edit")
				case "new-symlink":
					if e := os.Symlink("file.txt", filepath.Join(g.Dir, "new-link")); e != nil {
						t.Fatal(e)
					}
				case "target-ref":
					testutil.Must(t, g, "update-ref", "refs/heads/main", testutil.Must(t, g, "rev-parse", "main~1"))
				case "evidence":
					paths, e := filepath.Glob(filepath.Join(g.Dir, ".git", "ez", "audits", "*", "proposal-*", "files.json"))
					if e != nil || len(paths) != 1 {
						t.Fatal(paths, e)
					}
					if _, err := os.Stat(filepath.Join(filepath.Dir(paths[0]), "file-0001.txt")); err != nil {
						t.Fatal(err)
					}
					if e = os.WriteFile(paths[0], []byte("[]"), 0600); e != nil {
						t.Fatal(e)
					}
				}
				index = read(".git/index")
				worktree = read("file.txt")
				message = read(".git/MERGE_MSG")
				info, err := os.Stat(filepath.Join(g.Dir, "file.txt"))
				if err != nil {
					t.Fatal(err)
				}
				mode = info.Mode()
			}}
			r, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true})
			if e == nil || r.Integrated || len(f.Calls) != 1 {
				t.Fatal(r, e, len(f.Calls))
			}
			if kind == "evidence" {
				if raw := testutil.AuditFile(t, r.Directory, "proposals.jsonl", "proposal-0001", "file-0001.txt"); string(raw) != "combined\n" {
					t.Fatal("unverified proposal changed", string(raw))
				}
			}
			if !bytes.Equal(read(".git/index"), index) || !bytes.Equal(read("file.txt"), worktree) {
				t.Fatal("stop changed the current index or worktree")
			}
			info, err := os.Stat(filepath.Join(g.Dir, "file.txt"))
			if err != nil || info.Mode() != mode || !bytes.Equal(read(".git/MERGE_MSG"), message) {
				t.Fatal("stop changed the file mode or operation metadata", err)
			}
			if attempt := view(t, r)["reviews"].([]any)[0].(map[string]any); attempt["restoration"] != nil || attempt["application"] != "not_staged" {
				t.Fatal("incorrect audit of stopped proposal", attempt)
			}
		})
	}
}
func TestAutomaticRevisionChecksAndAuditsTheEntireProposal(t *testing.T) {
	g, f := fixture(t)
	testutil.Commit(t, g, "support.txt", "original\n", "support")
	testutil.Must(t, g, "update-index", "--split-index")
	var index string
	en := newEngine(t, g, resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		if len(f.Calls) == 0 {
			index = testutil.Must(t, g, "ls-files", "--stage")
			testutil.Write(t, g, "support.txt", "retained\n")
			testutil.Write(t, g, "temporary.txt", "discard\n")
		} else {
			raw, err := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
			if err != nil || string(raw) != "wrong\n" || testutil.Must(t, g, "ls-files", "--stage") != index {
				t.Fatal("lost the previous proposal or unmerged index", err)
			}
			if stop.Review == nil || !slices.Equal(stop.Review.Paths, []string{"file.txt", "support.txt", "temporary.txt"}) ||
				!strings.Contains(stop.Review.Feedback, "expected combined") || strings.Contains(stop.Review.Feedback, "synthetic-key") {
				t.Fatal("retry missing paths or filtered diagnostic", stop.Review)
			}
			if err := os.Remove(filepath.Join(g.Dir, "temporary.txt")); err != nil {
				t.Fatal(err)
			}
		}
		d, err := f.Resolve(ctx, stop)
		if len(f.Calls) == 1 {
			testutil.Write(t, g, "file.txt", "wrong\n")
		}
		return d, err
	}))
	key := "synthetic-key"
	en.Config.APIKey = &key
	r := run(t, en, engine.Request{Operation: "merge", Target: "main", Validation: []string{"sh", "-c", "grep -qx retained support.txt && test ! -f temporary.txt && grep -qx combined file.txt || { echo expected combined synthetic-key >&2; exit 1; }"}})
	m := summary(t, r)
	if !r.Integrated || len(f.Calls) != 2 || m.Validation.Executions != 2 || m.Validation.Passed != 1 || m.Validation.Failed != 1 || m.Resolution.AutomaticRetries != 1 || testutil.Must(t, g, "show", "HEAD:file.txt") != "combined" {
		t.Fatal(r, m)
	}
	reviews := view(t, r)["reviews"].([]any)
	first, last := reviews[0].(map[string]any), reviews[1].(map[string]any)
	if testutil.Must(t, g, "show", "HEAD:support.txt") != "retained" || testutil.Must(t, g, "ls-files", "--", "temporary.txt") != "" {
		t.Fatal("staged files do not match the final proposal")
	}
	if fmt.Sprint(first["paths"]) != "[file.txt support.txt temporary.txt]" || fmt.Sprint(last["paths"]) != "[file.txt support.txt]" {
		t.Fatal("attempts lost their distinct file sets", reviews)
	}
	patch := testutil.AuditFile(t, r.Directory, "proposals.jsonl", first["artifacts"].(string), "resolution-0001.diff")
	if !bytes.Contains(patch, []byte("+wrong")) || bytes.Contains(patch, []byte("+combined")) {
		t.Fatal("first proposal was overwritten", string(patch))
	}
	if first["decision"] != "automatic_retry" || last["decision"] != "automatic_accept" || last["feedback_from_review_id"] != first["id"] {
		t.Fatal(reviews)
	}
}

// Only the text before the first format verb is fixed across runs.
func progressPrefix(format string) string {
	prefix, _, _ := strings.Cut(format, "%")
	return prefix
}

// Use synchronous progress messages to change Git state at a known boundary.
type progressMutation struct {
	message string
	change  func()
}

func (m progressMutation) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte(m.message)) {
		m.change()
	}
	return len(p), nil
}

func TestAdmissionRejectsConcurrentIndexChanges(t *testing.T) {
	for _, path := range []string{"file.txt", "external.txt"} {
		t.Run(path, func(t *testing.T) {
			g, f := fixture(t)
			en := newEngine(t, g, f)
			before := testutil.Must(t, g, "rev-parse", "HEAD")
			var index string
			en.Report = terminal.New(progressMutation{progressPrefix(terminal.Resolving), func() {
				testutil.Write(t, g, path, "external change\n")
				testutil.Must(t, g, "add", "--", path)
				index = testutil.Must(t, g, "ls-files", "--stage")
			}}, terminal.Default, "")
			r, err := en.Run(t.Context(), engine.Request{Operation: "merge", Target: "main"})
			if index == "" || err == nil || !strings.Contains(err.Error(), "Git index changed") || len(f.Calls) != 0 || r.Integrated {
				t.Fatal("stale index reached assistance", err, len(f.Calls), r.Integrated)
			}
			if testutil.Must(t, g, "ls-files", "--stage") != index || testutil.Must(t, g, "rev-parse", "HEAD") != before ||
				testutil.Must(t, g, "diff", "--", path) != "" {
				t.Fatal("external change was modified")
			}
		})
	}
}

func TestAutomaticRevisionRejectsConcurrentChanges(t *testing.T) {
	g, f := fixture(t)
	en := newEngine(t, g, f)
	en.Report = terminal.New(progressMutation{terminal.Revising, func() {
		testutil.Write(t, g, "file.txt", "external edit\n")
	}}, terminal.Default, "")
	r, err := en.Run(t.Context(), engine.Request{Operation: "merge", Target: "main", Validation: []string{"false"}})
	if err == nil || !strings.Contains(err.Error(), "Worktree changed before the next revision") || r.Integrated || len(f.Calls) != 1 {
		t.Fatal(r, err, len(f.Calls))
	}
	raw, err := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
	if err != nil || string(raw) != "external edit\n" || testutil.Must(t, g, "ls-files", "--unmerged") == "" {
		t.Fatal("external edit or conflict index lost", err)
	}
	if reviews := view(t, r)["reviews"].([]any); len(reviews) != 1 || reviews[0].(map[string]any)["application"] != "not_staged" {
		t.Fatal("unexpected attempt after concurrent mutation", reviews)
	}
}

func TestInteractiveValidationRetryAndFreshFeedbackBudget(t *testing.T) {
	for _, success := range []bool{true, false} {
		t.Run(map[bool]string{true: "corrected", false: "fresh-budget"}[success], func(t *testing.T) {
			g, f := fixture(t)
			calls := 0
			feedback := []string{}
			en := newEngine(t, g, resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
				calls++
				raw, _ := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
				if calls > 1 && string(raw) != fmt.Sprintf("bad %d\n", calls-1) {
					t.Fatal("revision did not start from the last proposal", string(raw))
				}
				feedback = append(feedback, stop.Review.Feedback)
				d, e := f.Resolve(ctx, stop)
				text := fmt.Sprintf("bad %d\n", calls)
				if success && calls == 2 {
					text = "good\n"
				}
				testutil.Write(t, g, "file.txt", text)
				return d, e
			}))
			var presentation bytes.Buffer
			en.Err = &presentation
			en.Report = terminal.New(&presentation, terminal.Default, "")
			en.Config.ValidationAttempts = 2
			key := "synthetic-secret"
			en.Config.APIKey = &key
			en.Out = io.Discard
			input := "a\n"
			if !success {
				input = "r\nretain compatibility\nq\n"
			}
			en.In = strings.NewReader(input)
			command := []string{"/bin/sh", "-c", "printf 'diagnostic synthetic-secret'; grep -qx good file.txt"}
			r, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true, Validation: command})
			if success {
				if e != nil || !r.Integrated || calls != 2 {
					t.Fatal(r, e, calls)
				}
			} else {
				if e == nil || r.Integrated || calls != 4 {
					t.Fatal(r, e, calls)
				}
			}
			if !strings.Contains(presentation.String(), "Check in progress") || !strings.Contains(presentation.String(), "Check failed · Revising proposal · Attempt 2 of 2") || strings.Contains(presentation.String(), key) {
				t.Fatal(presentation.String())
			}
			if success {
				output := presentation.String()
				reviewStart := strings.Index(output, "Review proposed resolution")
				approval := strings.Index(output, "[a] Accept 1 file")
				if reviewStart < 0 || approval < reviewStart ||
					!strings.Contains(output[reviewStart:approval], "Check passed · /bin/sh") {
					t.Fatal("review must show the completed check before approval", output)
				}
			}
			if !success && (!strings.Contains(presentation.String(), "[a] Accept 1 file despite failed check") || !strings.Contains(presentation.String(), "Check failed (exit 1)")) {
				t.Fatal(presentation.String())
			}
			metrics := summary(t, r)
			if metrics.Validation.Executions != calls || metrics.Resolution.AutomaticRetries != map[bool]int{true: 1, false: 2}[success] {
				t.Fatal("validation/retry accounting", metrics.Validation, metrics.Resolution)
			}
			if !strings.Contains(feedback[1], "diagnostic <redacted>") || strings.Contains(strings.Join(feedback, ""), key) {
				t.Fatal("lost or unfiltered validation feedback", feedback)
			}
			if !success && feedback[2] != "retain compatibility" {
				t.Fatal("feedback budget not reset", feedback)
			}
			for _, item := range view(t, r)["reviews"].([]any) {
				record := item.(map[string]any)
				if record["decision"] == "accept" && record["validation"].(map[string]any)["status"] != "passed" {
					t.Fatal("accepted a failed check without explicit approval in the fixture")
				}
				for _, stream := range []string{"stdout", "stderr"} {
					testutil.AuditFile(t, r.Directory, "proposals.jsonl", record["artifacts"].(string), "validation."+stream)
				}
			}
		})
	}
}
func TestInteractiveCancellationStopsChildrenAndPreservesEdits(t *testing.T) {
	g, f := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	en := newEngine(t, g, resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		d, e := f.Resolve(ctx, stop)
		if e != nil {
			return d, e
		}
		close(started)
		_, e = process.Run(ctx, process.Request{Args: []string{"/bin/sh", "-c", "sleep 0.2; printf late > file.txt"}, Dir: g.Dir})
		return d, e
	}))
	en.Out = io.Discard
	go func() { <-started; time.Sleep(30 * time.Millisecond); cancel() }()
	r, e := en.Run(ctx, engine.Request{Operation: "merge", Target: "main", Interactive: true})
	if !errors.Is(e, context.Canceled) || r.Integrated {
		t.Fatal(r, e)
	}
	time.Sleep(250 * time.Millisecond)
	raw, _ := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
	if string(raw) != "combined\n" {
		t.Fatal("stop changed the proposal or allowed a late child write", string(raw))
	}
}
func TestInteractiveCleanupUncertaintyPreservesCurrentState(t *testing.T) {
	g, f := fixture(t)
	head := testutil.Must(t, g, "rev-parse", "HEAD")
	var index string
	en := newEngine(t, g, resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		index = testutil.Must(t, g, "ls-files", "--stage")
		d, _ := f.Resolve(ctx, stop)
		if err := os.Chmod(g.Dir+"/file.txt", 0755); err != nil {
			t.Fatal(err)
		}
		return d, failure.New(failure.Cleanup, "fixture uncertain group")
	}))
	en.Out = io.Discard
	r, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true})
	if !failure.IsKind(e, failure.Cleanup) || r.Integrated {
		t.Fatal(r, e)
	}
	raw, _ := os.ReadFile(filepath.Join(g.Dir, "file.txt"))
	if string(raw) != "combined\n" {
		t.Fatal("restored despite uncertain child cleanup")
	}
	info, err := os.Stat(g.Dir + "/file.txt")
	if err != nil || info.Mode().Perm() != 0755 || index == "" || testutil.Must(t, g, "ls-files", "--stage") != index || testutil.Must(t, g, "rev-parse", "HEAD") != head {
		t.Fatal("unsafe restoration or staging after cleanup uncertainty", err)
	}
}

func TestInteractiveStagesHintedPathsAndRejectsWrongExecutableMode(t *testing.T) {
	for _, kind := range []string{"assume-unchanged", "skip-worktree", "mode-mismatch", "clean-filter"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			testutil.Commit(t, g, "support.txt", "old\n", "support")
			if kind == "assume-unchanged" || kind == "skip-worktree" {
				testutil.Must(t, g, "update-index", "--"+kind, "support.txt")
			}
			if kind == "mode-mismatch" {
				testutil.Must(t, g, "config", "core.fileMode", "false")
				testutil.Must(t, g, "update-index", "--assume-unchanged", "support.txt")
			}
			if kind == "clean-filter" {
				testutil.Write(t, g, ".git/info/attributes", "support.txt filter=upper\n")
				testutil.Must(t, g, "config", "filter.upper.clean", "tr a-z A-Z")
				testutil.Must(t, g, "config", "filter.upper.smudge", "cat")
				testutil.Must(t, g, "add", "--renormalize", "support.txt")
				testutil.Must(t, g, "commit", "-m", "normalize support")
			}
			en := newEngine(t, g, resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
				d, e := f.Resolve(ctx, stop)
				testutil.Write(t, g, "support.txt", "new\n")
				if kind == "mode-mismatch" {
					if e = os.Chmod(filepath.Join(g.Dir, "file.txt"), 0755); e != nil {
						t.Fatal(e)
					}
				}
				return d, e
			}))
			var reviewOutput bytes.Buffer
			en.Out = io.Discard
			en.Err = &reviewOutput
			en.In = strings.NewReader("v\na\n")
			r, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true})
			if kind == "mode-mismatch" {
				if e == nil || r.Integrated ||
					testutil.Must(t, g, "show", ":file.txt") != "combined" ||
					testutil.Must(t, g, "show", ":support.txt") != "new" ||
					testutil.Must(t, g, "ls-files", "-v", "--", "support.txt") != "H support.txt" {
					t.Fatal("staging failure did not preserve the current index", r, e)
				}
				if attempt := view(t, r)["reviews"].([]any)[0].(map[string]any); attempt["application"] != "staging_failed" {
					t.Fatal("staging failure not recorded", attempt)
				}
				return
			}
			if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
			want := "new"
			if kind == "clean-filter" {
				want = "NEW"
			}
			if got := testutil.Must(t, g, "show", "HEAD:support.txt"); got != want {
				t.Fatal("approved support edit not staged", got)
			}
			if kind == "assume-unchanged" || kind == "skip-worktree" {
				if !strings.Contains(reviewOutput.String(), "Proposed file contents: support.txt\nnew") {
					t.Fatalf("hinted edit was not shown in review: %s", reviewOutput.String())
				}
				tag := testutil.Must(t, g, "ls-files", "-v", "--", "support.txt")
				if (kind == "assume-unchanged" && !strings.HasPrefix(tag, "h ")) || (kind == "skip-worktree" && !strings.HasPrefix(tag, "S ")) {
					t.Fatal("index hint lost", tag)
				}
			}
		})
	}
}

func TestIndexMustStillMatchApprovalAfterCleanFilters(t *testing.T) {
	for _, path := range []string{"file.txt", "added.txt", "removed.txt"} {
		for _, interactive := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s-interactive-%v", path, interactive), func(t *testing.T) {
				g, f := fixture(t)
				update := "git update-index --add --cacheinfo 100644,$blob," + path
				if path == "removed.txt" {
					testutil.Commit(t, g, path, "keep\n", "unrelated file")
					update = "git update-index --force-remove -- " + path
				}
				testutil.Write(t, g, ".git/info/attributes", "file.txt filter=record-after-stage\n")
				testutil.Write(t, g, ".git/record-after-stage", `#!/bin/sh
if test "$(git show :file.txt 2>/dev/null)" = "combined" && test ! -f .git/once; then
    touch .git/once
    blob=$(printf 'different\n' | git hash-object -w --stdin)
    `+update+`
fi
cat
`)
				testutil.Must(t, g, "config", "filter.record-after-stage.clean", "sh .git/record-after-stage")
				en := newEngine(t, g, f)
				en.In = strings.NewReader("a\n")
				before := testutil.Must(t, g, "rev-parse", "HEAD")
				result, err := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: interactive})
				head := testutil.Must(t, g, "rev-parse", "HEAD")
				if path == "removed.txt" {
					if testutil.Must(t, g, "ls-files", "--", path) != "" {
						t.Fatal("filter did not remove the tracked entry")
					}
				} else if staged := testutil.Must(t, g, "show", ":"+path); staged != "different" {
					t.Fatalf("expected the filter to change the index, got %q", staged)
				}
				if err == nil || result.Integrated || head != before {
					t.Fatalf("unapproved index entry continued: integrated=%v head=%s err=%v", result.Integrated, head, err)
				}
				audit := view(t, result)
				if audit["reviews"].([]any)[0].(map[string]any)["application"] != "staging_failed" ||
					audit["conflicts"].([]any)[0].(map[string]any)["index_verified"] == true {
					t.Fatal("audit accepted a changed index")
				}
			})
		}
	}
}

func TestAuditRecordsFailedControlCheckAfterStaging(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		g, f := fixture(t)
		testutil.Write(t, g, ".git/info/attributes", "file.txt filter=record-after-stage\n")
		// The verification hash runs the clean filter again after Git has staged
		// the file. Change integration metadata only once the stage-zero entry exists.
		testutil.Write(t, g, ".git/record-after-stage", "#!/bin/sh\nif git show :file.txt >/dev/null 2>&1; then printf 'changed by filter\\n' > .git/MERGE_MSG; fi\ncat\n")
		testutil.Must(t, g, "config", "filter.record-after-stage.clean", "sh .git/record-after-stage")
		en := newEngine(t, g, f)
		en.In = strings.NewReader("a\n")
		result, err := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: interactive})
		if err == nil || result.Integrated || !strings.Contains(err.Error(), "Git operation metadata changed") {
			t.Fatalf("unexpected stop: %+v %v", result, err)
		}
		if staged := testutil.Must(t, g, "show", ":file.txt"); staged != "combined" {
			t.Fatalf("the staged proposal was changed: %q", staged)
		}
		manifest := view(t, result)
		conflict := manifest["conflicts"].([]any)[0].(map[string]any)
		for _, key := range []string{"index_entry", "integrated_entry"} {
			if _, present := conflict[key]; present {
				t.Fatalf("unverified %s must be absent: %v", key, conflict)
			}
		}
		attempt := manifest["reviews"].([]any)[0].(map[string]any)
		if attempt["application"] != "staging_failed" {
			t.Fatalf("audit did not report the failed staging checks: %v", attempt)
		}
	}
}

func TestInteractiveMultipleRebaseStopsAndGlobalFiles(t *testing.T) {
	for _, kind := range []string{"multiple-stops", "global-files"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			if kind == "multiple-stops" {
				testutil.Commit(t, g, "file.txt", "feature second\n", "second")
			} else {
				testutil.Must(t, g, "checkout", "main")
				testutil.Commit(t, g, "other.txt", "base\n", "other base")
				testutil.Must(t, g, "checkout", "feature")
				testutil.Commit(t, g, "other.txt", "feature other\n", "other feature")
				testutil.Must(t, g, "checkout", "main")
				testutil.Commit(t, g, "other.txt", "main other\n", "other main")
				testutil.Must(t, g, "checkout", "feature")
				combined := "other combined\n"
				f.Edits["other.txt"] = &combined
				support := "supporting\n"
				f.Edits["support.txt"] = &support
			}
			en := newEngine(t, g, f)
			en.Out = io.Discard
			var output bytes.Buffer
			en.Err = &output
			en.In = strings.NewReader("r\nrevise first\na\na\n")
			q := engine.Request{Operation: "rebase", Target: "main", Interactive: true}
			if kind == "global-files" {
				q.Operation = "merge"
				en.In = strings.NewReader("a\n")
			}
			r, e := en.Run(context.Background(), q)
			if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
			metrics := summary(t, r)
			expectedStops := 1
			if kind == "multiple-stops" {
				expectedStops = 2
			}
			if metrics.Conflicts.Encountered != expectedStops || metrics.Conflicts.ResolvedByLLM != expectedStops || metrics.Conflicts.Unresolved != 0 {
				t.Fatal(metrics.Conflicts)
			}
			reviews := view(t, r)["reviews"].([]any)
			if kind == "multiple-stops" {
				for _, want := range []string{
					"Rebase 1/2 · feature · set 1 · rev 1",
					"Rebase 1/2 · feature · set 1 · rev 2",
					"Rebase 2/2 · second · set 2 · rev 1",
				} {
					if !strings.Contains(output.String(), want) {
						t.Fatalf("missing %q in review output:\n%s", want, &output)
					}
				}
				if len(reviews) != 3 {
					t.Fatal("review rounds lost", reviews)
				}
			} else {
				if len(reviews) != 1 || len(reviews[0].(map[string]any)["paths"].([]any)) != 3 {
					t.Fatal("proposal was not globally reviewed", reviews)
				}
			}
		})
	}
}

func TestInteractiveStopPreservesNontrackedBlocker(t *testing.T) {
	g, f := fixture(t)
	en := newEngine(t, g, resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		d, e := f.Resolve(ctx, stop)
		if e != nil {
			return d, e
		}
		path := filepath.Join(g.Dir, "file.txt")
		if e = os.Remove(path); e != nil {
			t.Fatal(e)
		}
		if e = os.Mkdir(path, 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(path, "notes"), []byte("preserve"), 0600); e != nil {
			t.Fatal(e)
		}
		return d, nil
	}))
	en.Out = io.Discard
	en.In = strings.NewReader("q\n")
	r, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true})
	if e == nil || r.Integrated {
		t.Fatal(r, e)
	}
	raw, err := os.ReadFile(filepath.Join(g.Dir, "file.txt", "notes"))
	if err != nil || string(raw) != "preserve" {
		t.Fatal("nontracked blocker lost", err)
	}
}

func TestQuitPreservesEditsForManualContinuation(t *testing.T) {
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		t.Run(op, func(t *testing.T) {
			g, f := fixture(t)
			en := newEngine(t, g, f)
			en.In = strings.NewReader("q\n")
			en.Out = io.Discard
			r, e := en.Run(context.Background(), engine.Request{Operation: op, Target: "main", Interactive: true})
			if e == nil || r.Integrated {
				t.Fatal(r, e)
			}
			if raw, err := os.ReadFile(filepath.Join(g.Dir, "file.txt")); err != nil || string(raw) != "combined\n" {
				t.Fatal("quit did not preserve the candidate for manual staging", string(raw), err)
			}
			testutil.Must(t, g, "add", "file.txt")
			continued, e := en.Run(context.Background(), engine.Request{Operation: op, Continue: true})
			if e != nil || !continued.Integrated {
				t.Fatal(continued, e)
			}
			if testutil.Must(t, g, "status", "--porcelain") != "" {
				t.Fatal("manual continuation left dirty state")
			}
		})
	}
}

func TestModelFreeOperationsDoNotCreatePersistentAudit(t *testing.T) {
	for _, kind := range []string{"up-to-date", "fast-forward", "unused-proposal-check"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			q := engine.Request{Operation: "merge", Target: "HEAD"}
			if kind == "fast-forward" {
				testutil.Must(t, g, "checkout", "-b", "clean", "main~1")
				testutil.Commit(t, g, "other", "clean\n", "clean")
				q.Target = "main"
			}
			if kind == "unused-proposal-check" {
				q.Validation = []string{"sh", "-c", "exit 17"}
			}
			r, e := newEngine(t, g, f).Run(context.Background(), q)
			if e != nil || !r.Integrated {
				t.Fatal(r, e)
			}
			if r.Directory != "" || r.ResolverCalls != 0 {
				t.Fatal("model-free run created audit", r)
			}
			if entries, err := os.ReadDir(filepath.Join(g.Dir, ".git", "ez", "audits")); err != nil || len(entries) != 0 {
				t.Fatal("persistent audit run created", entries, err)
			}
		})
	}
}

func TestAuditAttemptDecisionsAndApplicationRemainDistinct(t *testing.T) {
	for _, choice := range []string{"accept", "quit", "revise", "failure"} {
		t.Run(choice, func(t *testing.T) {
			g, f := fixture(t)
			rr := resolver.Resolver(f)
			if choice == "failure" {
				rr = resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
					d, _ := f.Resolve(ctx, stop)
					testutil.Write(t, g, "support.txt", "failed supporting change\n")
					return d, errors.New("scripted failure")
				})
			}
			en := newEngine(t, g, rr)
			en.Out = io.Discard
			input := "a\n"
			if choice == "quit" {
				input = "q\n"
			}
			if choice == "revise" {
				input = "r\nkeep intents\na\n"
			}
			en.In = strings.NewReader(input)
			r, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true})
			success := choice == "accept" || choice == "revise"
			if success != (e == nil && r.Integrated) {
				t.Fatal(r, e)
			}
			records := view(t, r)["reviews"].([]any)
			for _, item := range records {
				record := item.(map[string]any)
				if record["stop_id"] == nil || record["conflict_ids"] == nil {
					t.Fatal("attempt identity missing", record)
				}
				id := record["artifacts"].(string)
				raw := testutil.AuditFile(t, r.Directory, "proposals.jsonl", id, "files.json")
				if !bytes.Contains(raw, []byte(`"patch"`)) || bytes.Contains(raw, []byte(`"artifact"`)) {
					t.Fatal("missing compact proposal", string(raw))
				}
				if choice == "failure" {
					delta := testutil.AuditFile(t, r.Directory, "proposals.jsonl", id, "resolution-0002.diff")
					if !bytes.Contains(delta, []byte("+failed supporting change")) {
						t.Fatal(string(delta))
					}
				}
			}
			first := records[0].(map[string]any)
			if choice == "revise" && (first["decision"] != "revise" || first["application"] != "not_staged") {
				t.Fatal("rejection confused with application", first)
			}
		})
	}
}

func TestLargeValidationCaptureIsCompleteAndAttributed(t *testing.T) {
	g, f := fixture(t)
	en := newEngine(t, g, f)
	en.Out = io.Discard
	en.In = strings.NewReader("a\n")
	q := engine.Request{Operation: "merge", Target: "main", Interactive: true, Validation: []string{"sh", "-c", "head -c 1500000 /dev/zero"}}
	r, e := en.Run(context.Background(), q)
	if e != nil || !r.Integrated {
		t.Fatal(r, e)
	}
	v := view(t, r)
	attempt := v["reviews"].([]any)[0].(map[string]any)
	if attempt["validation"].(map[string]any)["stdout_truncated"] != false {
		t.Fatal("attempt validation not attributable")
	}
	if len(testutil.AuditFile(t, r.Directory, "proposals.jsonl", attempt["artifacts"].(string), "validation.stdout")) != 1500000 {
		t.Fatal("incomplete proposal validation output")
	}
}

func TestNativeFailureExitCodeDoesNotDependOnAuditDirectory(t *testing.T) {
	g, f := fixture(t)
	r, e := newEngine(t, g, f).Run(context.Background(), engine.Request{Operation: "merge", Target: "main", MergeFF: "ff-only"})
	if e == nil || failure.ExitCode(e) != 1 || r.Integrated || r.Status != "failed" || r.Directory != "" || r.ResolverCalls != 0 {
		t.Fatal("native failure was misclassified as admission failure", r, e, failure.ExitCode(e))
	}
}

func TestLargeProposalDiffIsCompleteAndApprovable(t *testing.T) {
	g, f := fixture(t)
	large := strings.Repeat("proposal-line\n", 100000)
	f.Edits["file.txt"] = &large
	en := newEngine(t, g, f)
	en.Config.MaxFileBytes = 2_000_000
	en.In = strings.NewReader("a\n")
	en.Out = io.Discard
	r, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true})
	if e != nil || !r.Integrated {
		t.Fatal(r, e)
	}
	info, e := os.Stat(filepath.Join(r.Directory, "conflicts", "conflict-0001.diff"))
	if e != nil || info.Size() < 1_000_000 {
		t.Fatal("large proposal evidence lost", info, e)
	}
}

func TestInterruptedAttemptRetainsSupportingProposalAndDiff(t *testing.T) {
	g, f := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	en := newEngine(t, g, resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		d, e := f.Resolve(ctx, stop)
		if e != nil {
			return d, e
		}
		testutil.Write(t, g, "support.txt", "interrupted supporting edit\n")
		cancel()
		return d, context.Canceled
	}))
	en.Out = io.Discard
	r, e := en.Run(ctx, engine.Request{Operation: "merge", Target: "main", Interactive: true})
	if !errors.Is(e, context.Canceled) || r.Integrated {
		t.Fatal(r, e)
	}
	record := view(t, r)["reviews"].([]any)[0].(map[string]any)
	directory := filepath.Join(r.Directory, record["artifacts"].(string))
	raw, e := os.ReadFile(filepath.Join(directory, "files.json"))
	if e != nil || !bytes.Contains(raw, []byte("support.txt")) {
		t.Fatal("supporting evidence lost on cancellation", string(raw), e)
	}
	if _, e = os.Stat(filepath.Join(directory, "worktree.diff")); e != nil {
		t.Fatal("interrupted diff missing", e)
	}
}

func TestInteractiveReviewPreservesUnrelatedSubmodule(t *testing.T) {
	for _, modify := range []bool{false, true} {
		name := "clean"
		if modify {
			name = "modified"
		}
		t.Run(name, func(t *testing.T) {
			g, f := fixture(t)
			nested := testutil.Repo(t)
			oid := testutil.Commit(t, nested, "nested.txt", "original\n", "Initial submodule")
			testutil.Must(t, g, "-c", "protocol.file.allow=always", "submodule", "add", nested.Dir, "dependency")
			testutil.Must(t, g, "commit", "-m", "Record submodule")
			en := newEngine(t, g, resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
				if modify {
					testutil.Write(t, g, "dependency/nested.txt", "changed\n")
				}
				return f.Resolve(ctx, stop)
			}))
			en.In, en.Out = strings.NewReader("a\n"), io.Discard
			result, err := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true})
			if modify {
				if err == nil || !strings.Contains(err.Error(), "Submodule has local changes") || result.Integrated {
					t.Fatalf("expected a manual stop for a changed submodule: %+v %v", result, err)
				}
				data, readErr := os.ReadFile(filepath.Join(g.Dir, "dependency", "nested.txt"))
				if readErr != nil || string(data) != "changed\n" {
					t.Fatalf("nested worktree was not preserved: %q %v", data, readErr)
				}
			} else if err != nil || !result.Integrated {
				t.Fatalf("expected the unrelated conflict to be resolved: %+v %v", result, err)
			}
			if got := testutil.Must(t, g, "-C", "dependency", "rev-parse", "HEAD"); got != oid {
				t.Fatalf("submodule moved: %s", got)
			}
			if got := testutil.Must(t, g, "ls-files", "--stage", "--", "dependency"); !strings.HasPrefix(got, "160000 "+oid+" 0") {
				t.Fatalf("gitlink changed: %s", got)
			}
		})
	}
}

func TestCheckCannotInvalidateEvidenceBeforeRetry(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		t.Run(fmt.Sprintf("interactive=%t", interactive), func(t *testing.T) {
			g, f := fixture(t)
			en := newEngine(t, g, f)
			en.Config.ValidationAttempts = 2
			en.In = strings.NewReader("a\n")
			result, err := en.Run(t.Context(), engine.Request{
				Operation: "merge", Target: "main", Interactive: interactive,
				Validation: []string{"/bin/sh", "-c", `for file in .git/ez/audits/*/proposal-0001/files.json; do
					grep -q file.txt "$file" || exit 0
					printf '[]' > "$file"
					exit 1
				done`},
			})
			if !failure.IsKind(err, failure.Audit) || result.Integrated || len(f.Calls) != 1 {
				t.Fatalf("expected audit failure before retry, got %d calls, %+v %v", len(f.Calls), result, err)
			}
			if testutil.Must(t, g, "ls-files", "--unmerged") == "" {
				t.Fatal("damaged proposal was staged")
			}
			m := summary(t, result)
			if m.Validation.Failed != 1 || m.Resolution.AutomaticRetries != 0 {
				t.Fatal(m.Validation, m.Resolution)
			}
			reviews := view(t, result)["reviews"].([]any)
			if len(reviews) != 1 {
				t.Fatal(reviews)
			}
			attempt := reviews[0].(map[string]any)
			if attempt["validation"].(map[string]any)["status"] != "failed" || attempt["diagnostic_sha256"] == nil || attempt["decision"] == "automatic_retry" {
				t.Fatal(attempt)
			}
		})
	}
}

func TestCheckCannotRewriteProposalEvidence(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		t.Run(fmt.Sprintf("interactive=%t", interactive), func(t *testing.T) {
			g, f := fixture(t)
			before := testutil.Must(t, g, "rev-parse", "HEAD")
			en := newEngine(t, g, f)
			en.In = strings.NewReader("a\n")
			var output bytes.Buffer
			en.Err = &output
			result, err := en.Run(context.Background(), engine.Request{
				Operation: "merge", Target: "main", Interactive: interactive,
				Validation: []string{"/bin/sh", "-c", "grep -qx combined file.txt && printf 'changed-by-check\\n' > file.txt"},
			})
			if err == nil || !strings.Contains(err.Error(), "Validation changed proposal files") || result.Integrated {
				t.Fatalf("expected the rewritten proposal to be rejected: %+v %v", result, err)
			}
			if strings.Contains(output.String(), "Review proposed resolution") {
				t.Fatal("the rewritten file was offered for approval")
			}
			if got := testutil.Must(t, g, "rev-parse", "HEAD"); got != before || testutil.Must(t, g, "ls-files", "--unmerged") == "" {
				t.Fatal("original unresolved stop was not preserved")
			}
			m := summary(t, result)
			if f := m.Outcome.Failure; f == nil || f.Category != "validation" || f.Code != "check_changed_proposal" || m.Validation.Passed != 1 {
				t.Fatal(m.Outcome, m.Validation)
			}
			var out bytes.Buffer
			if err := audit.Conflicts(t.Context(), g, nil, &result.Directory, "1", "", true, &out, &out); err != nil {
				t.Fatal(err)
			}
			var data struct {
				Detail struct {
					Reviews []struct {
						Patch      string `json:"patch_text"`
						Validation map[string]any
					}
				}
			}
			if err := json.Unmarshal(out.Bytes(), &data); err != nil || len(data.Detail.Reviews) != 1 {
				t.Fatal(err, out.String())
			}
			review := data.Detail.Reviews[0]
			if !strings.Contains(review.Patch, "+combined") || strings.Contains(review.Patch, "changed-by-check") || review.Validation["status"] != "passed" || review.Validation["proposal_unchanged"] != false {
				t.Fatal(review)
			}
		})
	}
}

func TestDecisionWriteFailurePreservesResolverError(t *testing.T) {
	for _, mode := range []string{"automatic", "interactive"} {
		t.Run(mode, func(t *testing.T) {
			g, _ := fixture(t)
			cause := errors.New("resolver stopped")
			r := resolverFunc(func(_ context.Context, stop resolver.Stop) (resolver.Decision, error) {
				path := filepath.Join(stop.ArtifactDirectory, "proposal-0001", "decision.json")
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				return resolver.Decision{}, cause
			})
			result, err := newEngine(t, g, r).Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: mode == "interactive"})
			if !errors.Is(err, cause) || !failure.IsKind(err, failure.Audit) || result.Integrated {
				t.Fatalf("expected both errors before staging: %v", err)
			}
			attempt := view(t, result)["reviews"].([]any)[0].(map[string]any)
			if attempt["status"] != "failed" || attempt["application"] != "not_staged" || testutil.Must(t, g, "ls-files", "--unmerged") == "" {
				t.Fatal(attempt)
			}
		})
	}
}

func TestReviewIncludesAdditionsFromEarlierRevisions(t *testing.T) {
	for _, answer := range []string{"a", "q"} {
		t.Run("answer="+answer, func(t *testing.T) {
			g, f := fixture(t)
			calls := 0
			rr := resolverFunc(func(ctx context.Context, s resolver.Stop) (resolver.Decision, error) {
				calls++
				if calls == 1 {
					testutil.Write(t, g, "from-first.txt", "created in the first proposal\n")
				}
				return f.Resolve(ctx, s)
			})
			en := newEngine(t, g, rr)
			var out bytes.Buffer
			en.Err = &out
			en.In = strings.NewReader("r\ntry again\n" + answer + "\n")
			result, err := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main", Interactive: true})
			if (err == nil) != (answer == "a") || result.Integrated != (answer == "a") || strings.Count(out.String(), "from-first.txt") != 2 ||
				strings.Count(out.String(), "2 files · 1 conflict, 1 supporting change") != 2 ||
				strings.Count(out.String(), "[a] Accept both files") != 2 {
				t.Fatal(result, err, out.String())
			}
			if raw, err := os.ReadFile(filepath.Join(g.Dir, "from-first.txt")); err != nil || string(raw) != "created in the first proposal\n" {
				t.Fatal("lost file", err)
			}
			if got := testutil.Must(t, g, "ls-files", "--", "from-first.txt"); (got == "from-first.txt") != (answer == "a") {
				t.Fatal(got)
			}
			second := view(t, result)["reviews"].([]any)[1].(map[string]any)
			if fmt.Sprint(second["paths"]) != "[file.txt from-first.txt]" {
				t.Fatal(second)
			}
		})
	}
}

func TestConcurrentChangeAfterVerifiedStaging(t *testing.T) {
	for _, change := range []string{"extra entry", "replaced entry", "same tip branch", "merge message", "rebase position", "standalone index"} {
		t.Run(change, func(t *testing.T) {
			g, f := fixture(t)
			q := engine.Request{Operation: "merge", Target: "main"}
			switch change {
			case "same tip branch":
				testutil.Must(t, g, "branch", "peer")
			case "rebase position":
				q.Operation = "rebase"
			case "standalone index":
				if r, err := g.Run(t.Context(), "merge", "main"); err != nil || r.ExitCode != 1 {
					t.Fatal(r, err)
				}
				q = engine.Request{Operation: "resolve", Interactive: true}
			}
			en := newEngine(t, g, f)
			en.In = strings.NewReader("a\n")
			var head, index string
			en.Report = terminal.New(progressMutation{progressPrefix(terminal.Resolved), func() {
				switch change {
				case "extra entry", "standalone index":
					testutil.Write(t, g, "extra.txt", "external addition\n")
					testutil.Must(t, g, "add", "extra.txt")
				case "replaced entry":
					testutil.Write(t, g, "file.txt", "external replacement\n")
					testutil.Must(t, g, "add", "file.txt")
				case "same tip branch":
					testutil.Must(t, g, "symbolic-ref", "HEAD", "refs/heads/peer")
				case "merge message":
					testutil.Write(t, g, ".git/MERGE_MSG", "external message\n")
				case "rebase position":
					testutil.Write(t, g, ".git/rebase-merge/stopped-sha", "invalid\n")
				}
				head = testutil.Must(t, g, "rev-parse", "HEAD")
				index = testutil.Must(t, g, "ls-files", "--stage")
			}}, terminal.Default, "")
			r, err := en.Run(t.Context(), q)
			if head == "" || err == nil || r.Integrated || testutil.Must(t, g, "rev-parse", "HEAD") != head ||
				testutil.Must(t, g, "ls-files", "--stage") != index {
				t.Fatal("continued or changed the checkout after concurrent mutation", err, r.Integrated)
			}
			metrics := summary(t, r)
			if metrics.Resolution.AcceptedProposals != 1 || metrics.Conflicts.ResolvedByLLM != 0 ||
				view(t, r)["reviews"].([]any)[0].(map[string]any)["application"] != "staged" {
				t.Fatal("expected verified staging without integration", metrics)
			}
		})
	}
}
