// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package engine owns native Git lifecycle and verification. Resolvers propose
// filesystem edits; they never decide whether Git completed or may continue.
package engine

import (
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/locking"
	"github.com/nico97118/git-ez-go/internal/options"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/sequence"
	"github.com/nico97118/git-ez-go/internal/terminal"
)

type Request struct {
	Operation, Target     string
	Onto                  *string
	Rebase                options.Rebase
	Commit                options.Commit
	MergeFF               string
	RecordConflict        bool
	Rerere                options.Toggle
	Validation            []string
	Continue, Interactive bool
	UI                    options.UIMode
	Quiet                 bool
}
type Result struct {
	Directory, Status, BeforeOID, ResultOID string
	Integrated                              bool
	ResolverCalls                           int
	ConflictSets, ConflictFiles             int
	ResolutionTime                          time.Duration
	TokensInput, TokensOutput               int
	ActiveIntegration                       *bool
	UnmergedPaths                           *int
	NativeStatus                            *int
}
type Engine struct {
	Report   *terminal.Reporter
	Git      git.Client
	Config   config.Config
	Resolver resolver.Resolver
	// NewResolver binds the effective configuration only when assistance is needed.
	NewResolver func(config.Config) resolver.Resolver
	// OnConfig shares the admitted configuration with the application for redaction.
	OnConfig func(config.Config)
	In       io.Reader
	Out, Err io.Writer
}
type session struct {
	resolver       resolver.Resolver
	logs           *journal.RunLogs
	patches        *journal.Journal
	engine         *Engine
	request        Request
	ctx            context.Context
	journal        *journal.Journal
	result         Result
	branch, before string
	target, onto   resolver.Pin
	plan           *Plan
	capture        *sequence.Capture
	pendingIndex   git.IndexSnapshot // Captured at the native conflict stop, consumed and cleared by integrate.
	autoResolved   bool
	rerere         bool
	prefix         []string
	interaction    review.Interaction
	manual         *manualStop
	rawMergeTree   string
}

func New(ctx context.Context, g git.Client, c config.Config, r resolver.Resolver) (*Engine, error) {
	root, e := g.Root(ctx)
	if e != nil {
		return nil, e
	}
	return &Engine{Git: root, Config: c, Resolver: r, In: os.Stdin, Out: os.Stdout, Err: os.Stderr}, nil
}
func bad(message string) error     { return failure.New(failure.Precondition, message) }
func stopped(message string) error { return failure.New(failure.Execution, message) }
func gitPrecondition(code, message string) error {
	return journal.Attribute(bad(message), "git", code, "preflight")
}

