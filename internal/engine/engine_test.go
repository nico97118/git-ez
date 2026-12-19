// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/options"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/sequence"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("GORACE", "atexit_sleep_ms=0")
	if len(os.Args) > 1 && os.Args[1] == sequence.Helper {
		os.Exit(sequence.Main(os.Args[2:]))
	}
	os.Exit(m.Run())
}

type resolverFunc func(context.Context, resolver.Stop) (resolver.Decision, error)

func (f resolverFunc) Resolve(c context.Context, s resolver.Stop) (resolver.Decision, error) {
	return f(c, s)
}
func fixture(t *testing.T) (git.Client, *testutil.FakeResolver) {
	t.Helper()
	g := testutil.Repo(t)
	testutil.Commit(t, g, "file.txt", "base\n", "base")
	testutil.Must(t, g, "checkout", "-b", "feature")
	testutil.Commit(t, g, "file.txt", "feature\n", "feature")
	testutil.Must(t, g, "checkout", "main")
	testutil.Commit(t, g, "file.txt", "main\n", "main")
	testutil.Must(t, g, "checkout", "feature")
	g.Env = testutil.SetEnv(g.Env, "GIT_EDITOR", "true")
	text := "combined\n"
	f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Combine both intentions", Confidence: .95}}
	return g, f
}
func newEngine(t *testing.T, g git.Client, r resolver.Resolver) *engine.Engine {
	t.Helper()
	c := config.Defaults()
	c.Model = "deterministic"
	e, err := engine.New(context.Background(), g, c, r)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func run(t *testing.T, e *engine.Engine, q engine.Request) engine.Result {
	t.Helper()
	r, err := e.Run(context.Background(), q)
	if err != nil || r.Status != "succeeded" || !r.Integrated {
		t.Fatalf("run %+v: %+v %v", q, r, err)
	}
	return r
}
func view(t *testing.T, r engine.Result) map[string]any {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(r.Directory, "run.json"))
	if e != nil {
		t.Fatal(e)
	}
	var v map[string]any
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func TestNativeOperationsResolveAndVerifyTopology(t *testing.T) {
	for _, op := range []string{"merge", "cherry-pick", "rebase"} {
		t.Run(op, func(t *testing.T) {
			g, f := fixture(t)
			before := testutil.Must(t, g, "rev-parse", "HEAD")
			target := testutil.Must(t, g, "rev-parse", "main")
			r := run(t, newEngine(t, g, f), engine.Request{Operation: op, Target: "main"})
			if len(f.Calls) != 1 || r.ResolverCalls != 1 || f.Calls[0].BeforeOID != before || f.Calls[0].Target.OID != target {
				t.Fatal("resolver boundary", f.Calls)
			}
			message := testutil.Must(t, g, "show", "-s", "--format=%B", "HEAD")
			if strings.Count(message, "Git-Ez: assisted conflict resolution by deterministic") != 1 {
				t.Fatalf("expected one resolution trailer, got %q", message)
			}
			if op == "merge" {
				if testutil.Must(t, g, "rev-parse", "HEAD^1") != before || testutil.Must(t, g, "rev-parse", "HEAD^2") != target {
					t.Fatal("merge topology")
				}
			} else if op == "rebase" {
				if testutil.Must(t, g, "rev-parse", "HEAD^") != target {
					t.Fatal("rebase topology")
				}
			} else if testutil.Must(t, g, "rev-parse", "HEAD^") != before {
				t.Fatal("cherry-pick topology")
			}
			if view(t, r)["integrated"] != true || testutil.Must(t, g, "status", "--porcelain") != "" {
				t.Fatal("not completed")
			}
		})
	}
}
func TestCommitTrailerOptOut(t *testing.T) {
	g, f := fixture(t)
	testutil.Must(t, g, "config", "ez.model", "deterministic")
	testutil.Must(t, g, "config", "ez.commitTrailer", "false")
	cfg, err := config.Load(context.Background(), g)
	if err != nil {
		t.Fatal(err)
	}
	e := newEngine(t, g, f)
	e.Config = cfg
	run(t, e, engine.Request{Operation: "rebase", Target: "main"})
	if message := testutil.Must(t, g, "show", "-s", "--format=%B", "HEAD"); message != "feature" {
		t.Fatalf("opt-out changed the commit message: %q", message)
	}
}

func TestRebaseCommitTrailerOnlyMarksResolvedReplay(t *testing.T) {
	g, f := fixture(t)
	testutil.Commit(t, g, "independent.txt", "independent\n", "independent")
	e := newEngine(t, g, f)
	e.Config.Model = "provider/model's:tag"
	run(t, e, engine.Request{Operation: "rebase", Target: "main"})
	if message := testutil.Must(t, g, "show", "-s", "--format=%B", "HEAD"); message != "independent" {
		t.Fatalf("clean replay changed the commit message: %q", message)
	}
	if message := testutil.Must(t, g, "show", "-s", "--format=%B", "HEAD^"); message != "feature\n\nGit-Ez: assisted conflict resolution by provider/model's:tag" {
		t.Fatalf("resolved replay has an unexpected commit message: %q", message)
	}
}

func TestCleanOperationsNeverInvokeResolver(t *testing.T) {
	for _, op := range []string{"merge", "cherry-pick", "rebase"} {
		t.Run(op, func(t *testing.T) {
			g, f := fixture(t)
			testutil.Must(t, g, "checkout", "-b", "clean", "main~1")
			testutil.Commit(t, g, "other.txt", "other\n", "other")
			r := run(t, newEngine(t, g, f), engine.Request{Operation: op, Target: "main"})
			if message := testutil.Must(t, g, "show", "-s", "--format=%B", "HEAD"); strings.Contains(message, "Git-Ez:") {
				t.Fatalf("clean integration emitted a resolution trailer: %q", message)
			}
			if r.ResolverCalls != 0 || len(f.Calls) != 0 {
				t.Fatal("unnecessary resolver")
			}
		})
	}
}
func TestAdmissionRejectsBeforeJournalAndMutation(t *testing.T) {
	for _, kind := range []string{"dirty", "untracked", "detached", "active", "invalid-target", "merge-pick", "rebase-merges", "keep-base-onto"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			q := engine.Request{Operation: "merge", Target: "main"}
			switch kind {
			case "dirty":
				testutil.Write(t, g, "file.txt", "dirty\n")
			case "untracked":
				testutil.Write(t, g, "untracked", "new")
			case "detached":
				testutil.Must(t, g, "checkout", "--detach")
			case "active":
				testutil.Write(t, g, ".git/REVERT_HEAD", testutil.Must(t, g, "rev-parse", "HEAD"))
			case "invalid-target":
				q.Target = "--help"
			case "merge-pick":
				testutil.Must(t, g, "merge", "-s", "ours", "--no-edit", "main")
				q.Operation = "cherry-pick"
				q.Target = "HEAD"
			case "rebase-merges":
				testutil.Must(t, g, "branch", "base", "main~1")
				testutil.Must(t, g, "merge", "-s", "ours", "--no-edit", "main")
				q.Operation = "rebase"
				q.Target = "base"
			case "keep-base-onto":
				q.Operation = "rebase"
				q.Onto = &q.Target
				q.Rebase.KeepBase = options.Enabled
			}
			before := testutil.Must(t, g, "rev-parse", "HEAD")
			r, e := newEngine(t, g, f).Run(context.Background(), q)
			if e == nil || r.Directory != "" || len(f.Calls) > 0 {
				t.Fatal(r, e)
			}
			if before != testutil.Must(t, g, "rev-parse", "HEAD") {
				t.Fatal("mutated on admission")
			}
			if _, e = os.Stat(filepath.Join(g.Dir, ".git/ez")); !os.IsNotExist(e) {
				t.Fatal("premature audit")
			}
		})
	}
}
func TestMergeFastForwardPoliciesAndAlreadyUpToDate(t *testing.T) {
	for _, policy := range []string{"", "ff", "no-ff", "ff-only"} {
		for _, upToDate := range []bool{false, true} {
			t.Run(policy+map[bool]string{true: "-uptodate", false: "-behind"}[upToDate], func(t *testing.T) {
				g, f := fixture(t)
				if !upToDate {
					testutil.Must(t, g, "checkout", "-b", "behind", "main~1")
				}
				target := "main"
				if upToDate {
					target = "HEAD"
				}
				before := testutil.Must(t, g, "rev-parse", "HEAD")
				r := run(t, newEngine(t, g, f), engine.Request{Operation: "merge", Target: target, MergeFF: policy})
				if len(f.Calls) > 0 {
					t.Fatal("unexpected resolver")
				}
				if upToDate && r.ResultOID != before {
					t.Fatal("up-to-date changed")
				}
				if !upToDate && policy == "no-ff" && testutil.Must(t, g, "rev-parse", "HEAD^1") != before {
					t.Fatal("no-ff ignored")
				}
			})
		}
	}
}
func TestNativeFailuresNeverMasqueradeAsConflicts(t *testing.T) {
	for _, kind := range []string{"ff-only", "hook", "signing", "empty-pick"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			q := engine.Request{Operation: "merge", Target: "main"}
			switch kind {
			case "ff-only":
				q.MergeFF = "ff-only"
			case "hook":
				testutil.Write(t, g, ".git/hooks/pre-merge-commit", "#!/bin/sh\nexit 19\n")
				if e := os.Chmod(filepath.Join(g.Dir, ".git/hooks/pre-merge-commit"), 0700); e != nil {
					t.Fatal(e)
				}
				testutil.Must(t, g, "checkout", "-b", "clean", "main~1")
				testutil.Commit(t, g, "other", "other", "other")
			case "signing":
				q.Commit.Signing.Policy = options.Enabled
				testutil.Must(t, g, "config", "gpg.program", "/does-not-exist/git-ez-gpg")
			case "empty-pick":
				q.Operation = "cherry-pick"
				q.Target = "HEAD"
			}
			r, e := newEngine(t, g, f).Run(context.Background(), q)
			if e == nil || r.Integrated || r.Status != "failed" {
				t.Fatal(r, e)
			}
			if kind != "signing" && len(f.Calls) > 0 {
				t.Fatal("failed nonconflict invoked resolver")
			}
		})
	}
}

