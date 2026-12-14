// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/conflictstate"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/pager"
	"github.com/nico97118/git-ez-go/internal/process"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func (s *session) proposalFiles(conflicts []resolver.Conflict, baseline map[string]*git.Fingerprint, extra []string) ([]string, []fileEvidence, error) {
	changed, e := s.engine.Git.ProposalPaths(s.ctx)
	if e != nil {
		return nil, nil, e
	}
	all := append(changed, extra...)
	markerSizes := make(map[string]int, len(conflicts))
	for _, conflict := range conflicts {
		all = append(all, conflict.Path)
		markerSizes[conflict.Path] = conflict.MarkerSize
	}
	for name := range baseline {
		all = append(all, name)
	}
	selected := []string{}
	files := []fileEvidence{}
	forced := map[string]bool{}
	for _, name := range extra {
		forced[name] = true
	}
	for _, name := range unique(all) {
		old, was := baseline[name]
		now, e := s.engine.Git.Fingerprint(name)
		markerSize, conflict := markerSizes[name]
		if !conflict && !forced[name] && was && e == nil && git.SameFingerprint(old, now) {
			continue
		}
		if e != nil {
			return nil, nil, e
		}
		// A clean tracked path is absent from the baseline. If Git now
		// reports it as missing, its deletion is part of the proposal.
		path, e := s.engine.Git.SafePath(name)
		if e != nil {
			return nil, nil, e
		}
		raw, e := journal.Read(path, int64(s.engine.Config.MaxFileBytes))
		var content *string
		if !os.IsNotExist(e) {
			if e != nil {
				return nil, nil, e
			}
			if now == nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != now.Hash {
				return nil, nil, stopped("Proposed contents changed during evidence capture: " + name)
			}
			if !utf8.Valid(raw) || bytes.ContainsRune(raw, 0) || git.HasConflictMarkers(raw, markerSize) {
				return nil, nil, stopped("Non-text content, conflict markers or oversized proposal: " + name)
			}
			text := string(raw)
			content = &text
		} else if now != nil {
			return nil, nil, stopped("Proposed file disappeared during evidence capture: " + name)
		}
		selected = append(selected, name)
		files = append(files, fileEvidence{name, content, now})
	}
	return selected, files, nil
}
func (s *session) checkFiles(files []fileEvidence) error {
	for _, f := range files {
		now, e := s.engine.Git.Fingerprint(f.Path)
		if e != nil {
			return e
		}
		if !git.SameFingerprint(now, f.Fingerprint) {
			return stopped("Proposed contents changed before or during staging")
		}
	}
	return nil
}

type reviewDigest struct {
	Hash  [32]byte
	Bytes int64
}

type capturedReview struct {
	diff    func(io.Writer, termstyle.Color, int) error
	files   []review.ProposalFile
	summary string
}