// Run owns a copy so a late configuration load never affects another run.
func (e Engine) Run(ctx context.Context, q Request) (result Result, err error) {
	var s *session
	var executionLock *locking.Lock
	defer func() {
		if s != nil && s.logs != nil {
			if closeErr := errors.Join(s.logs.Close(), s.patches.Close()); closeErr != nil && e.Err != nil {
				terminal.AuditWarning(e.Err, "incomplete audit log close")
			}
		}
		if x := recover(); x != nil {
			if s != nil && s.journal != nil {
				_ = s.journal.Close()
			}
			if executionLock != nil {
				_ = executionLock.Close()
			}
			panic(x)
		}
		if executionLock != nil && !failure.IsKind(err, failure.Cleanup) {
			stateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			if active, stateErr := e.Git.Active(stateCtx); stateErr == nil {
				result.ActiveIntegration = &active
			}
			if conflicts, stateErr := e.Git.Conflicts(stateCtx); stateErr == nil {
				count := len(conflicts)
				result.UnmergedPaths = &count
			}
		}
		if s != nil && s.journal != nil {
			defer s.journal.Close()
			if e.Err != nil && s.journal.NearArchiveLimit() {
				terminal.AuditWarning(e.Err, "audit reached 80% of an export limit (256 MiB or 10000 files); export may fail")
			}
			if finishErr := s.finishOutcome(&result, err); finishErr != nil {
				err = errors.Join(err, finishErr)
				_ = s.finishOutcome(&result, err)
			}
		}
		if executionLock != nil {
			if closeErr := executionLock.Close(); closeErr != nil && err == nil {
				err = closeErr
				if s != nil && s.journal != nil {
					_ = s.finishOutcome(&result, err)
				}
			}
		}
	}()
	defer func() {
		if err != nil && result.Status == "" && !result.Integrated {
			var domain *failure.Error
			if errors.As(err, &domain) && domain.Kind == failure.Execution {
				err = failure.Wrap(failure.Precondition, err.Error(), err)
			}
		}
	}()
	if er := validateRequest(q); er != nil {
		return result, er
	}
	gitVersion, versionErr := e.Git.SupportedVersion(ctx)
	if versionErr != nil {
		return result, versionErr
	}
	lock, er := locking.Acquire(ctx, e.Git)
	if er != nil {
		return result, er
	}
	executionLock = lock
	if journal.ExecutionFrom(ctx) == nil {
		ctx, _ = journal.WithExecution(ctx, "")
	}
	metrics := journal.ExecutionFrom(ctx)
	metrics.Summary.GitVersion = &gitVersion
	metrics.Summary.Operation = journal.OperationSummary{Type: q.Operation, Continuation: q.Continue, Interactive: q.Interactive}
	s = &session{engine: &e, resolver: e.Resolver, request: q, ctx: ctx}
	if q.Continue {
		return s.continueNative()
	}
	if q.Operation == "resolve" {
		return s.resolveExisting()
	}
	if er = e.Config.Validate(); er != nil {
		return result, er
	}
	if s.branch, er = s.admit(true); er != nil {
		return result, er
	}
	if s.before, er = e.Git.BranchOID(ctx, s.branch); er != nil {
		return result, er
	}
	if q.Operation == "stash-pop" {
		return s.popStash()
	}
	if s.target, er = s.pin(q.Target, false); er != nil {
		return result, er
	}
	if q.Onto != nil {
		if s.onto, er = s.pin(*q.Onto, false); er != nil {
			return result, er
		}
	}
	if q.Operation == "cherry-pick" || q.Operation == "revert" {
		parents, er := e.Git.Text(ctx, "rev-list", "--parents", "-n", "1", s.target.OID)
		if er != nil {
			return result, er
		}
		if len(strings.Fields(parents)) > 2 {
			return result, bad("Merge commits are unsupported for " + q.Operation + "; use native Git")
		}
	} else if q.Operation != "rebase" || q.Rebase.KeepBase != options.Enabled {
		if _, er = e.Git.Checked(ctx, "merge-base", s.before, s.target.OID); er != nil {
			return result, er
		}
	}
	if q.Operation == "rebase" {
		if s.plan, er = s.planRebase(); er != nil {
			return result, er
		}
		args := []string{"rev-list", "--merges", s.before, "--not", s.plan.UpstreamOID}
		if s.plan.ForkOID != "" {
			args = append(args, s.plan.ForkOID)
		}
		merges, er := e.Git.Text(ctx, args...)
		if er != nil {
			return result, er
		}
		if merges != "" {
			return result, bad("Rebasing merge commits is unsupported")
		}
	}
	if er = s.startJournal(); er != nil {
		return result, er
	}
	return s.execute(nil)
}
func validateRequest(q Request) error {
	if q.Validation != nil && len(q.Validation) == 0 {
		return bad("Validation executable is required")
	}
	if q.RecordConflict && q.Operation != "merge" {
		return bad("--record-conflict is only supported for merge")
	}
	if q.Operation == "resolve" {
		if q.Continue || q.Target != "" || q.Onto != nil || q.Commit.Present() || q.Rebase.Present() || q.MergeFF != "" || q.Rerere.Present() {
			return bad("Resolve accepts only repository, review and reporting options")
		}
		return nil
	}
	if q.Operation == "stash-pop" {
		if q.Continue || q.Onto != nil || q.Commit.Present() || q.Rebase.Present() || q.MergeFF != "" || q.Rerere.Present() {
			return bad("Stash pop accepts a stash selector and repository, review and reporting options")
		}
		return nil
	}
	if q.Operation != "merge" && q.Operation != "rebase" && q.Operation != "cherry-pick" && q.Operation != "revert" {
		return bad("Operation must be rebase, merge, cherry-pick, revert, stash pop or resolve")
	}
	if e := q.Commit.Validate(); e != nil {
		return e
	}
	if e := q.Rebase.Validate(); e != nil {
		return e
	}
	if q.Continue {
		if q.Operation != "rebase" && len(q.Validation) > 0 {
			return bad("--check with --continue is only supported for rebase")
		}
		if q.Target != "" || q.Onto != nil || q.Commit.Present() || q.Rebase.Present() || q.MergeFF != "" || q.Rerere.Present() {
			return bad("Continuation does not accept initial integration options")
		}
		return nil
	}
	if q.Target == "" {
		return bad("An integration target is required")
	}
	if q.Operation != "rebase" && (q.Onto != nil || q.Rebase.Present()) {
		return bad("Rebase options are only supported for rebase")
	}
	if q.Rebase.KeepBase == options.Enabled && q.Onto != nil {
		return bad("--keep-base and --onto cannot be used together")
	}
	if q.Operation != "merge" && (q.Commit.Message != nil || q.Commit.Log != nil || q.Commit.Cleanup != "" || q.Commit.VerifySignatures.Present() || q.MergeFF != "") {
		return bad("Messages, log, cleanup, signature verification and fast-forward policy are only supported for merge")
	}
	if q.MergeFF != "" && q.MergeFF != "ff" && q.MergeFF != "no-ff" && q.MergeFF != "ff-only" {
		return bad("Invalid merge fast-forward policy")
	}
	return nil
}
func (s *session) text(args ...string) (string, error) { return s.engine.Git.Text(s.ctx, args...) }
func (s *session) admit(requireCleanCheckout bool) (string, error) {
	g := s.engine.Git
	// A paused rebase normally detaches HEAD. Diagnose the existing
	// operation or unmerged index before suggesting a branch switch.
	active, e := g.Active(s.ctx)
	if e != nil {
		return "", e
	}
	if active {
		return "", gitPrecondition("operation_in_progress", "A Git operation is already in progress")
	}
	stages, e := g.Conflicts(s.ctx)
	if e != nil {
		return "", e
	}
	if len(stages) > 0 {
		return "", gitPrecondition("unmerged_index", "The index contains unresolved conflicts")
	}
	r, e := g.Run(s.ctx, "symbolic-ref", "-q", "HEAD")
	if e != nil {
		return "", e
	}
	ref := strings.TrimSpace(string(r.Stdout))
	if !strings.HasPrefix(ref, "refs/heads/") {
		return "", gitPrecondition("detached_head", "A local branch must be checked out")
	}
	if requireCleanCheckout {
		r, e = g.Checked(s.ctx, "status", "--porcelain", "--untracked-files=all")
		if e != nil {
			return "", e
		}
		if len(r.Stdout) > 0 {
			return "", gitPrecondition("dirty_worktree", "Repository must be clean before integration")
		}
	}
	for _, identity := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		if _, e = g.Checked(s.ctx, "var", identity); e != nil {
			return "", e
		}
	}
	return strings.TrimPrefix(ref, "refs/heads/"), nil
}
func (s *session) pin(revision string, includeCurrent bool) (resolver.Pin, error) {
	oid, e := s.engine.Git.ResolveCommit(s.ctx, revision)
	if failure.IsKind(e, failure.Precondition) {
		detail := strings.TrimSpace(strings.TrimSuffix(e.Error(), "fatal: Needed a single revision"))
		if key := s.engine.Config.ResolvedAPIKey(s.lookupEnv); key != "" {
			revision = strings.ReplaceAll(revision, key, "<redacted>")
			detail = strings.ReplaceAll(detail, key, "<redacted>")
		}
		message := "Cannot resolve " + strconv.Quote(revision) + " to a commit"
		if detail != "" {
			message += ": " + detail
		}
		return resolver.Pin{}, gitPrecondition("invalid_revision", message)
	}
	if e != nil {
		return resolver.Pin{}, e
	}
	p := resolver.Pin{OID: oid}
	r, e := s.engine.Git.Run(s.ctx, "rev-parse", "--symbolic-full-name", "--verify", "--end-of-options", revision)
	if e != nil {
		return p, e
	}
	ref := strings.TrimSpace(string(r.Stdout))
	if strings.HasPrefix(ref, "refs/") && (includeCurrent || ref != "refs/heads/"+s.branch) {
		p.Reference = ref
	}
	return p, nil
}
func (s *session) verifyPins() error {
	for _, p := range []resolver.Pin{s.target, s.onto} {
		if p.Reference != "" {
			oid, e := s.engine.Git.CommitOID(s.ctx, p.Reference)
			if e != nil {
				return e
			}
			if oid != p.OID {
				return stopped("Input reference changed during integration")
			}
		}
	}
	return nil
}
func (s *session) loadAssistance() error {
	if s.engine.Config.Model == "" {
		c, err := config.Load(s.ctx, s.engine.Git)
		if err != nil {
			return err
		}
		s.engine.Config = c
	}
	return s.engine.Config.Validate()
}