const testFileLimit = 1024

func TestGuardLowConfidenceAndUnsafeProposals(t *testing.T) {
	for _, kind := range []string{"low-confidence", "markers", "binary", "target", "branch", "index", "symlink", "oversized", "supporting-binary", "metadata"} {
		t.Run(kind, func(t *testing.T) {
			g, f := fixture(t)
			base := f.Decision
			r := resolverFunc(func(ctx context.Context, s resolver.Stop) (resolver.Decision, error) {
				d, e := f.Resolve(ctx, s)
				if e != nil {
					return d, e
				}
				switch kind {
				case "low-confidence":
					d.Confidence = .1
				case "markers":
					testutil.Write(t, g, "file.txt", "<<<<<<< unresolved\n")
				case "binary":
					testutil.Write(t, g, "file.txt", "a\x00b")
				case "target":
					testutil.Must(t, g, "update-ref", "refs/heads/main", s.BeforeOID)
				case "branch":
					testutil.Must(t, g, "symbolic-ref", "HEAD", "refs/heads/main")
				case "index":
					testutil.Must(t, g, "add", "file.txt")
				case "symlink":
					if e = os.Remove(filepath.Join(g.Dir, "file.txt")); e != nil {
						t.Fatal(e)
					}
					if e = os.Symlink("elsewhere", filepath.Join(g.Dir, "file.txt")); e != nil {
						t.Fatal(e)
					}
				case "oversized":
					testutil.Write(t, g, "file.txt", strings.Repeat("x", testFileLimit+1))
				case "supporting-binary":
					testutil.Write(t, g, "new.dat", "\x00")
				case "metadata":
					testutil.Write(t, g, ".git/MERGE_HEAD", s.BeforeOID)
				}
				return d, nil
			})
			_ = base
			en := newEngine(t, g, r)
			en.Config.MaxFileBytes = testFileLimit
			result, e := en.Run(context.Background(), engine.Request{Operation: "merge", Target: "main"})
			if e == nil || result.Integrated || result.ResolverCalls != 1 {
				t.Fatal(result, e)
			}
			if kind == "low-confidence" && !strings.Contains(e.Error(), "Resolver confidence below threshold") {
				t.Fatal("automatic acceptance did not report the confidence threshold", e)
			}
			if kind != "index" {
				stages, e := g.Conflicts(context.Background())
				if e != nil || len(stages) == 0 {
					t.Fatal("unsafe proposal staged", e)
				}
			}
		})
	}
}

