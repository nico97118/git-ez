// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"context"
	"errors"
	"io"
	"maps"
	"slices"

	"github.com/nico97118/git-ez-go/internal/conflictstate"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/proposal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/validation"
)

// proposalLoop keeps the admitted stop and revision history together.
// Each revision owns its own evidence and closes it before the next attempt.
type proposalLoop struct {
	*admittedStop
	state             *conflictstate.State
	conflicts         map[string]resolver.Conflict
	rebaseContext     string
	decisions         []resolver.ArbitrationDecision
	previous          []resolver.ProposalEvidence
	feedback          string
	feedbackFrom      string
	automatic         int
	pending           *editedProposal
	rejectedAdditions map[string]*git.Fingerprint
}

func (r *proposalLoop) run() (outcome error) {
	s := r.session
	if s.request.Interactive {
		if err := r.startReview(); err != nil {
			return err
		}
	}
	for revision := 1; ; revision++ {
		edited := r.pending
		r.pending = nil
		if e := s.ctx.Err(); e != nil {
			return e
		}
		if edited == nil && len(r.previous) > 0 {
			if e := r.state.Restore(s.ctx); e != nil {
				return failure.Wrap(failure.Cleanup, "Cannot reset proposal for revision: "+e.Error(), e)
			}
		}
		if edited == nil {
			r.automatic++
		}
		a, e := r.newAttempt()
		if e != nil {
			return e
		}
		record := a.Review
		record.FeedbackFrom = r.feedbackFrom
		reopen := s.journal.Reopener(a.Artifacts)
		defer func() {
			if cleanupUncertain(outcome) || s.ctx.Err() != nil {
				return
			}
			child, err := reopen()
			if err != nil {
				return
			}
			defer child.Close()
			s.compactProposal(child, r.stop, r.records, record, a.capture, outcome)
		}()

		action, err := r.runRevision(a, edited, revision)
		if err != nil {
			return err
		}
		if action == review.ProposalAccept {
			return nil
		}
	}
}

func (r *proposalLoop) startReview() error {
	s := r.session
	if s.interaction == nil {
		s.interaction = review.NewInteraction(s.request.UI, s.engine.In, s.engine.Err)
	}
	r.conflicts = make(map[string]resolver.Conflict, len(r.stop.Conflicts))
	if err := r.analyze(); err != nil {
		return err
	}
	for _, conflict := range r.stop.Conflicts {
		r.conflicts[conflict.Path] = conflict
	}
	if identity := r.identity; identity != nil {
		subject, _ := s.engine.Git.Text(s.ctx, "show", "-s", "--format=%s", "--no-notes", "--no-show-signature", identity.OID, "--")
		r.rebaseContext = review.RebaseContext(s.rebaseProgress(identity), identity.OID, string(s.journal.Redact([]byte(subject))))
	}
	return nil
}

func (r *proposalLoop) analyze() error {
	s := r.session
	verify := r.verify
	ask := func(ctx context.Context, origin string, attempt int, request resolver.ArbitrationRequest, verify func() error) (resolver.ArbitrationResponse, error) {
		answer, err := s.interactiveArbitration(ctx, r.stopID, origin, r.round, attempt, request, verify)
		if err == nil {
			r.decisions = append(r.decisions, resolver.ArbitrationDecision{
				Question: string(s.journal.Redact([]byte(request.Question))), ArbitrationResponse: answer,
			})
		}
		return answer, err
	}
	if analyzer, ok := s.resolver.(resolver.Analyzer); ok {
		verifyAnalysis := func() error {
			if err := verify(); err != nil {
				return err
			}
			current, err := s.baseline()
			if err != nil {
				return err
			}
			changes, err := r.state.Changed()
			if err != nil {
				return err
			}
			if len(changes) != 0 || !maps.EqualFunc(r.baseline, current, git.SameFingerprint) {
				return stopped("Worktree changed during conflict analysis")
			}
			return nil
		}
		guidance, err := s.guideResolution(analyzer, r.stop, r.stopID, r.round, r.identity, verifyAnalysis, func(attempt int, request resolver.ArbitrationRequest) error {
			_, err := ask(s.ctx, "analysis", attempt, request, verifyAnalysis)
			return err
		})
		if err != nil {
			return err
		}
		r.stop.Guidance = guidance
	}
	automaticArbitration := r.stop.Arbitrate
	r.stop.Arbitrate = func(ctx context.Context, request resolver.ArbitrationRequest, canContinue bool) (resolver.ArbitrationResponse, error) {
		if !canContinue {
			return automaticArbitration(ctx, request, false)
		}
		return ask(ctx, "resolution", s.journal.ReviewCount(), request, verify)
	}
	return nil
}

