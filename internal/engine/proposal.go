// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/conflictstate"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/process"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/sequence"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

type fileEvidence struct {
	MarkerSize  int              `json:"-"`
	Path        string           `json:"path"`
	Content     *string          `json:"content"`
	Fingerprint *git.Fingerprint `json:"fingerprint"`
}

func unique(paths []string) []string {
	m := map[string]bool{}
	for _, p := range paths {
		m[p] = true
	}
	a := make([]string, 0, len(m))
	for p := range m {
		a = append(a, p)
	}
	sort.Strings(a)
	return a
}
func (s *session) baseline() (map[string]*git.Fingerprint, error) {
	paths, e := s.engine.Git.ProposalPaths(s.ctx)
	if e != nil {
		return nil, e
	}
	out := map[string]*git.Fingerprint{}
	for _, p := range paths {
		fp, e := s.engine.Git.Fingerprint(p)
		if e == nil {
			out[p] = fp
		}
	}
	return out, nil
}
func (s *session) conflict(name string, versions map[int]git.Stage) (resolver.Conflict, error) {
	markerSize, err := s.engine.Git.ConflictMarkerSize(s.ctx, name)
	c := resolver.Conflict{Path: name, MarkerSize: markerSize}
	if err != nil {
		return c, err
	}
	mode := ""
	for n, v := range versions {
		if (v.Mode != "100644" && v.Mode != "100755") || (mode != "" && mode != v.Mode) {
			return c, stopped("Non-regular file or mode conflict requires manual resolution: " + name)
		}
		mode = v.Mode
		raw, e := s.engine.Git.Blob(s.ctx, v, 10_000_000)
		if e != nil {
			return c, e
		}
		if !utf8.Valid(raw) || bytes.ContainsRune(raw, 0) {
			return c, stopped("Binary or non-UTF-8 conflict requires manual resolution: " + name)
		}
		text := string(raw)
		switch n {
		case 1:
			c.Base = &text
		case 2:
			c.Ours = &text
		case 3:
			c.Theirs = &text
		}
	}
	p, e := s.engine.Git.SafePath(name)
	if e != nil {
		return c, e
	}
	raw, e := journal.Read(p, 10_000_000)
	if os.IsNotExist(e) {
		return c, nil
	}
	if e != nil {
		return c, e
	}
	if !utf8.Valid(raw) || bytes.ContainsRune(raw, 0) {
		return c, stopped("Binary or non-UTF-8 working conflict requires manual resolution")
	}
	text := string(raw)
	c.Marked = &text
	return c, nil
}
func (s *session) guard(head, symbolic string, index []byte, identity *position) error {
	if err := s.guardControl(head, symbolic, identity); err != nil {
		return err
	}
	g := s.engine.Git
	actual, e := g.Checked(s.ctx, "ls-files", "--stage", "-z")
	if e != nil {
		return e
	}
	if !bytes.Equal(index, actual.Stdout) {
		return stopped("Resolver changed the index; staging belongs to the engine")
	}
	if s.capture != nil {
		if e = sequence.Verify(*s.capture); e != nil {
			return e
		}
	}
	return nil
}

func (s *session) guardControl(head, symbolic string, identity *position) error {
	g := s.engine.Git
	now, e := g.CommitOID(s.ctx, "HEAD")
	if e != nil {
		return e
	}
	ref, e := g.Run(s.ctx, "symbolic-ref", "-q", "HEAD")
	if e != nil {
		return e
	}
	if now != head || strings.TrimSpace(string(ref.Stdout)) != symbolic {
		return stopped("Resolver changed Git control state or input refs")
	}
	if s.manual != nil {
		return s.guardManualOperation(now, symbolic)
	}
	return s.guardIntegration(identity)
}