func TestShortConflictMarkersPreventAutomaticStaging(t *testing.T) {
	g, _ := fixture(t)
	testutil.Write(t, g, ".git/info/attributes", "file.txt conflict-marker-size=3\n")
	r := resolverFunc(func(_ context.Context, stop resolver.Stop) (resolver.Decision, error) {
		if len(stop.Conflicts) != 1 || stop.Conflicts[0].Marked == nil ||
			!strings.HasPrefix(*stop.Conflicts[0].Marked, "<<< HEAD") {
			t.Fatalf("expected short native markers: %+v", stop.Conflicts)
		}
		return resolver.Decision{Rationale: "No edit", Confidence: .95}, nil
	})
	result, err := newEngine(t, g, r).Run(context.Background(), engine.Request{Operation: "merge", Target: "main"})
	if err == nil || !strings.Contains(err.Error(), "conflict markers") || result.Integrated ||
		testutil.Must(t, g, "ls-files", "--unmerged") == "" {
		t.Fatalf("expected the conflict to remain unmerged: %+v %v", result, err)
	}
}

func TestAutomaticStagingRejectsIgnoredExecutableMode(t *testing.T) {
	g, f := fixture(t)
	testutil.Must(t, g, "config", "core.fileMode", "false")
	before := testutil.Must(t, g, "rev-parse", "HEAD")
	r := resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		decision, err := f.Resolve(ctx, stop)
		if err != nil {
			return decision, err
		}
		return decision, os.Chmod(filepath.Join(g.Dir, "file.txt"), 0755)
	})
	result, err := newEngine(t, g, r).Run(context.Background(), engine.Request{Operation: "merge", Target: "main"})
	if err == nil || !strings.Contains(err.Error(), "executable mode") || result.Integrated ||
		testutil.Must(t, g, "rev-parse", "HEAD") != before {
		t.Fatalf("expected staging verification to stop before committing: %+v %v", result, err)
	}
	attempts := view(t, result)["reviews"].([]any)
	if got := attempts[0].(map[string]any)["application"]; got != "staging_failed" {
		t.Fatalf("unexpected application status: %v", got)
	}
}