func (r *proposalLoop) candidates() ([]proposal.Candidate, error) {
	var extra []string
	if r.state != nil {
		var err error
		extra, err = r.state.Changed()
		if err != nil {
			return nil, err
		}
	}
	s := r.session
	return proposal.Candidates(s.ctx, s.engine.Git, r.stop.Conflicts, r.baseline, extra)
}

type revisionProposal struct {
	decision resolver.Decision
	selected []string
	files    []fileEvidence
	check    proposalCheck
	captured []review.ProposalFile
}

func (r *proposalLoop) resolve(a *proposalAttempt, edited *editedProposal) (resolver.Decision, error) {
	s := r.session
	record := a.Review
	var e error
	if e = s.journal.Save(); e != nil {
		return resolver.Decision{}, e
	}
	var decision resolver.Decision
	var resolveErr error

	if edited != nil {
		record.Origin, record.ParentReviewID, record.ParentArtifacts = "user_edit", edited.parentID, edited.parent
		record.EditedPath = string(s.journal.Redact([]byte(edited.path)))
	} else {
		current := r.stop
		current.ArbitrationDecisions = append([]resolver.ArbitrationDecision(nil), r.decisions...)
		if s.request.Interactive || len(r.previous) > 0 {
			current.Review = &resolver.Review{Round: a.Number, Feedback: r.feedback, Previous: append([]resolver.ProposalEvidence{}, r.previous...)}
		}
		decision, resolveErr = s.propose(a, current, len(r.previous)+1)
		if failure.IsKind(resolveErr, failure.Arbitration) || failure.IsKind(resolveErr, failure.ArbitrationProtocol) {
			return resolver.Decision{}, errors.Join(resolveErr, s.ctx.Err())
		}
	}
	if e = record.SaveDecision(decision); e != nil || cleanupUncertain(resolveErr) {
		return resolver.Decision{}, errors.Join(resolveErr, e)
	}
	if e = s.journal.Save(); e != nil {
		return resolver.Decision{}, errors.Join(e, resolveErr)
	}
	if s.ctx.Err() != nil || resolveErr != nil {
		// Capture even failed attempts where safe.
		selected, files, captureErr := r.collect()
		if captureErr == nil {
			_, captureErr = s.captureReview(a, selected, files)
		}
		if captureErr != nil {
			record.CaptureError = "Proposal capture unavailable"
		}
		if resolveErr == nil {
			resolveErr = s.ctx.Err()
		}
		return resolver.Decision{}, failure.Wrap(failure.Execution, "Resolver failed; worktree left in its current state", resolveErr)
	}
	return decision, nil
}

