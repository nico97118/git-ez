// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"slices"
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

func (s *session) resolve(stages git.Conflicts) (err error) {
	started := time.Now()
	s.result.ConflictSets++
	s.result.ConflictFiles += len(stages)
	s.engine.Report.Resolving(s.result.ConflictSets, len(stages), s.engine.Config.Model, s.engine.Config.Provider)
	err = s.resolveOnce(stages)
	s.describeArbitration(err)
	if s.logs != nil && !cleanupUncertain(err) && s.ctx.Err() == nil {
		if packErr := s.logs.CommitStop(); packErr != nil && s.engine.Err != nil {
			terminal.AuditWarning(s.engine.Err, "incomplete audit consolidation; retaining working evidence")
		}
	}
	elapsed := time.Since(started)
	s.result.ResolutionTime += elapsed
	if err == nil {
		s.engine.Report.Success(terminal.Resolved, elapsed.Seconds())
	}
	return err
}

func (s *session) resolveOnce(stages git.Conflicts) (err error) {
	var state *conflictstate.State
	if s.request.Interactive {
		state, err = conflictstate.New(s.ctx, s.engine.Git)
		if err != nil {
			return err
		}
		defer func() {
			if cleanupUncertain(err) {
				err = failure.Wrap(failure.Cleanup, err.Error()+". Backup retained at "+state.Directory, err)
				return
			}
			err = errors.Join(err, state.Close())
		}()
	}
	r, err := s.admitStop(stages, state)
	if err != nil {
		return err
	}
	if err := s.startAssistance(); err != nil {
		return err
	}
	r.configureResolver()
	if err := r.recordConflicts(); err != nil {
		return err
	}
	if state != nil {
		review := interactiveReview{admittedStop: r, state: state}
		return review.reviewConflicts()
	}
	return r.resolveAutomatically()
}

func (s *session) admitStop(stages git.Conflicts, state *conflictstate.State) (*admittedStop, error) {
	g := s.engine.Git
	var verifyMetadata func() error
	switch {
	case state != nil:
		verifyMetadata = func() error { return state.VerifyControl(s.ctx) }
	case s.manual != nil:
		verifyMetadata = s.manual.control.Verify
	default:
		control, err := conflictstate.CaptureControl(s.ctx, g)
		if err != nil {
			return nil, err
		}
		verifyMetadata = control.Verify
	}
	head, e := g.CommitOID(s.ctx, "HEAD")
	if e != nil {
		return nil, e
	}
	ref, e := g.Run(s.ctx, "symbolic-ref", "-q", "HEAD")
	if e != nil {
		return nil, e
	}
	index, e := g.Checked(s.ctx, "ls-files", "--stage", "-z")
	if e != nil {
		return nil, e
	}
	var identity *position
	symbolic := strings.TrimSpace(string(ref.Stdout))
	if s.manual != nil {
		current, err := g.Conflicts(s.ctx)
		if err != nil {
			return nil, err
		}
		if !maps.EqualFunc(stages, current, maps.Equal) {
			return nil, stopped("Unmerged index entries changed before resolution")
		}
	} else {
		identity = s.position()
		if s.request.Operation != "rebase" && (head != s.before || symbolic != "refs/heads/"+s.branch) {
			return nil, stopped("Native Git changed branch/head before the conflict stop")
		}
		if s.request.Operation == "rebase" && symbolic != "" {
			return nil, stopped("Rebase conflict must retain native detached HEAD")
		}
	}
	if e = s.guard(head, symbolic, index.Stdout, identity); e != nil {
		return nil, e
	}
	baseline, e := s.baseline()
	if e != nil {
		return nil, e
	}
	conflicts := make([]resolver.Conflict, 0, len(stages))
	for _, name := range slices.Sorted(maps.Keys(stages)) {
		c, e := s.conflict(name, stages[name])
		if e != nil {
			return nil, e
		}
		conflicts = append(conflicts, c)
	}

	return &admittedStop{
		session: s, stopID: journal.ID(), round: s.result.ConflictSets,
		stages: stages, baseline: baseline,
		stop:   resolver.Stop{HeadOID: head, Conflicts: conflicts},
		branch: symbolic, identity: identity, index: index.Stdout, verifyMetadata: verifyMetadata,
	}, nil
}