func TestProposalDiscoveryIncludesEditsHiddenByIndexHints(t *testing.T) {
	g, f := fixture(t)
	for _, hint := range []string{"assume-unchanged", "skip-worktree"} {
		testutil.Commit(t, g, hint+".txt", "old\n", hint)
		testutil.Must(t, g, "update-index", "--"+hint, hint+".txt")
	}
	r := resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		d, err := f.Resolve(ctx, stop)
		for _, hint := range []string{"assume-unchanged", "skip-worktree"} {
			testutil.Write(t, g, hint+".txt", "new\n")
		}
		return d, err
	})
	run(t, newEngine(t, g, r), engine.Request{Operation: "merge", Target: "main"})
	for _, hint := range []string{"assume-unchanged", "skip-worktree"} {
		if got := testutil.Must(t, g, "show", "HEAD:"+hint+".txt"); got != "new" {
			t.Fatalf("edit hidden by %s was omitted: %q", hint, got)
		}
	}
}

func TestProposalDiscoveryPreservesNativeSymlink(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		g, f := fixture(t)
		testutil.Must(t, g, "checkout", "main")
		if err := os.Symlink("file.txt", filepath.Join(g.Dir, "alias.txt")); err != nil {
			t.Fatal(err)
		}
		testutil.Must(t, g, "add", "alias.txt")
		testutil.Must(t, g, "commit", "-m", "Add unrelated symlink")
		testutil.Must(t, g, "checkout", "feature")
		e := newEngine(t, g, f)
		e.In = strings.NewReader("a\n")
		result := run(t, e, engine.Request{Operation: "merge", Target: "main", Interactive: interactive})
		if got := testutil.Must(t, g, "ls-tree", "HEAD", "alias.txt"); !strings.HasPrefix(got, "120000 ") {
			t.Fatalf("native symlink not preserved: %s", got)
		}
		attempt := view(t, result)["reviews"].([]any)[0].(map[string]any)
		if paths := attempt["paths"].([]any); len(paths) != 1 || paths[0] != "file.txt" {
			t.Fatalf("unexpected proposal paths: %v", paths)
		}
	}
}