func (r *proposalLoop) prepare(a *proposalAttempt, edited *editedProposal) (revisionProposal, error) {
	s := r.session
	record := a.Review
	decision, e := r.resolve(a, edited)
	if e != nil {
		return revisionProposal{}, e
	}
	s.engine.Report.Detail(terminal.Validating)
	if edited == nil {
		if e = s.validateDecision(decision); e != nil {
			return revisionProposal{}, e
		}
	}
	if !s.request.Interactive && decision.Confidence < s.engine.Config.MinConfidence {
		record.Status = "low_confidence"
		return revisionProposal{}, stopped("Resolver confidence below threshold; worktree preserved")
	}
	if e = r.verify(); e != nil {
		return revisionProposal{}, e
	}
	selected, files, e := r.collect()
	if e != nil {
		return revisionProposal{}, e
	}
	if edited != nil {
		current, err := s.baseline()
		if err != nil {
			return revisionProposal{}, err
		}
		delete(current, edited.path)
		fingerprint, err := s.engine.Git.Fingerprint(edited.path)
		if err != nil {
			return revisionProposal{}, err
		}
		if !maps.EqualFunc(edited.expected, current, git.SameFingerprint) || !git.SameFingerprint(edited.fingerprint, fingerprint) {
			return revisionProposal{}, stopped("Worktree changed before the edited proposal could be reviewed")
		}
	}
	// Seal the original proposal before a user command can alter the worktree.
	captured, e := s.captureReview(a, selected, files)
	if e != nil {
		return revisionProposal{}, e
	}
	for i, file := range files {
		previous, found := r.rejectedAdditions[file.Path]
		inherited := found && git.SameFingerprint(previous, file.Fingerprint)
		if inherited {
			record.InheritedPaths = append(record.InheritedPaths, string(s.journal.Redact([]byte(file.Path))))
		}
		if s.request.Interactive {
			captured[i].Inherited = inherited
			_, captured[i].ConflictContext = r.conflicts[file.Path]
		}
	}
	record.Status, record.Paths = "proposed", selected
	var check proposalCheck
	if len(s.request.Validation) > 0 {
		check, e = s.checkProposal(a)
		if e != nil {
			return revisionProposal{}, e
		}
		if e = r.verify(); e != nil {
			return revisionProposal{}, journal.Attribute(e, "validation", "check_verification_failed", "validation")
		}
		after, err := r.candidates()
		if err != nil {
			return revisionProposal{}, journal.Attribute(err, "validation", "check_verification_failed", "validation")
		}
		if !slices.EqualFunc(files, after, func(before fileEvidence, after proposal.Candidate) bool {
			return before.Path == after.Path && git.SameFingerprint(before.Fingerprint, after.Fingerprint)
		}) {
			check.evidence.ProposalUnchanged = new(bool)
			record.Check(*check.evidence)
			err := stopped("Validation changed proposal files; use a check that preserves the proposal")
			return revisionProposal{}, journal.Attribute(err, "validation", "check_changed_proposal", "validation")
		}
	} else if e = s.journal.Save(); e != nil {
		return revisionProposal{}, e
	}
	return revisionProposal{decision: decision, selected: selected, files: files, check: check, captured: captured}, nil
}

// Restore only owns tracked paths. Never unlink new worktree files when a
// proposal is rejected. Identify unchanged additions at the next review.
func (r *proposalLoop) rememberAdditions(files []fileEvidence) {
	r.rejectedAdditions = make(map[string]*git.Fingerprint)
	for _, file := range files {
		_, existed := r.baseline[file.Path]
		if !existed && !r.state.RestoresFile(file.Path) && file.Fingerprint != nil {
			r.rejectedAdditions[file.Path] = file.Fingerprint
		}
	}
}