func (s *session) startAssistance() error {
	if s.resolver == nil && s.engine.NewResolver != nil {
		s.resolver = s.engine.NewResolver(s.engine.Config)
	}
	if s.resolver == nil {
		return stopped("No resolver is configured in this native-engine build; use native Git to resolve and continue")
	}
	if e := s.journal.Promote(); e != nil {
		return e
	}
	s.result.Directory = s.journal.Directory
	if s.logs == nil {
		patches, e := s.journal.Child("conflicts")
		if e != nil {
			return e
		}
		s.patches = patches
		s.logs = s.journal.NewRunLogs()
	}

	return nil
}

func (r *admittedStop) configureResolver() {
	s := r.session
	stop := &r.stop
	stop.Operation = s.request.Operation
	stop.Worktree = s.engine.Git.Dir
	stop.Branch = s.branch
	stop.BeforeOID = s.before
	stop.Target = s.target
	stop.Validation = append([]string{}, s.request.Validation...)
	stop.ArtifactDirectory = s.journal.Directory
	stop.Arbitrate = func(_ context.Context, request resolver.ArbitrationRequest, _ bool) (resolver.ArbitrationResponse, error) {
		if err := request.Validate(); err != nil {
			return resolver.ArbitrationResponse{}, failure.Wrap(failure.ArbitrationProtocol, "Invalid human arbitration request", err)
		}
		s.recordArbitration(r.stopID, "resolution", r.round, s.journal.ReviewCount(), request, "stopped", resolver.ArbitrationResponse{})
		arbitrationErr := failure.Wrap(failure.Arbitration, "Human arbitration required", &arbitrationStop{request: request})
		return resolver.ArbitrationResponse{}, errors.Join(arbitrationErr, s.journal.Save())
	}

	environment := s.engine.Git.Env
	if environment == nil {
		environment = os.Environ()
	}
	environment = append([]string{}, environment...)
	stop.Environment = func() []string { return append([]string{}, environment...) }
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
}

func (r *admittedStop) recordConflicts() error {
	s := r.session
	r.records = make(map[string]*journal.Conflict, len(r.stages))
	for i, c := range r.stop.Conflicts {
		record := s.journal.NewConflict(c.Path, r.stopID, r.stop.HeadOID, r.round)
		r.stop.Conflicts[i].ID = record.ID
		if e := s.initialConflict(record, c, r.stages[c.Path]); e != nil {
			return failure.Wrap(failure.Audit, "Cannot save initial conflict", e)
		}
		if r.identity != nil {
			record.ReplayOID = r.identity.OID
		}
		r.records[c.Path] = record
		s.journal.AddConflict(record)
	}
	return s.journal.Save()
}

func (r *admittedStop) resolveAutomatically() (err error) {
	s, stop := r.session, r.stop
	a, e := r.newAttempt()
	if e != nil {
		return e
	}
	child, review := a.Artifacts, a.Review
	defer child.Close()
	defer func() { s.compactProposal(child, stop, r.records, review, a.capture, err) }()
	defer r.finishAttempt(a, &err)
	if e = s.journal.Save(); e != nil {
		return e
	}
	decision, resolveErr := s.propose(a, stop, 1)
	arbitration := failure.IsKind(resolveErr, failure.Arbitration) || failure.IsKind(resolveErr, failure.ArbitrationProtocol)
	if !arbitration {
		review.Status = "proposed"
		if e = review.SaveDecision(decision); e != nil {
			return errors.Join(e, resolveErr)
		}
	}
	if e = s.journal.Save(); e != nil {
		return errors.Join(e, resolveErr)
	}
	if arbitration {
		return errors.Join(resolveErr, s.ctx.Err())
	}
	if ctxErr := s.ctx.Err(); ctxErr != nil {
		return errors.Join(ctxErr, resolveErr)
	}
	if resolveErr != nil {
		return failure.Wrap(failure.Execution, "Resolver failed; worktree preserved", resolveErr)
	}
	s.engine.Report.Detail(terminal.Validating)
	if e = s.validateDecision(decision); e != nil {
		return e
	}
	if decision.Confidence < s.engine.Config.MinConfidence {
		review.Status = "low_confidence"
		return stopped("Resolver confidence below threshold; worktree preserved")
	}
	if e = s.guard(stop.HeadOID, r.branch, r.index, r.identity); e != nil {
		return e
	}
	selected, evidence, e := s.proposalFiles(stop.Conflicts, r.baseline, nil)
	if e != nil {
		return e
	}
	_, e = s.captureReview(a, selected, evidence)
	if e != nil {
		return e
	}
	review.Decide("automatic_accept")
	if e = s.journal.Save(); e != nil {
		return e
	}
	return r.applyApproved(a, evidence)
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