func (s *session) captureReview(capture *proposalCapture, j *journal.Journal, decision resolver.Decision, selected []string, files []fileEvidence) (*capturedReview, map[string]reviewDigest, error) {
	if e := s.proposalDiff(j, "worktree.diff", selected); e != nil {
		return nil, nil, e
	}
	names := []string{"worktree.diff", "files.json", "decision.json"}
	manifests := []map[string]any{}
	type retainedFile struct{ path, artifact, diff string }
	var retained []retainedFile
	individualDiffs := len(files) > 1 && review.RichAvailable(s.request.UI, s.engine.In, s.engine.Err)
	changes := make(map[string]*review.LineChanges)
	captured := &capturedReview{summary: string(j.Redact([]byte(decision.Rationale)))}
	if s.request.Interactive {
		args := append([]string{"diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--numstat", "-z", "HEAD", "--"}, selected...)
		result, err := s.engine.Git.Checked(s.ctx, args...)
		if err != nil {
			return nil, nil, err
		}
		paths, err := git.Paths(result.Stdout)
		if err != nil {
			return nil, nil, err
		}
		for _, record := range paths {
			fields := strings.SplitN(record, "\t", 3)
			if len(fields) != 3 {
				return nil, nil, stopped("Cannot read proposal diff statistics")
			}
			added, addErr := strconv.ParseUint(fields[0], 10, 64)
			removed, removeErr := strconv.ParseUint(fields[1], 10, 64)
			changes[fields[2]] = nil
			if addErr == nil && removeErr == nil {
				changes[fields[2]] = &review.LineChanges{Added: added, Deleted: removed}
			}
		}
	}
	for i, f := range files {
		record := map[string]any{"path": f.Path, "fingerprint": f.Fingerprint, "state": "deleted"}
		manifests = append(manifests, record)
		artifact := ""
		if f.Content != nil {
			name := fmt.Sprintf("file-%04d.txt", i+1)
			artifact = name
			if e := j.Write(name, []byte(*f.Content)); e != nil {
				return nil, nil, e
			}
			record["state"] = "file"
			record["artifact"] = name
			record["truncated"] = false
			record["size"] = len(*f.Content)
			record["recorded_bytes"] = len(j.Redact([]byte(*f.Content)))
			record["redacted"] = string(j.Redact([]byte(*f.Content))) != *f.Content
			names = append(names, name)
		}
		if s.request.Interactive {
			stat, visible := changes[f.Path]
			path := string(j.Redact([]byte(f.Path)))
			file := retainedFile{path: path, artifact: artifact}
			if visible {
				file.diff = "worktree.diff"
				if individualDiffs {
					file.diff = fmt.Sprintf("file-%04d.diff", i+1)
					if err := s.proposalDiff(j, file.diff, []string{f.Path}); err != nil {
						return nil, nil, err
					}
					names = append(names, file.diff)
				}
			}
			retained = append(retained, file)
			captured.files = append(captured.files, review.ProposalFile{Path: path, Changes: stat, Editable: f.Content != nil})
		}
	}
	if e := j.JSON("files.json", manifests); e != nil {
		return nil, nil, e
	}

	hashes := map[string]reviewDigest{}
	for _, name := range names {
		hash, size, e := j.Digest(name)
		if e != nil {
			return nil, nil, e
		}
		hashes[name] = reviewDigest{Hash: hash, Bytes: size}
	}
	captured.diff = func(out io.Writer, color termstyle.Color, index int) error {
		diff := "worktree.diff"
		shown := retained
		if index >= 0 {
			shown = retained[index : index+1]
			diff = shown[0].diff
		}
		if diff != "" {
			heading := "Proposed diff:"
			if index >= 0 {
				heading += " " + review.SafeText(shown[0].path)
			}
			if _, err := fmt.Fprintln(out, "\n"+color.Text(termstyle.Heading, heading)); err != nil {
				return err
			}
			source, err := j.OpenEvidence(diff)
			if err != nil {
				return err
			}
			if err = errors.Join(review.WriteDiff(out, source, color), source.Close()); err != nil {
				return err
			}
		}
		for _, file := range shown {
			if file.diff != "" {
				continue
			}
			path := review.SafeText(file.path)
			if file.artifact == "" {
				if _, err := fmt.Fprintln(out, "\n"+color.Text(termstyle.Heading, "Proposed deletion:")+" "+path); err != nil {
					return err
				}
				continue
			}
			if _, err := fmt.Fprintln(out, "\n"+color.Text(termstyle.Heading, "Proposed file contents:")+" "+path); err != nil {
				return err
			}
			source, err := j.OpenEvidence(file.artifact)
			if err != nil {
				return err
			}
			if err = errors.Join(review.WriteSafe(out, source), source.Close()); err != nil {
				return err
			}
			if _, err = fmt.Fprintln(out); err != nil {
				return err
			}
		}
		return nil
	}

	*capture = proposalCapture{manifests, hashes}
	return captured, hashes, nil
}

func verifyReviewEvidence(j *journal.Journal, hashes map[string]reviewDigest) error {
	for name, old := range hashes {
		hash, size, e := j.Digest(name)
		if e != nil {
			return e
		}
		if size != old.Bytes || hash != old.Hash {
			return stopped("Proposal evidence changed during review")
		}
	}
	return j.Check()
}
func baselineEqual(a, b map[string]*git.Fingerprint) bool {
	if len(a) != len(b) {
		return false
	}
	for n, v := range a {
		other, ok := b[n]
		if !ok || !git.SameFingerprint(v, other) {
			return false
		}
	}
	return true
}