func (s *session) startJournal() error {
	if s.engine.OnConfig != nil {
		s.engine.OnConfig(s.engine.Config)
	}
	s.engine.Report.SetSecret(s.engine.Config.ResolvedAPIKey(s.lookupEnv))
	gitdir, e := s.engine.Git.GitDir(s.ctx)
	if e != nil {
		return e
	}
	j, e := journal.StartRun(gitdir, journal.RunInfo{
		Operation: s.request.Operation, Branch: s.branch, Before: s.before, Target: s.request.Target, Pin: s.target, Onto: s.onto.OID, Worktree: s.engine.Git.Dir,
		Provider: s.engine.Config.Provider, Model: s.engine.Config.Model, MinConfidence: s.engine.Config.MinConfidence, Interactive: s.request.Interactive,
	}, s.engine.Config.ResolvedAPIKey(s.lookupEnv))
	if e != nil {
		return e
	}
	s.journal = j
	metrics := journal.ExecutionFrom(s.ctx)
	if metrics != nil {
		metrics.Summary.Model = journal.ModelSummary{Provider: s.engine.Config.Provider, ConfiguredModel: s.engine.Config.Model, ContextCapacity: s.engine.Config.ModelContextTokens, MaxOutputTokens: s.engine.Config.ModelMaxOutputTokens}
	}
	s.result = Result{Status: "running", BeforeOID: s.before}
	return nil
}
func (s *session) lookupEnv(key string) (string, bool) {
	if s.engine.Git.Env == nil {
		return os.LookupEnv(key)
	}
	for _, v := range s.engine.Git.Env {
		k, x, ok := strings.Cut(v, "=")
		if ok && k == key {
			return x, true
		}
	}
	return "", false
}
func (s *session) execute(resumed *position) (Result, error) {
	return s.runJournaled(func() error {
		if !s.result.Integrated {
			if err := s.integrate(resumed); err != nil {
				return err
			}
		}
		if err := s.verifyResult(); err != nil {
			return err
		}
		if s.rawMergeTree != "" {
			if err := s.recordConflict(); err != nil {
				return journal.Attribute(err, "git", "record_conflict_failed", "integration")
			}
			return s.journal.Save()
		}
		return nil
	})
}