func TestNativeInteractiveRebaseStopsSkipProposalChecks(t *testing.T) {
	for _, stop := range []struct{ name, edit string }{
		{"edit", `sed '1s/^pick /edit /' "$1"`},
		{"break", `{ printf 'break\n'; cat "$1"; }`},
	} {
		t.Run(stop.name, func(t *testing.T) {
			g := testutil.Repo(t)
			testutil.Commit(t, g, "base.txt", "base\n", "base")
			testutil.Must(t, g, "checkout", "-b", "feature")
			testutil.Commit(t, g, "feature.txt", "feature\n", "feature")
			testutil.Must(t, g, "checkout", "main")
			testutil.Commit(t, g, "main.txt", "main\n", "main")
			testutil.Must(t, g, "checkout", "feature")
			editor := filepath.Join(t.TempDir(), "sequence-editor")
			script := "#!/bin/sh\n" + stop.edit + " > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"\n"
			if err := os.WriteFile(editor, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			g.Env = testutil.SetEnv(g.Env, "GIT_SEQUENCE_EDITOR", editor)
			ctx := context.Background()
			if r, err := g.Foreground(ctx, nil, nil, nil, "rebase", "-i", "main"); err != nil || r.ExitCode != 0 {
				t.Fatalf("cannot start native rebase: %+v %v", r, err)
			}
			if active, err := g.IntegrationActive(ctx, "rebase"); err != nil || !active {
				t.Fatalf("native rebase did not pause: %v %v", active, err)
			}
			marker := filepath.Join(t.TempDir(), "checked")
			result, err := newEngine(t, g, nil).Run(ctx, engine.Request{
				Operation: "rebase", Continue: true,
				Validation: []string{"/bin/sh", "-c", `printf checked > "$1"`, "check", marker},
			})
			if err != nil || result.Status != "native_completed" {
				t.Fatal(result, err)
			}
			if data, err := os.ReadFile(marker); !os.IsNotExist(err) || !result.Integrated || result.ResolverCalls != 0 {
				t.Fatalf("unexpected check after manual continuation: %q %+v %v", data, result, err)
			}
		})
	}
}

func TestNativeStageZeroGitlinkStaysOutsideProposal(t *testing.T) {
	for _, mode := range []struct {
		name        string
		interactive bool
	}{{"automatic", false}, {"interactive", true}} {
		t.Run(mode.name, func(t *testing.T) {
			g, f := fixture(t)
			nested := testutil.Repo(t)
			oid := testutil.Commit(t, nested, "readme", "submodule\n", "Initial submodule")
			testutil.Must(t, g, "checkout", "main")
			testutil.Must(t, g, "-c", "protocol.file.allow=always", "submodule", "add", nested.Dir, "dependency")
			testutil.Must(t, g, "commit", "-m", "Record unrelated submodule")
			testutil.Must(t, g, "submodule", "deinit", "-f", "--all")
			testutil.Must(t, g, "checkout", "feature")
			en := newEngine(t, g, f)
			en.In = strings.NewReader("a\n")
			result := run(t, en, engine.Request{Operation: "merge", Target: "main", Interactive: mode.interactive})
			if got := testutil.Must(t, g, "ls-tree", "HEAD", "dependency"); !strings.HasPrefix(got, "160000 commit "+oid+"\t") {
				t.Fatalf("native gitlink not preserved: %s", got)
			}
			reviews := view(t, result)["reviews"].([]any)
			paths := reviews[0].(map[string]any)["paths"].([]any)
			if len(paths) != 1 || paths[0] != "file.txt" {
				t.Fatalf("gitlink included in the text proposal: %v", paths)
			}
		})
	}
}

func TestConflictEvidence(t *testing.T) {
	g, f := fixture(t)
	e := newEngine(t, g, resolverFunc(func(ctx context.Context, stop resolver.Stop) (resolver.Decision, error) {
		b, err := os.ReadFile(filepath.Join(stop.ArtifactDirectory, "conflicts", "conflict-0001.diff"))
		if err != nil || !strings.Contains(string(b), "<<<<<<<") {
			t.Fatalf("missing preimage: %q %v", b, err)
		}
		return f.Resolve(ctx, stop)
	}))
	result := run(t, e, engine.Request{Operation: "merge", Target: "main"})
	v := view(t, result)
	c := v["conflicts"].([]any)[0].(map[string]any)
	if c["comparison"] != "same" || c["commit_oid"] != result.ResultOID || c["index_verified"] != true {
		t.Fatal(c)
	}
	if c["review_id"] != v["reviews"].([]any)[0].(map[string]any)["id"] || len(c["stages"].(map[string]any)) != 3 {
		t.Fatal(c)
	}
	b, err := os.ReadFile(filepath.Join(result.Directory, "conflicts", "conflict-0001.diff"))
	if err != nil || !strings.Contains(string(b), "-<<<<<<<") || !strings.Contains(string(b), "+combined") {
		t.Fatal(string(b), err)
	}
}

// A small edit in a large file should not add another full copy per stop.
func TestConflictEvidenceStorage(t *testing.T) {
	g := testutil.Repo(t)
	padding := strings.Repeat("unchanged configuration entry\n", 9000)
	content := func(line string) string { return padding + line + "\n" + padding }
	testutil.Commit(t, g, "config", content("base"), "base")
	testutil.Must(t, g, "checkout", "-b", "topic")
	testutil.Commit(t, g, "config", content("topic"), "topic")
	testutil.Must(t, g, "checkout", "main")
	testutil.Commit(t, g, "config", content("main"), "main")
	text := content("main and topic")
	f := &testutil.FakeResolver{Edits: map[string]*string{"config": &text}, Decision: resolver.Decision{Rationale: "combine", Confidence: 1}}
	e := newEngine(t, g, f)
	result := run(t, e, engine.Request{Operation: "merge", Target: "topic"})
	info, err := os.Stat(filepath.Join(result.Directory, "conflicts", "conflict-0001.diff"))
	if err != nil || info.Size() > 1024 {
		t.Fatal(info, err)
	}
	dir := filepath.Join(result.Directory, "proposal-0001")
	raw, err := os.ReadFile(filepath.Join(result.Directory, "proposals.jsonl"))
	if err != nil || !strings.Contains(string(raw), "conflict-0001.diff") {
		t.Fatal(string(raw), err)
	}
	for _, name := range []string{"worktree.diff", "file-0001.txt", "resolution-0001.diff"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) || strings.Contains(string(raw), name) {
			t.Fatal(name, err)
		}
	}
}

func TestConflictFileLimitBeforeAssistance(t *testing.T) {
	for _, limit := range []int{4, 16} {
		g, f := fixture(t)
		e := newEngine(t, g, f)
		e.Config.MaxFileBytes = limit
		r, err := e.Run(context.Background(), engine.Request{Operation: "merge", Target: "main"})
		if !failure.IsKind(err, failure.FileSize) || !strings.Contains(err.Error(), "file.txt") || !strings.Contains(err.Error(), "ez.maxFileBytes") || len(f.Calls) != 0 || r.Directory != "" || testutil.Must(t, g, "ls-files", "-u") == "" {
			t.Fatal(limit, r, err)
		}
	}
}