func (r *proposalLoop) runRevision(a *proposalAttempt, edited *editedProposal, revision int) (action review.ProposalDecision, err error) {
	s := r.session
	j, record := a.Artifacts, a.Review
	defer j.Close()
	defer r.finishAttempt(a, &err)
	p, err := r.prepare(a, edited)
	if err != nil {
		return "", err
	}
	decision := p.decision
	history := resolver.ProposalEvidence{Directory: j.Directory, Feedback: r.feedback, ValidationDiagnostic: p.check.diagnostic, Decision: &decision}
	if edited != nil {
		history.Decision = nil
	}
	retry := edited == nil && p.check.retryable() && r.automatic < s.engine.Config.ValidationAttempts
	diagnostic := validation.Diagnostic{Message: p.check.diagnostic}
	if retry {
		diagnostic.Instruction = string(j.Redact([]byte("Previous check failed. Correct the resolution:\n")))
	}
	if diagnostic.Message != "" {
		if err := record.SaveDiagnostic(diagnostic); err != nil {
			s.diagnosticWarning(p.check.evidence, "diagnostic")
			record.Check(*p.check.evidence)
		}
	}
	if retry {
		if err := verifyReviewEvidence(j, a.capture.hashes); err != nil {
			return "", failure.Wrap(failure.Audit, "Cannot verify proposal evidence before retry", err)
		}
		s.engine.Report.Warning(terminal.Revising)
		record.Decide("automatic_retry")
		if m := journal.ExecutionFrom(s.ctx); m != nil {
			m.Summary.Resolution.AutomaticRetries++
			m.Summary.Resolution.ValidationDrivenRevisions++
			m.Summary.Resolution.RejectedProposals++
		}
		r.feedback = diagnostic.Feedback()
		r.feedbackFrom = record.ID
		r.rememberAdditions(p.files)
		r.previous = append(r.previous, history)
		return review.ProposalRevise, s.journal.Save()
	}
	if !s.request.Interactive {
		if p.check.failure != nil {
			s.engine.Report.FailedCheck(s.engine.Err, s.validationCommand(), p.check.evidence)
			return "", p.check.failure
		}
		record.Decide("automatic_accept")
		if err := s.journal.Save(); err != nil {
			return "", err
		}
		return review.ProposalAccept, r.applyApproved(a, p.files)
	}
	action, user, err := r.present(a, p, edited, revision)
	if err != nil {
		return action, err
	}
	switch action {
	case review.ProposalEdit:
		record.Status = "superseded"
		return action, s.journal.Save()
	case review.ProposalAccept:
		return action, r.applyApproved(a, p.files)
	case review.ProposalRevise:
		if m := journal.ExecutionFrom(s.ctx); m != nil {
			m.Summary.Resolution.UserRequestedRevisions++
			m.Summary.Resolution.RejectedProposals++
		}
		r.automatic = 0
		r.feedback = string(s.journal.Redact([]byte(user)))
		history.UserFeedback = r.feedback
		r.feedbackFrom = record.ID
		r.rememberAdditions(p.files)
		r.previous = append(r.previous, history)
		return action, nil
	default:
		return action, stopped("Unexpected proposal action")
	}
}

func (r *proposalLoop) buildProposal(a *proposalAttempt, p revisionProposal, edited *editedProposal, revision int) review.Proposal {
	s := r.session
	j := a.Artifacts
	selected, decision := p.selected, p.decision
	check := p.check
	display := review.Display{Open: j.OpenEvidence, Git: s.engine.Git, Operation: s.request.Operation, Redact: s.journal.Redact, Timeout: s.engine.Config.TimeoutDuration()}
	proposal := review.Proposal{
		StageOnly: s.manual != nil,
		Files:     p.captured, Summary: string(j.Redact([]byte(decision.Rationale))),
		Heading:    review.ProposalHeading(s.result.ConflictSets, r.rebaseContext, revision, len(r.previous)+1),
		Model:      string(s.journal.Redact([]byte(s.engine.Config.Model))),
		Confidence: decision.Confidence, MinConfidence: s.engine.Config.MinConfidence, Check: check.evidence,
		Diagnostic: check.diagnostic, ValidationCommand: s.validationCommand(),
		Inspect: func(ctx context.Context, out io.Writer, index int) error {
			if err := verifyReviewEvidence(j, a.capture.hashes); err != nil {
				return failure.Wrap(failure.Audit, "Cannot verify proposal evidence", err)
			}
			return display.ShowDiff(ctx, out, index, p.captured)
		},
	}
	if check.evidence.Failed() {
		proposal.InspectCheck = func(ctx context.Context, out io.Writer) error {
			return display.ShowCheckLogs(ctx, out, proposal.ValidationCommand, check.evidence)
		}
	}
	proposal.InspectConflict = func(ctx context.Context, out io.Writer, index int) error {
		if index == -1 {
			return display.ShowConflictContext(ctx, out, r.stop.Conflicts)
		}
		return display.ShowConflictContext(ctx, out, []resolver.Conflict{r.conflicts[selected[index]]})
	}
	if edited != nil {
		proposal.UserEdited = true
		proposal.Confidence = edited.decision.Confidence
		proposal.Revision = revision
		proposal.EditedFile = slices.Index(selected, edited.path)
	}
	return proposal
}

