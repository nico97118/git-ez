// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/nico97118/git-ez-go/internal/conflictstate"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/pager"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

// interactiveReview keeps the admitted stop and revision history together.
// Each revision owns its own evidence and closes it before the next attempt.
type interactiveReview struct {
	session       *session
	stop          resolver.Stop
	state         *conflictstate.State
	stages        git.Conflicts
	baseline      map[string]*git.Fingerprint
	records       map[string]map[string]any
	conflicts     map[string]resolver.Conflict
	branch        string
	identity      *position
	index         []byte
	rebaseContext string
	decisions     []resolver.ArbitrationDecision
	previous      []resolver.ProposalEvidence
	feedback      string
	automatic     int
	pending       *editedProposal
}

func (r *interactiveReview) verify() error {
	s := r.session
	if err := s.guard(r.stop.HeadOID, r.branch, r.index, r.identity); err != nil {
		return err
	}
	return r.state.VerifyControl(s.ctx)
}

func (r *interactiveReview) reviewConflicts(stopID string, round int) (outcome error) {
	s := r.session
	if s.interaction == nil {
		s.interaction = review.NewInteraction(s.request.UI, s.engine.In, s.engine.Err)
	}
	r.conflicts = make(map[string]resolver.Conflict, len(r.stop.Conflicts))
	if err := r.analyze(stopID, round); err != nil {
		return err
	}
	for _, conflict := range r.stop.Conflicts {
		r.conflicts[conflict.Path] = conflict
	}
	if identity := r.identity; identity != nil {
		subject, _ := s.engine.Git.Text(s.ctx, "show", "-s", "--format=%s", "--no-notes", "--no-show-signature", identity.OID, "--")
		if subject == "" {
			subject = fmt.Sprintf("%.7s", identity.OID)
		}
		r.rebaseContext = fmt.Sprintf("Rebase %s · %s", s.rebaseProgress(identity),
			review.SafeText(string(s.journal.Redact([]byte(subject)))))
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
		a, e := s.newAttempt(r.stop, stopID, round)
		if e != nil {
			return e
		}
		record := a.record
		record["feedback"] = r.feedback
		reopen := s.journal.Reopener(a.journal)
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

func (r *interactiveReview) analyze(stopID string, round int) error {
	s := r.session
	verify := r.verify
	ask := func(ctx context.Context, origin string, attempt int, request resolver.ArbitrationRequest, verify func() error) (resolver.ArbitrationResponse, error) {
		answer, err := s.interactiveArbitration(ctx, stopID, origin, round, attempt, request, verify)
		if err == nil {
			r.decisions = append(r.decisions, resolver.ArbitrationDecision{
				Question: string(s.journal.Redact([]byte(request.Question))), ArbitrationResponse: answer,
			})
		}
		return answer, err
	}
	if analyzer, ok := s.engine.Resolver.(resolver.Analyzer); ok {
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
			if len(changes) != 0 || !baselineEqual(r.baseline, current) {
				return stopped("Worktree changed during conflict analysis")
			}
			return nil
		}
		guidance, err := s.guideResolution(analyzer, r.stop, stopID, r.identity, verifyAnalysis, func(attempt int, request resolver.ArbitrationRequest) error {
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
		return ask(ctx, "resolution", len(s.journal.View["reviews"].([]any)), request, verify)
	}
	return nil
}

func (r *interactiveReview) collect() ([]string, []fileEvidence, error) {
	extra, err := r.state.Changed()
	if err != nil {
		return nil, nil, err
	}
	return r.session.proposalFiles(r.stop.Conflicts, r.baseline, extra)
}

type revisionProposal struct {
	decision resolver.Decision
	selected []string
	files    []fileEvidence
	check    proposalCheck
	captured *capturedReview
	hashes   map[string]reviewDigest
}

func (r *interactiveReview) resolve(a *proposalAttempt, edited *editedProposal) (resolver.Decision, error) {
	s := r.session
	j, record := a.journal, a.record
	var e error
	if e = s.journal.Save(); e != nil {
		return resolver.Decision{}, e
	}
	var decision resolver.Decision
	var resolveErr error
	if edited != nil {
		record["parent_review_id"] = edited.parentID
		record["origin"] = "user_edit"
		record["parent_artifacts"] = edited.parent
		record["edited_path"] = string(s.journal.Redact([]byte(edited.path)))
	} else {
		current := r.stop
		current.ArbitrationDecisions = append([]resolver.ArbitrationDecision(nil), r.decisions...)
		current.Review = &resolver.Review{Round: a.number, Feedback: r.feedback, Previous: append([]resolver.ProposalEvidence{}, r.previous...)}
		decision, resolveErr = s.propose(a, current, len(r.previous)+1)
		if failure.IsKind(resolveErr, failure.Arbitration) || failure.IsKind(resolveErr, failure.ArbitrationProtocol) {
			return resolver.Decision{}, errors.Join(resolveErr, s.ctx.Err())
		}
	}
	var decisionEvidence any = decision
	if edited == nil {
		record["origin"] = "model"
		record["resolution"] = decision
	} else {
		decisionEvidence = map[string]any{"origin": "user_edit", "parent_review_id": edited.parentID, "edited_path": record["edited_path"]}
	}
	if cleanupUncertain(resolveErr) {
		captureErr := j.JSON("decision.json", decisionEvidence)
		return resolver.Decision{}, errors.Join(resolveErr, captureErr)
	}
	if e = j.JSON("decision.json", decisionEvidence); e != nil {
		return resolver.Decision{}, errors.Join(e, resolveErr)
	}
	if e = s.journal.Save(); e != nil {
		return resolver.Decision{}, errors.Join(e, resolveErr)
	}
	if s.ctx.Err() != nil || resolveErr != nil {
		// Capture even failed attempts where safe.
		selected, files, captureErr := r.collect()
		if captureErr == nil {
			_, _, captureErr = s.captureReview(&a.capture, j, decision, selected, files)
		}
		if captureErr != nil {
			record["capture_error"] = "Proposal capture unavailable"
		}
		if resolveErr == nil {
			resolveErr = s.ctx.Err()
		}
		return resolver.Decision{}, failure.Wrap(failure.Execution, "Resolver failed; worktree left in its current state", resolveErr)
	}
	return decision, nil
}

func (r *interactiveReview) prepare(a *proposalAttempt, edited *editedProposal) (revisionProposal, error) {
	s := r.session
	j, record := a.journal, a.record
	decision, e := r.resolve(a, edited)
	if e != nil {
		return revisionProposal{}, e
	}
	s.engine.Report.Detail("git-ez: Validating proposal...")
	if edited == nil {
		if e = s.validateDecision(decision); e != nil {
			return revisionProposal{}, e
		}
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
		if !baselineEqual(edited.expected, current) || !git.SameFingerprint(edited.fingerprint, fingerprint) {
			return revisionProposal{}, stopped("Worktree changed before the edited proposal could be reviewed")
		}
	}
	check, err := s.checkProposal(j, record)
	if err != nil {
		return revisionProposal{}, err
	}
	if e = r.verify(); e != nil {
		return revisionProposal{}, e
	}
	if len(s.request.Validation) > 0 {
		_, after, err := r.collect()
		if err != nil {
			return revisionProposal{}, err
		}
		if !slices.EqualFunc(files, after, func(before, after fileEvidence) bool {
			return before.Path == after.Path && git.SameFingerprint(before.Fingerprint, after.Fingerprint)
		}) {
			record["validation"].(map[string]any)["proposal_unchanged"] = false
			return revisionProposal{}, stopped("Validation changed proposal files; review requires a check that preserves the proposal")
		}
	}
	captured, hashes, e := s.captureReview(&a.capture, j, decision, selected, files)
	if e != nil {
		return revisionProposal{}, e
	}
	record["paths"] = selected
	record["status"] = "proposed"
	if e = s.journal.Save(); e != nil {
		return revisionProposal{}, e
	}
	return revisionProposal{decision: decision, selected: selected, files: files, check: check, captured: captured, hashes: hashes}, nil
}

func (r *interactiveReview) runRevision(a *proposalAttempt, edited *editedProposal, revision int) (action review.ProposalDecision, err error) {
	s := r.session
	j, record := a.journal, a.record
	defer j.Close()
	defer s.finishAttempt(a, r.stages, r.baseline, &err)
	p, err := r.prepare(a, edited)
	if err != nil {
		return "", err
	}
	decision := p.decision
	history := resolver.ProposalEvidence{Directory: j.Directory, Feedback: r.feedback, ValidationDiagnostic: p.check.diagnostic, Decision: &decision}
	if edited != nil {
		history.Decision = nil
	}
	if edited == nil && p.check.failed && r.automatic < s.engine.Config.ValidationAttempts {
		s.engine.Report.DiagnosticStyle(termstyle.Warning, "git-ez: Check failed · Revising proposal")
		record["status"] = "check_failed"
		record["decided_at"] = time.Now().UTC()
		record["decision"] = "automatic_retry"
		if m := journal.ExecutionFrom(s.ctx); m != nil {
			m.Summary.Resolution.AutomaticRetries++
			m.Summary.Resolution.ValidationDrivenRevisions++
			m.Summary.Resolution.RejectedProposals++
		}
		r.feedback = "Previous check failed. Correct the resolution:\n" + p.check.diagnostic
		r.previous = append(r.previous, history)
		return review.ProposalRevise, s.journal.Save()
	}
	action, user, err := r.present(a, p, edited, revision)
	if err != nil {
		return action, err
	}
	switch action {
	case review.ProposalEdit:
		record["status"] = "superseded"
		return action, s.journal.Save()
	case review.ProposalAccept:
		return action, r.apply(a, p, edited)
	case review.ProposalRevise:
		if m := journal.ExecutionFrom(s.ctx); m != nil {
			m.Summary.Resolution.UserRequestedRevisions++
			m.Summary.Resolution.RejectedProposals++
		}
		r.automatic = 0
		r.feedback = string(s.journal.Redact([]byte(user)))
		history.UserFeedback = r.feedback
		r.previous = append(r.previous, history)
		return action, nil
	default:
		return action, stopped("Unexpected proposal action")
	}
}

func (r *interactiveReview) apply(a *proposalAttempt, p revisionProposal, edited *editedProposal) error {
	s := r.session
	record, records := a.record, r.records
	var e error
	if e = s.selectedConflicts(r.stop, p.files, records, record); e != nil {
		return e
	}
	record["application"] = "staging_failed"
	if e = s.stageProposal(p.selected, p.files, records); e != nil {
		return e
	}
	staged, err := s.engine.Git.Checked(s.ctx, "ls-files", "--stage", "-z")
	if err != nil {
		return err
	}
	if e = s.guard(r.stop.HeadOID, r.branch, staged.Stdout, r.identity); e != nil {
		return e
	}
	if e = r.state.VerifyControl(s.ctx); e != nil {
		return e
	}
	for _, item := range records {
		if edited == nil {
			item["resolution"] = p.decision
		}
		item["proposal"] = a.name
	}
	return s.markApplied(a, p.selected, records)
}

func (r *interactiveReview) buildProposal(a *proposalAttempt, p revisionProposal, edited *editedProposal, revision int, reviewOut io.Writer) review.Proposal {
	s := r.session
	j, record := a.journal, a.record
	selected, decision := p.selected, p.decision
	captured, hashes, check := p.captured, p.hashes, p.check
	color := termstyle.For(reviewOut)
	heading := fmt.Sprintf("Review proposed resolution · Conflict set %d", s.result.ConflictSets)
	if r.rebaseContext != "" {
		heading = fmt.Sprintf("%s · Revision %d\n%s", r.rebaseContext, revision, heading)
	} else if len(r.previous) > 0 {
		heading += fmt.Sprintf(" · Attempt %d", len(r.previous)+1)
	}
	proposal := review.Proposal{
		StageOnly: s.manual != nil,
		Files:     captured.files, Summary: captured.summary, Heading: heading,
		Model:      string(s.journal.Redact([]byte(s.engine.Config.Model))),
		Confidence: decision.Confidence, MinConfidence: s.engine.Config.MinConfidence, ValidationFailed: check.failed,
		Diagnostic: check.diagnostic, ValidationCommand: s.validationCommand(), Color: color,
		Inspect: func(ctx context.Context, out io.Writer, index int) error {
			if err := verifyReviewEvidence(j, hashes); err != nil {
				return failure.Wrap(failure.Audit, "Cannot verify proposal evidence", err)
			}
			return pager.DisplayRendered(ctx, s.engine.Git, out, func(dst io.Writer, diffColor termstyle.Color) error {
				return captured.diff(dst, diffColor, index)
			})
		},
	}
	if check.failed {
		validation := record["validation"].(map[string]any)
		proposal.ValidationStatus = check.status
		if code, ok := validation["returncode"].(int); ok && code >= 0 {
			proposal.ValidationExit = &code
		}
		stderr, _ := validation["stderr_preview"].(string)
		stdout, _ := validation["stdout_preview"].(string)
		proposal.ValidationPreview = strings.TrimSpace(strings.TrimSpace(stderr) + "\n" + strings.TrimSpace(stdout))
		if proposal.ValidationPreview == "" && proposal.ValidationExit == nil {
			// Keep the execution error visible when the check produced no output.
			proposal.ValidationPreview, _, _ = strings.Cut(check.diagnostic, "\n")
		}
		proposal.InspectCheck = func(ctx context.Context, out io.Writer) error {
			return s.showCheckLogs(ctx, out, j, proposal.ValidationCommand, validation)
		}
	}
	for fileIndex, path := range selected {
		if len(proposal.Files) == 0 {
			break
		}
		_, proposal.Files[fileIndex].ConflictContext = r.conflicts[path]
	}
	proposal.InspectConflict = func(ctx context.Context, out io.Writer, index int) error {
		if index == -1 {
			return s.showConflictContext(ctx, out, r.stop.Conflicts)
		}
		return s.showConflictContext(ctx, out, []resolver.Conflict{r.conflicts[selected[index]]})
	}
	if edited != nil {
		proposal.UserEdited = true
		proposal.Confidence = edited.decision.Confidence
		proposal.Revision = revision
		proposal.EditedFile = slices.Index(selected, edited.path)
	}
	return proposal
}

func (r *interactiveReview) present(a *proposalAttempt, p revisionProposal, edited *editedProposal, revision int) (review.ProposalDecision, string, error) {
	s := r.session
	j, record := a.journal, a.record
	selected, files, decision := p.selected, p.files, p.decision
	hashes := p.hashes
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
		currentPaths, _, err := s.proposalFiles(r.stop.Conflicts, r.baseline, changes)
		if err != nil {
			return err
		}
		if !slices.Equal(selected, currentPaths) {
			return stopped("Proposal paths changed during review")
		}
		if !baselineEqual(before, after) || !slices.Equal(tracked, changes) {
			return stopped("Worktree changed during review; review no longer applies")
		}
		if e := verifyReviewEvidence(j, hashes); e != nil {
			return e
		}
		return nil
	}
	proposal := r.buildProposal(a, p, edited, revision, reviewOut)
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
		r.pending = &editedProposal{parentID: record["id"].(string), decision: parentDecision, path: file.Path, parent: a.name, expected: expected, fingerprint: fingerprint}
		return true, nil
	}

	action, user, e := s.interaction.ReviewProposal(s.ctx, reviewOut, proposal)
	record["decided_at"] = time.Now().UTC()
	record["decision"] = string(action)
	record["user_feedback"] = string(s.journal.Redact([]byte(user)))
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