func (s *session) guardIntegration(identity *position) error {
	g := s.engine.Git
	branch, e := g.BranchOID(s.ctx, s.branch)
	if e != nil {
		return e
	}
	if branch != s.before {
		return stopped("Resolver changed Git control state or input refs")
	}
	if e = s.verifyPins(); e != nil {
		return e
	}
	active, e := g.IntegrationActive(s.ctx, s.request.Operation)
	if e != nil {
		return e
	}
	if !active {
		return stopped("Resolver changed Git operation metadata")
	}
	if s.request.Operation == "rebase" {
		now := s.position()
		if identity == nil || now == nil || *now != *identity {
			return stopped("Resolver changed rebase identity or replay position")
		}
	} else {
		marker := integrationTargetMarker(s.request.Operation)
		if s.request.Operation == "cherry-pick" || s.request.Operation == "revert" {
			seq, e := g.HasMarker(s.ctx, "sequencer")
			if e != nil {
				return e
			}
			if seq {
				return stopped("Git sequencer unexpectedly active")
			}
		}
		oid, e := g.CommitOID(s.ctx, marker)
		if e != nil || oid != s.target.OID {
			return stopped("Resolver changed Git operation target")
		}
	}
	return nil
}

func (s *session) verifyNoConflicts() error {
	remaining, err := s.engine.Git.Conflicts(s.ctx)
	if err != nil {
		return err
	}
	if len(remaining) > 0 {
		return stopped("Unmerged index entries remain")
	}
	return nil
}

func cleanupUncertain(err error) bool { return failure.IsKind(err, failure.Cleanup) }
func (s *session) resolve(stages git.Conflicts, round int) (err error) {
	s.engine.Report.SetSecret(s.engine.Config.ResolvedAPIKey(s.lookupEnv))
	started := time.Now()
	s.result.ConflictSets++
	s.result.ConflictFiles += len(stages)
	s.engine.Report.Highlight(termstyle.Warning, "git-ez: Resolving conflict set %d (%s)", s.result.ConflictSets, terminal.Count(len(stages), "file"))
	if s.result.ConflictSets == 1 {
		s.engine.Report.Info("  Model: %s (%s)", s.engine.Config.Model, s.engine.Config.Provider)
	} else {
		s.engine.Report.Detail("  Model: %s (%s)", s.engine.Config.Model, s.engine.Config.Provider)
	}
	err = s.resolveStop(stages, round)
	s.describeArbitration(err)
	if s.logs != nil && !cleanupUncertain(err) && s.ctx.Err() == nil {
		if packErr := s.logs.CommitStop(); packErr != nil && s.engine.Err != nil {
			fmt.Fprintln(s.engine.Err, "git-ez: warning: incomplete audit consolidation; retaining working evidence")
		}
	}
	elapsed := time.Since(started)
	s.result.ResolutionTime += elapsed
	if err == nil {
		s.engine.Report.Highlight(termstyle.Success, "git-ez: Conflict set resolved (%.1fs)", elapsed.Seconds())
	}
	return err
}