func (r *proposalLoop) present(a *proposalAttempt, p revisionProposal, edited *editedProposal, revision int) (review.ProposalDecision, string, error) {
	s := r.session
	j, record := a.Artifacts, a.Review
	selected, files, decision := p.selected, p.files, p.decision
	before, e := s.baseline()
	if e != nil {
		return "", "", e
	}
	tracked, e := r.state.Changed()
	if e != nil {
		return "", "", e
	}
	reviewOut := s.engine.Err
	if reviewOut == nil {
		reviewOut = io.Discard
	}
	verifyProposal := func() error {
		if e := r.verify(); e != nil {
			return e
		}
		if e := s.checkFiles(files); e != nil {
			return e
		}
		after, e := s.baseline()
		if e != nil {
			return e
		}
		changes, e := r.state.Changed()
		if e != nil {
			return e
		}
		current, err := proposal.Candidates(s.ctx, s.engine.Git, r.stop.Conflicts, r.baseline, changes)
		if err != nil {
			return err
		}
		if !slices.EqualFunc(selected, current, func(path string, file proposal.Candidate) bool { return path == file.Path }) {
			return stopped("Proposal paths changed during review")
		}
		if !maps.EqualFunc(before, after, git.SameFingerprint) || !slices.Equal(tracked, changes) {
			return stopped("Worktree changed during review; review no longer applies")
		}
		if e := verifyReviewEvidence(j, a.capture.hashes); e != nil {
			return e
		}
		return nil
	}
	proposal := r.buildProposal(a, p, edited, revision)
	proposal.Edit = func(ctx context.Context, out io.Writer, fileIndex int) (bool, error) {
		file := files[fileIndex]
		fingerprint, err := s.editProposalFile(ctx, out, file, verifyProposal)
		if err != nil || fingerprint == nil {
			return false, err
		}
		expected := maps.Clone(before)
		delete(expected, file.Path)
		parentDecision := decision
		if edited != nil {
			parentDecision = edited.decision
		}
		r.pending = &editedProposal{parentID: record.ID, decision: parentDecision, path: file.Path, parent: a.Name, expected: expected, fingerprint: fingerprint}
		return true, nil
	}

	action, user, e := s.interaction.ReviewProposal(s.ctx, reviewOut, proposal)
	record.Decide(string(action))
	// Save filters the manifest. runRevision filters the resolver input separately.
	record.UserFeedback = &user
	if saveErr := s.journal.Save(); saveErr != nil {
		return action, "", errors.Join(e, saveErr)
	}
	if e != nil {
		if cleanupUncertain(e) || action == review.ProposalEdit {
			return action, "", e
		}
		if s.ctx.Err() != nil {
			return action, "", s.ctx.Err()
		}
		if errors.Is(e, io.EOF) {
			return action, "", stopped("Cannot read review input; proposal and Git operation preserved")
		}
		return action, "", e
	}
	if action == review.ProposalStop {
		return action, "", journal.Attribute(stopped("Resolution stopped by user"), "interruption", "user_quit", "review")
	}
	if action == review.ProposalEdit {
		if r.pending == nil {
			return action, "", stopped("Missing edited proposal")
		}
		return action, user, nil
	}
	if err := verifyProposal(); err != nil {
		return action, "", err
	}
	return action, user, nil
}