func (s *session) reviewConflicts(stop resolver.Stop, stages git.Conflicts, round int, baseline map[string]*git.Fingerprint, records map[string]map[string]any, state *conflictstate.State, head, branch string, index []byte, identity *position) (outcome error) {
	if s.engine.Resolver == nil {
		return stopped("No resolver is configured")
	}
	if s.interaction == nil {
		s.interaction = review.NewInteraction(s.request.UI, s.engine.In, s.engine.Err)
	}
	verify := func() error {
		if err := s.guard(head, branch, index, identity); err != nil {
			return err
		}
		return state.VerifyControl(s.ctx)
	}
	stopID, _ := records[stop.Conflicts[0].Path]["stop_id"].(string)
	var decisions []resolver.ArbitrationDecision
	ask := func(ctx context.Context, origin string, attempt int, request resolver.ArbitrationRequest, verify func() error) (resolver.ArbitrationResponse, error) {
		answer, err := s.interactiveArbitration(ctx, stopID, origin, round, attempt, request, verify)
		if err == nil {
			decisions = append(decisions, resolver.ArbitrationDecision{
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
			changes, err := state.Changed()
			if err != nil {
				return err
			}
			if len(changes) != 0 || !baselineEqual(baseline, current) {
				return stopped("Worktree changed during conflict analysis")
			}
			return nil
		}
		guidance, err := s.guideResolution(analyzer, stop, stopID, identity, verifyAnalysis, func(attempt int, request resolver.ArbitrationRequest) error {
			_, err := ask(s.ctx, "analysis", attempt, request, verifyAnalysis)
			return err
		})
		if err != nil {
			return err
		}
		stop.Guidance = guidance
	}
	automaticArbitration := stop.Arbitrate
	stop.Arbitrate = func(ctx context.Context, request resolver.ArbitrationRequest, canContinue bool) (resolver.ArbitrationResponse, error) {
		if !canContinue {
			return automaticArbitration(ctx, request, false)
		}
		return ask(ctx, "resolution", len(s.journal.View["reviews"].([]any)), request, verify)
	}
	conflicts := make(map[string]resolver.Conflict, len(stop.Conflicts))
	for _, conflict := range stop.Conflicts {
		conflicts[conflict.Path] = conflict
	}
	rebaseContext := ""
	if s.request.Interactive && identity != nil {
		subject, _ := s.engine.Git.Text(s.ctx, "show", "-s", "--format=%s", "--no-notes", "--no-show-signature", identity.OID, "--")
		if subject == "" {
			subject = fmt.Sprintf("%.7s", identity.OID)
		}
		rebaseContext = fmt.Sprintf("Rebase %s · %s", s.rebaseProgress(identity),
			review.SafeText(string(s.journal.Redact([]byte(subject)))))
	}
	feedback := ""
	previous := []resolver.ProposalEvidence{}
	automatic := 0
	var pending *editedProposal
	for revision := 1; ; revision++ {
		edited := pending
		pending = nil
		if e := s.ctx.Err(); e != nil {
			return e
		}
		if edited == nil && len(previous) > 0 {
			if e := state.Restore(s.ctx); e != nil {
				return failure.Wrap(failure.Cleanup, "Cannot reset proposal for revision: "+e.Error(), e)
			}
		}
		if edited == nil {
			automatic++
		}
		number := len(s.journal.View["reviews"].([]any)) + 1
		name := fmt.Sprintf("proposal-%04d", number)
		j, e := s.journal.Child(name)
		if e != nil {
			return e
		}
		// A revision may read any previous proposal. Keep full captures until
		// the stop ends, without holding one descriptor per revision.
		record := map[string]any{"id": journal.ID(), "round": round, "attempt": number, "status": "running", "started_at": time.Now().UTC(), "application": "not_staged", "artifacts": name, "feedback": feedback}
		var capture proposalCapture
		if s.logs != nil {
			s.logs.Track(name)
		}
		reopen := s.journal.Reopener(j)
		defer func() {
			if cleanupUncertain(outcome) || s.ctx.Err() != nil {
				return
			}
			child, err := reopen()
			if err != nil {
				return
			}
			defer child.Close()
			s.compactProposal(child, stop, records, record, capture, outcome)
		}()

		err := func() (attemptErr error) {
			defer j.Close()

			ids := []string{}
			stopID := ""
			for _, c := range stop.Conflicts {
				item := records[c.Path]
				ids = append(ids, item["id"].(string))
				stopID, _ = item["stop_id"].(string)
			}
			record["diff_base_oid"] = head
			record["conflict_ids"] = ids
			record["stop_id"] = stopID
			s.journal.View["reviews"] = appendRecord(s.journal.View["reviews"], record)

			defer func() {
				if attemptErr != nil {
					record["status"] = "failed"
					if failure.IsKind(attemptErr, failure.Arbitration) {
						record["status"] = "arbitration_required"
					}
					if !cleanupUncertain(attemptErr) {
						if captureErr := s.captureFailedAttempt(&capture, j, stages, baseline); captureErr != nil {
							record["capture_error"] = "Failed proposal capture unavailable"
							attemptErr = errors.Join(attemptErr, captureErr)
						}
					}
					if s.ctx.Err() != nil {
						record["status"] = "interrupted"
					}
					record["error"] = string(s.journal.Redact([]byte(attemptErr.Error())))
					attemptErr = errors.Join(attemptErr, s.journal.Save())
				}
			}()
			if e = s.journal.Save(); e != nil {
				return e
			}
			var decision resolver.Decision
			var resolveErr error
			if edited != nil {
				record["parent_review_id"] = edited.parentID
				record["origin"] = "user_edit"
				record["parent_artifacts"] = edited.parent
				record["edited_path"] = string(s.journal.Redact([]byte(edited.path)))
			} else {
				current := stop
				current.ArbitrationDecisions = append([]resolver.ArbitrationDecision(nil), decisions...)
				current.Review = &resolver.Review{Round: number, Feedback: feedback, Previous: append([]resolver.ProposalEvidence{}, previous...)}
				retain := stop.Retain
				current.Retain = func(ev resolver.Evidence) error {
					if err := retain(ev); err != nil {
						return err
					}
					sessions := s.journal.View["sessions"].([]any)
					last := sessionEvidence(sessions, s.journal.Directory, ev.Directory)
					if last == nil {
						return stopped("Missing saved session")
					}
					last["phase"] = "resolution"
					last["review_id"] = record["id"]
					last["attempt"] = number
					last["stop_id"] = stopID
					record["session"] = last["artifacts"]
					return s.journal.Save()
				}
				s.result.ResolverCalls++
				if m := journal.ExecutionFrom(s.ctx); m != nil {
					m.Summary.Resolution.Attempts++
					if len(previous) == 0 {
						m.Summary.Resolution.InitialAttempts++
					}
				}
				decision, resolveErr = s.resolveAttempt(current, len(previous)+1)
				if failure.IsKind(resolveErr, failure.Arbitration) || failure.IsKind(resolveErr, failure.ArbitrationProtocol) {
					return errors.Join(resolveErr, s.ctx.Err())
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
				return errors.Join(resolveErr, captureErr)
			}
			if e = j.JSON("decision.json", decisionEvidence); e != nil {
				return e
			}
			if e = s.journal.Save(); e != nil {
				return e
			}
			collect := func() ([]string, []fileEvidence, error) {
				extra, err := state.Changed()
				if err != nil {
					return nil, nil, err
				}
				return s.proposalFiles(stop.Conflicts, baseline, extra)
			}
			if s.ctx.Err() != nil || resolveErr != nil {
				// Capture even failed attempts where safe.
				selected, files, captureErr := collect()
				if captureErr == nil {
					_, _, captureErr = s.captureReview(&capture, j, decision, selected, files)
				}
				if captureErr != nil {
					record["capture_error"] = "Proposal capture unavailable"
				}
				if resolveErr == nil {
					resolveErr = s.ctx.Err()
				}
				return failure.Wrap(failure.Execution, "Resolver failed; worktree left in its current state", resolveErr)
			}
			s.engine.Report.Detail("git-ez: Validating proposal...")
			if edited == nil {
				if e = s.validateDecision(decision); e != nil {
					return e
				}
			}
			if e = s.guard(head, branch, index, identity); e != nil {
				return e
			}
			if e = state.VerifyControl(s.ctx); e != nil {
				return e
			}
			selected, files, e := collect()
			if e != nil {
				return e
			}
			if edited != nil {
				current, err := s.baseline()
				if err != nil {
					return err
				}
				delete(current, edited.path)
				fingerprint, err := s.engine.Git.Fingerprint(edited.path)
				if err != nil {
					return err
				}
				if !baselineEqual(edited.expected, current) || !git.SameFingerprint(edited.fingerprint, fingerprint) {
					return stopped("Worktree changed before the edited proposal could be reviewed")
				}
			}
			failed := false
			diagnostic := ""
			if len(s.request.Validation) > 0 {
				validationErr := s.validate(true)
				record["validation"] = maps.Clone(s.journal.View["validation"].(map[string]any))
				if cleanupUncertain(validationErr) {
					return validationErr
				}
				if s.ctx.Err() != nil {
					return s.ctx.Err()
				}
				if validationErr != nil {
					// Publication errors cannot be treated as an ordinary check failure.
					if failure.IsKind(validationErr, failure.Audit) {
						return validationErr
					}
					failed = true
					diagnostic = validationErr.Error()
					for _, stream := range []string{"stdout", "stderr"} {
						var raw []byte
						var err error
						if s.journal.View["validation"].(map[string]any)[stream+"_available"] == true {
							raw, err = s.journal.Window("validation."+stream, 0, int64(s.engine.Config.ToolOutputBytes))
						} else {
							err = fmt.Errorf("Current validation diagnostic unavailable")
						}
						if err != nil {
							preview, _ := s.journal.View["validation"].(map[string]any)[stream+"_preview"].(string)
							diagnostic += "\nValidation output incomplete.\n" + preview
						} else {
							diagnostic += "\n" + string(raw)
							if info, err := os.Stat(filepath.Join(s.journal.Directory, "validation."+stream)); err == nil && info.Size() > int64(len(raw)) {
								diagnostic += "\n[Validation diagnostic truncated]"
							}
						}
					}
					diagnostic = string(s.journal.Redact([]byte(diagnostic)))
				}
				// Per-attempt streams remain distinct even when the next validation runs.
				for _, stream := range []string{"stdout", "stderr"} {
					if s.journal.View["validation"].(map[string]any)[stream+"_available"] != true {
						continue
					}
					if e = s.journal.CopyTo(j, "validation."+stream); e != nil {
						v := record["validation"].(map[string]any)
						v[stream+"_available"] = false
						s.diagnosticWarning(v, stream)
					}
				}
				record["validation_diagnostic"] = diagnostic
			}
			if e = s.guard(head, branch, index, identity); e != nil {
				return e
			}
			if e = state.VerifyControl(s.ctx); e != nil {
				return e
			}
			if len(s.request.Validation) > 0 {
				_, after, err := collect()
				if err != nil {
					return err
				}
				if !slices.EqualFunc(files, after, func(before, after fileEvidence) bool {
					return before.Path == after.Path && git.SameFingerprint(before.Fingerprint, after.Fingerprint)
				}) {
					record["validation"].(map[string]any)["proposal_unchanged"] = false
					return stopped("Validation changed proposal files; review requires a check that preserves the proposal")
				}
			}
			captured, hashes, e := s.captureReview(&capture, j, decision, selected, files)
			if e != nil {
				return e
			}
			record["paths"] = selected
			record["status"] = "proposed"
			if e = s.journal.Save(); e != nil {
				return e
			}
			history := resolver.ProposalEvidence{Directory: j.Directory, Feedback: feedback, ValidationDiagnostic: diagnostic, Decision: &decision}
			if edited != nil {
				history.Decision = nil
			}
			if edited == nil && failed && automatic < s.engine.Config.ValidationAttempts {
				s.engine.Report.DiagnosticStyle(termstyle.Warning, "git-ez: Check failed · Revising proposal")
				record["status"] = "check_failed"
				record["decided_at"] = time.Now().UTC()
				record["decision"] = "automatic_retry"
				if m := journal.ExecutionFrom(s.ctx); m != nil {
					m.Summary.Resolution.AutomaticRetries++
					m.Summary.Resolution.ValidationDrivenRevisions++
					m.Summary.Resolution.RejectedProposals++
				}
				feedback = "Previous check failed. Correct the resolution:\n" + diagnostic
				previous = append(previous, history)
				return s.journal.Save()
			}
			before, e := s.baseline()
			if e != nil {
				return e
			}
			tracked, e := state.Changed()
			if e != nil {
				return e
			}
			reviewOut := s.engine.Err
			if reviewOut == nil {
				reviewOut = io.Discard
			}
			color := termstyle.For(reviewOut)
			heading := fmt.Sprintf("Review proposed resolution · Conflict set %d", s.result.ConflictSets)
			if rebaseContext != "" {
				heading = fmt.Sprintf("%s · Revision %d\n%s", rebaseContext, revision, heading)
			} else if len(previous) > 0 {
				heading += fmt.Sprintf(" · Attempt %d", len(previous)+1)
			}
			verifyProposal := func() error {
				if e := verify(); e != nil {
					return e
				}
				if e := s.checkFiles(files); e != nil {
					return e
				}
				after, e := s.baseline()
				if e != nil {
					return e
				}
				changes, e := state.Changed()
				if e != nil {
					return e
				}
				currentPaths, _, err := s.proposalFiles(stop.Conflicts, baseline, changes)
				if err != nil {
					return err
				}
				if strings.Join(selected, "\x00") != strings.Join(currentPaths, "\x00") {
					return stopped("Proposal paths changed during review")
				}
				if !baselineEqual(before, after) || strings.Join(tracked, "\x00") != strings.Join(changes, "\x00") {
					return stopped("Worktree changed during review; review no longer applies")
				}
				if e := verifyReviewEvidence(j, hashes); e != nil {
					return e
				}
				return nil
			}
			proposal := review.Proposal{
				StageOnly: s.manual != nil,
				Files:     captured.files, Summary: captured.summary, Heading: heading,
				Model:      string(s.journal.Redact([]byte(s.engine.Config.Model))),
				Confidence: decision.Confidence, MinConfidence: s.engine.Config.MinConfidence, ValidationFailed: failed,
				Diagnostic: diagnostic, ValidationCommand: s.validationCommand(), Color: color,
				Inspect: func(ctx context.Context, out io.Writer, index int) error {
					if err := verifyReviewEvidence(j, hashes); err != nil {
						return failure.Wrap(failure.Audit, "Cannot verify proposal evidence", err)
					}
					return pager.DisplayRendered(ctx, s.engine.Git, out, func(dst io.Writer, diffColor termstyle.Color) error {
						return captured.diff(dst, diffColor, index)
					})
				},
			}
			if failed {
				validation := record["validation"].(map[string]any)
				proposal.ValidationStatus = s.result.FinalValidation
				if code, ok := validation["returncode"].(int); ok && code >= 0 {
					proposal.ValidationExit = &code
				}
				stderr, _ := validation["stderr_preview"].(string)
				stdout, _ := validation["stdout_preview"].(string)
				proposal.ValidationPreview = strings.TrimSpace(strings.TrimSpace(stderr) + "\n" + strings.TrimSpace(stdout))
				if proposal.ValidationPreview == "" && proposal.ValidationExit == nil {
					// Keep the execution error visible when the check produced no output.
					proposal.ValidationPreview, _, _ = strings.Cut(diagnostic, "\n")
				}
				proposal.InspectCheck = func(ctx context.Context, out io.Writer) error {
					return s.showCheckLogs(ctx, out, j, proposal.ValidationCommand, validation)
				}
			}
			for fileIndex, path := range selected {
				if len(proposal.Files) == 0 {
					break
				}
				_, proposal.Files[fileIndex].ConflictContext = conflicts[path]
			}
			proposal.InspectConflict = func(ctx context.Context, out io.Writer, index int) error {
				if index == -1 {
					return s.showConflictContext(ctx, out, stop.Conflicts)
				}
				return s.showConflictContext(ctx, out, []resolver.Conflict{conflicts[selected[index]]})
			}
			if edited != nil {
				proposal.UserEdited = true
				proposal.Confidence = edited.decision.Confidence
				proposal.Revision = revision
				proposal.EditedFile = slices.Index(selected, edited.path)
			}
			proposal.Edit = func(ctx context.Context, out io.Writer, fileIndex int) (bool, error) {
				file := files[fileIndex]
				markerSize := conflicts[file.Path].MarkerSize
				fingerprint, err := s.editProposalFile(ctx, out, file, markerSize, verifyProposal)
				if err != nil || fingerprint == nil {
					return false, err
				}
				expected := maps.Clone(before)
				delete(expected, file.Path)
				parentDecision := decision
				if edited != nil {
					parentDecision = edited.decision
				}
				pending = &editedProposal{parentID: record["id"].(string), decision: parentDecision, path: file.Path, parent: name, expected: expected, fingerprint: fingerprint}
				return true, nil
			}

			action, user, e := s.interaction.ReviewProposal(s.ctx, reviewOut, proposal)
			record["decided_at"] = time.Now().UTC()
			record["decision"] = string(action)
			record["user_feedback"] = string(s.journal.Redact([]byte(user)))
			if saveErr := s.journal.Save(); saveErr != nil {
				return errors.Join(e, saveErr)
			}
			if e != nil {
				if cleanupUncertain(e) || action == review.ProposalEdit {
					return e
				}
				if s.ctx.Err() != nil {
					return s.ctx.Err()
				}
				if errors.Is(e, io.EOF) {
					return stopped("Cannot read review input; proposal and Git operation preserved")
				}
				return e
			}
			if action == review.ProposalStop {
				return journal.Attribute(stopped("Resolution stopped by user"), "interruption", "user_quit", "review")
			}
			if action == review.ProposalEdit && pending != nil {
				record["status"] = "superseded"
				return s.journal.Save()
			}
			if err := verifyProposal(); err != nil {
				return err
			}
			if action == review.ProposalAccept {
				if e = s.selectedConflicts(stop, files, records, record); e != nil {
					return e
				}
				record["application"] = "staging_failed"
				if e = s.stageProposal(selected, files, records); e != nil {
					return e
				}
				staged, err := s.engine.Git.Checked(s.ctx, "ls-files", "--stage", "-z")
				if err != nil {
					return err
				}
				if e = s.guard(head, branch, staged.Stdout, identity); e != nil {
					return e
				}
				if e = state.VerifyControl(s.ctx); e != nil {
					return e
				}
				if m := journal.ExecutionFrom(s.ctx); m != nil {
					m.Summary.Resolution.AcceptedProposals++
				}
				record["status"] = "applied"
				record["staged_at"] = time.Now().UTC()
				record["application"] = "staged"
				for _, item := range records {
					item["status"] = "applied"
					item["application"] = "staged"
					if edited == nil {
						item["resolution"] = decision
					}
					item["proposal"] = name
				}
				if e = s.journal.Save(); e != nil {
					return e
				}
				feedback = ""
				return nil
			}
			if m := journal.ExecutionFrom(s.ctx); m != nil {
				m.Summary.Resolution.UserRequestedRevisions++
				m.Summary.Resolution.RejectedProposals++
			}
			automatic = 0
			feedback = string(s.journal.Redact([]byte(user)))
			history.UserFeedback = feedback
			previous = append(previous, history)
			return nil
		}()
		if err != nil {
			return err
		}
		last := s.journal.View["reviews"].([]any)
		if last[len(last)-1].(map[string]any)["application"] == "staged" {
			return nil
		}
	}
}

// captureFailedAttempt preserves safe, bounded current evidence without treating
// invalid content or an incomplete resolver decision as an approvable proposal.
func (s *session) captureFailedAttempt(capture *proposalCapture, j *journal.Journal, stages git.Conflicts, baseline map[string]*git.Fingerprint) error {
	copy := *s
	diagnosticCtx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), min(s.engine.Config.TimeoutDuration(), 5*time.Second))
	defer cancel()
	copy.ctx = diagnosticCtx
	s = &copy

	if _, e := os.Lstat(filepath.Join(j.Directory, "files.json")); e == nil {
		return nil
	}
	names := []string{}
	for name := range stages {
		names = append(names, name)
	}
	for name := range baseline {
		names = append(names, name)
	}
	if changed, e := s.engine.Git.ProposalPaths(s.ctx); e == nil {
		names = append(names, changed...)
	}
	records := []map[string]any{}
	for i, name := range unique(names) {
		if _, conflict := stages[name]; !conflict {
			if before, ok := baseline[name]; ok {
				after, err := s.engine.Git.Fingerprint(name)
				if err == nil && git.SameFingerprint(before, after) {
					continue
				}
			}
		}
		record := map[string]any{"path": name}
		records = append(records, record)
		path, e := s.engine.Git.SafePath(name)
		if e != nil {
			record["capture_error"] = "Unsafe file path"
			continue
		}
		raw, e := journal.Read(path, int64(s.engine.Config.MaxFileBytes))
		if os.IsNotExist(e) {
			record["state"] = "deleted"
			continue
		}
		if e != nil {
			record["capture_error"] = "Incomplete or unsupported capture"
			record["truncated"] = true
			continue
		}
		artifact := fmt.Sprintf("file-%04d.txt", i+1)
		if e = j.Write(artifact, raw); e != nil {
			return e
		}
		record["state"] = "file"
		record["artifact"] = artifact
		record["size"] = len(raw)
		record["redacted"] = !bytes.Equal(raw, j.Redact(raw))
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			record["fingerprint"] = git.Fingerprint{Mode: info.Mode(), Hash: fmt.Sprintf("%x", sha256.Sum256(raw))}
		} else {
			record["capture_error"] = "File metadata unavailable"
		}
		record["truncated"] = false
	}
	if _, e := os.Lstat(filepath.Join(j.Directory, "worktree.diff")); os.IsNotExist(e) {
		diffErr := s.proposalDiff(j, "worktree.diff", unique(names))
		if cleanupUncertain(diffErr) {
			return diffErr
		}
	}
	if err := j.JSON("files.json", records); err != nil {
		return err
	}
	hashes := map[string]reviewDigest{}
	artifacts := []string{"files.json", "worktree.diff"}
	for _, f := range records {
		if name, ok := f["artifact"].(string); ok {
			artifacts = append(artifacts, name)
		}
	}
	for _, name := range artifacts {
		hash, n, err := j.Digest(name)
		if err != nil {
			return nil
		}
		hashes[name] = reviewDigest{Hash: hash, Bytes: n}
	}
	*capture = proposalCapture{records, hashes}
	return nil
}

// proposalDiff streams complete mandatory proposal evidence, independently of
// model context capacity. IO/resource failures prevent approval.
func (s *session) proposalDiff(j *journal.Journal, name string, paths []string) error {
	out, e := j.Capture(name)
	if e != nil {
		return e
	}
	defer out.Close()
	diagnostics := &validationCapture{limit: 8192}
	args := append([]string{"git", "--no-pager", "--literal-pathspecs", "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-color", "--binary", "HEAD", "--"}, paths...)
	env := s.engine.Git.Env
	if env == nil {
		env = os.Environ()
	}
	result, e := process.Run(s.ctx, process.Request{Args: args, Dir: s.engine.Git.Dir, Env: git.Environment(env, true), Stdout: out, Stderr: diagnostics, Timeout: s.engine.Config.TimeoutDuration()})
	e = errors.Join(e, out.Close())
	if e != nil {
		return e
	}
	if result.ExitCode != 0 {
		return stopped("Cannot capture proposal diff")
	}
	return nil
}