func (s *session) resolveStop(stages git.Conflicts, round int) (err error) {
	if !s.request.Interactive {
		return s.resolveOnce(stages, round, nil)
	}
	state, e := conflictstate.New(s.ctx, s.engine.Git)
	if e != nil {
		return e
	}
	defer func() {
		if cleanupUncertain(err) {
			err = failure.Wrap(failure.Cleanup, err.Error()+". Backup retained at "+state.Directory, err)
			return
		}
		err = errors.Join(err, state.Close())
	}()
	return s.resolveOnce(stages, round, state)
}
func (s *session) resolveOnce(stages git.Conflicts, round int, state *conflictstate.State) (err error) {
	g := s.engine.Git
	head, e := g.CommitOID(s.ctx, "HEAD")
	if e != nil {
		return e
	}
	ref, e := g.Run(s.ctx, "symbolic-ref", "-q", "HEAD")
	if e != nil {
		return e
	}
	index, e := g.Checked(s.ctx, "ls-files", "--stage", "-z")
	if e != nil {
		return e
	}
	var identity *position
	symbolic := strings.TrimSpace(string(ref.Stdout))
	if s.manual != nil {
		current, err := g.Conflicts(s.ctx)
		if err != nil {
			return err
		}
		if !maps.EqualFunc(stages, current, maps.Equal) {
			return stopped("Unmerged index entries changed before resolution")
		}
	} else {
		identity = s.position()
		if s.request.Operation != "rebase" && (head != s.before || symbolic != "refs/heads/"+s.branch) {
			return stopped("Native Git changed branch/head before the conflict stop")
		}
		if s.request.Operation == "rebase" && symbolic != "" {
			return stopped("Rebase conflict must retain native detached HEAD")
		}
	}
	if e = s.guard(head, symbolic, index.Stdout, identity); e != nil {
		return e
	}
	baseline, e := s.baseline()
	if e != nil {
		return e
	}
	names := make([]string, 0, len(stages))
	for name := range stages {
		names = append(names, name)
	}
	sort.Strings(names)
	conflicts := make([]resolver.Conflict, 0, len(names))
	records := map[string]map[string]any{}
	for _, name := range names {
		c, e := s.conflict(name, stages[name])
		if e != nil {
			return e
		}
		conflicts = append(conflicts, c)
	}
	if s.engine.Resolver == nil {
		return stopped("No resolver is configured in this native-engine build; use native Git to resolve and continue")
	}
	if e = s.journal.Promote(); e != nil {
		return e
	}
	s.result.Directory = s.journal.Directory
	if s.engine.ConsolidateAudit && s.logs == nil {
		s.patches, e = s.journal.Child("conflicts")
		if e != nil {
			return e
		}
		s.logs = s.journal.NewRunLogs()
		s.journal.View["layout"] = "jsonl-v1"
	}
	stopID := journal.ID()
	stop := resolver.Stop{Operation: s.request.Operation, Worktree: g.Dir, Branch: s.branch, BeforeOID: s.before, HeadOID: head, Target: s.target, Conflicts: conflicts, Validation: append([]string{}, s.request.Validation...), ArtifactDirectory: s.journal.Directory}
	stop.Arbitrate = func(_ context.Context, request resolver.ArbitrationRequest, _ bool) (resolver.ArbitrationResponse, error) {
		if err := request.Validate(); err != nil {
			return resolver.ArbitrationResponse{}, failure.Wrap(failure.ArbitrationProtocol, "Invalid human arbitration request", err)
		}
		s.recordArbitration(stopID, "resolution", round, len(s.journal.View["reviews"].([]any)), request, "stopped", resolver.ArbitrationResponse{})
		arbitrationErr := failure.Wrap(failure.Arbitration, "Human arbitration required", &arbitrationStop{request: request})
		return resolver.ArbitrationResponse{}, errors.Join(arbitrationErr, s.journal.Save())
	}

	environment := g.Env
	if environment == nil {
		environment = os.Environ()
	}
	environment = append([]string{}, environment...)
	stop.Environment = func() []string { return append([]string{}, environment...) }
	stop.Retain = func(ev resolver.Evidence) error {
		relative, e := filepath.Rel(s.journal.Directory, ev.Directory)
		if e != nil || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return stopped("Resolver evidence escaped engine journal")
		}
		s.result.TokensInput += ev.InputTokens
		s.result.TokensOutput += ev.OutputTokens
		records, _ := s.journal.View["sessions"].([]any)
		for _, item := range records {
			record := item.(map[string]any)
			if record["artifacts"] == filepath.ToSlash(relative) {
				record["status"] = ev.Status
				record["model_calls"] = ev.ModelCalls
				record["tool_calls"] = ev.ToolCalls
				record["input_tokens"] = ev.InputTokens
				record["output_tokens"] = ev.OutputTokens
				return s.journal.Save()
			}
		}
		if s.logs != nil {
			s.logs.Track(filepath.ToSlash(relative))
		}
		s.journal.View["sessions"] = appendRecord(s.journal.View["sessions"], map[string]any{"stop_id": stopID, "phase": "analysis", "round": round, "runtime": ev.Runtime, "artifacts": filepath.ToSlash(relative), "status": ev.Status, "model_calls": ev.ModelCalls, "tool_calls": ev.ToolCalls, "input_tokens": ev.InputTokens, "output_tokens": ev.OutputTokens})
		return s.journal.Save()
	}
	if s.onto.OID != "" {
		p := s.onto
		stop.Onto = &p
	}
	if s.plan != nil {
		stop.ResultBaseOID = s.plan.BaseOID
		stop.ReplayBoundaryOID = s.plan.SelectionOID
	} else {
		stop.ResultBaseOID = s.target.OID
	}
	for i, c := range conflicts {
		number := len(s.journal.View["conflicts"].([]any)) + 1
		record := map[string]any{"id": journal.ID(), "number": number, "path": c.Path, "round": round, "stop_id": stopID, "status": "pending", "head": head, "artifacts": map[string]any{}}
		conflicts[i].ID = record["id"].(string)
		if e = s.initialConflict(record, c, stages[c.Path]); e != nil {
			return failure.Wrap(failure.Audit, "Cannot save initial conflict", e)
		}
		if identity != nil {
			record["replay_oid"] = identity.OID
		}
		records[c.Path] = record
		s.journal.View["conflicts"] = appendRecord(s.journal.View["conflicts"], record)
	}
	if e = s.journal.Save(); e != nil {
		return e
	}
	if state != nil {
		return s.reviewConflicts(stop, stages, round, baseline, records, state, head, symbolic, index.Stdout, identity)
	}
	number := len(s.journal.View["reviews"].([]any)) + 1
	child, e := s.journal.Child(fmt.Sprintf("proposal-%04d", number))
	if e != nil {
		return e
	}
	defer child.Close()
	if s.logs != nil {
		s.logs.Track(filepath.Base(child.Directory))
	}
	var capture proposalCapture
	review := map[string]any{"id": journal.ID(), "round": round, "attempt": number, "stop_id": stopID, "status": "running", "started_at": time.Now().UTC(), "application": "not_staged", "diff_base_oid": head, "artifacts": filepath.Base(child.Directory)}
	ids := []string{}
	for _, c := range conflicts {
		ids = append(ids, records[c.Path]["id"].(string))
	}
	review["conflict_ids"] = ids
	s.journal.View["reviews"] = appendRecord(s.journal.View["reviews"], review)
	if e = s.journal.Save(); e != nil {
		return e
	}
	originalRetain := stop.Retain
	stop.Retain = func(ev resolver.Evidence) error {
		if err := originalRetain(ev); err != nil {
			return err
		}
		sessions := s.journal.View["sessions"].([]any)
		last := sessionEvidence(sessions, s.journal.Directory, ev.Directory)
		if last == nil {
			return stopped("Missing saved session")
		}
		last["phase"] = "resolution"
		last["review_id"] = review["id"]
		last["attempt"] = number
		last["stop_id"] = stopID
		review["session"] = last["artifacts"]
		return s.journal.Save()
	}
	s.result.ResolverCalls++
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		m.Summary.Resolution.Attempts++
		m.Summary.Resolution.InitialAttempts++
	}
	decision, resolveErr := s.resolveAttempt(stop, 1)
	if !failure.IsKind(resolveErr, failure.Arbitration) && !failure.IsKind(resolveErr, failure.ArbitrationProtocol) {
		review["resolution"] = decision
		review["status"] = "proposed"
		if e = child.JSON("decision.json", decision); e != nil {
			return errors.Join(e, resolveErr)
		}
	}
	defer func() { s.compactProposal(child, stop, records, review, capture, err) }()
	defer func() {
		if review["application"] != "staged" {
			if err != nil {
				review["error"] = string(s.journal.Redact([]byte(err.Error())))
			}
			review["status"] = "failed"
			if failure.IsKind(err, failure.Arbitration) {
				review["status"] = "arbitration_required"
			}
			if s.ctx.Err() != nil {
				review["status"] = "interrupted"
			}
			if s.ctx.Err() == nil && resolveErr == nil && decision.Validate() == nil && decision.Confidence < s.engine.Config.MinConfidence {
				review["status"] = "low_confidence"
			}
			if !cleanupUncertain(resolveErr) && !cleanupUncertain(err) {
				if captureErr := s.captureFailedAttempt(&capture, child, stages, baseline); captureErr != nil {
					review["capture_error"] = "Failed proposal capture unavailable"
					err = errors.Join(err, captureErr)
				}
			}
			_ = s.journal.Save()
		}
	}()
	if e = s.journal.Save(); e != nil {
		return errors.Join(e, resolveErr)
	}
	if failure.IsKind(resolveErr, failure.Arbitration) || failure.IsKind(resolveErr, failure.ArbitrationProtocol) {
		return errors.Join(resolveErr, s.ctx.Err())
	}
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	if resolveErr != nil {
		return failure.Wrap(failure.Execution, "Resolver failed; worktree preserved", resolveErr)
	}
	if e = s.ctx.Err(); e != nil {
		return e
	}
	s.engine.Report.Detail("git-ez: Validating proposal...")
	if e = s.validateDecision(decision); e != nil {
		return e
	}
	if decision.Confidence < s.engine.Config.MinConfidence {
		return stopped("Resolver confidence below threshold; worktree preserved")
	}
	if e = s.guard(head, symbolic, index.Stdout, identity); e != nil {
		return e
	}
	selected, evidence, e := s.proposalFiles(stop.Conflicts, baseline, nil)
	if e != nil {
		return e
	}
	review["diff_base_oid"] = head
	_, hashes, e := s.captureReview(&capture, child, decision, selected, evidence)
	if e != nil {
		return e
	}
	review["decided_at"] = time.Now().UTC()
	review["decision"] = "automatic_accept"
	review["origin"] = "model"
	if e = s.journal.Save(); e != nil {
		return e
	}
	// Detect mutations during evidence capture, including Git filters that will
	// subsequently run during staging. Audit failure never permits staging.
	if e = s.guard(head, symbolic, index.Stdout, identity); e != nil {
		return e
	}
	if e = verifyReviewEvidence(child, hashes); e != nil {
		return e
	}
	if e = s.selectedConflicts(stop, evidence, records, review); e != nil {
		return e
	}
	if e = s.stageProposal(selected, evidence, records); e != nil {
		review["application"] = "staging_failed"
		return failure.Wrap(failure.Execution, e.Error()+". Inspect the index before continuing", e)
	}
	if s.manual != nil {
		if e = s.guardControl(head, symbolic, identity); e != nil {
			review["application"] = "staging_failed"
			return failure.Wrap(failure.Execution, e.Error()+". Inspect the index before continuing", e)
		}
	}
	if m := journal.ExecutionFrom(s.ctx); m != nil {
		m.Summary.Resolution.AcceptedProposals++
	}
	review["status"] = "applied"
	review["staged_at"] = time.Now().UTC()
	review["application"] = "staged"
	review["paths"] = selected
	for _, f := range evidence {
		if record := records[f.Path]; record != nil {
			record["status"] = "applied"
			record["application"] = "staged"
		}
	}
	return s.journal.Save()
}

type validationCapture struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (c *validationCapture) Write(p []byte) (int, error) {
	n := len(p)
	remaining := max(0, c.limit-c.buffer.Len())
	if n > remaining {
		c.truncated = true
	}
	_, e := c.buffer.Write(p[:min(n, remaining)])
	return n, e
}
func runValidation(ctx context.Context, g git.Client, args []string, timeout time.Duration, stdout, stderr io.Writer) (process.Result, error) {
	env := g.Env
	if env == nil {
		env = os.Environ()
	}
	return process.Run(ctx, process.Request{Args: args, Dir: g.Dir, Env: git.Environment(env, true), Timeout: timeout, Stdout: stdout, Stderr: stderr})
}

func sessionEvidence(sessions []any, base, dir string) map[string]any {
	rel, err := filepath.Rel(base, dir)
	if err != nil {
		return nil
	}
	for _, item := range sessions {
		entry := item.(map[string]any)
		if entry["artifacts"] == filepath.ToSlash(rel) {
			return entry
		}
	}
	return nil
}