func (s *session) runJournaled(run func() error) (result Result, err error) {
	defer func() {
		if x := recover(); x != nil {
			_ = s.journal.Finish(stopped("Unexpected engine failure"))
			panic(x)
		}
		if s.capture != nil {
			if e := sequence.Verify(*s.capture); e != nil {
				err = errors.Join(err, stopped(e.Error()))
			}
		}
		if err != nil {
			err = failure.Wrap(failure.Execution, string(s.journal.Redact([]byte(err.Error()))), err)
		}
		if !s.journal.Persistent() {
			s.result.Directory = ""
		}
		result = s.result
	}()
	err = run()
	if s.journal.Persistent() && !cleanupUncertain(err) {
		s.noteCommit()
	}
	return s.result, err
}

func (s *session) completed() error {
	oid, e := s.engine.Git.CommitOID(s.ctx, "HEAD")
	if e != nil {
		return e
	}
	s.result.Integrated = true
	s.result.ResultOID = oid
	s.journal.Integrated(oid)
	return s.journal.Save()
}
func (s *session) verifyResult() error {
	oid, e := s.engine.Git.CommitOID(s.ctx, "HEAD")
	if e != nil {
		return e
	}
	if oid != s.result.ResultOID {
		return stopped("HEAD changed before final verification")
	}
	// Recording the conflict only changes commit history. The resolved tree
	// comes from the native merge commit, independently of local edits.
	branch, e := s.admit(s.rawMergeTree == "")
	if e != nil {
		return stopped("Git result failed checkout verification: " + e.Error())
	}
	if branch != s.branch {
		return stopped("Checked-out branch changed during integration")
	}
	branchOID, e := s.engine.Git.BranchOID(s.ctx, s.branch)
	if e != nil {
		return e
	}
	if branchOID != s.result.ResultOID {
		return stopped("Current branch changed during final verification")
	}
	if e = s.verifyPins(); e != nil {
		return e
	}
	if s.request.Operation == "cherry-pick" || s.request.Operation == "revert" {
		line, e := s.text("rev-list", "--parents", "-n", "1", oid)
		if e != nil {
			return e
		}
		parents := strings.Fields(line)
		if len(parents) != 2 || parents[1] != s.before {
			return stopped("Integration result is not one commit on the original branch")
		}
		return nil
	}
	base := s.target.OID
	if s.plan != nil {
		base = s.plan.BaseOID
	}
	for _, parent := range []string{base, s.before} {
		if s.request.Operation == "rebase" && parent == s.before {
			continue
		}
		r, e := s.engine.Git.Run(s.ctx, "merge-base", "--is-ancestor", parent, oid)
		if e != nil {
			return e
		}
		if r.ExitCode != 0 {
			return stopped("Integration result does not contain required pinned ancestry")
		}
	}
	return nil
}
