// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/options"
	"github.com/nico97118/git-ez-go/internal/process"
	"github.com/nico97118/git-ez-go/internal/sequence"
)

type Plan struct {
	BaseOID, UpstreamOID, SelectionOID, ForkOID string
	Reapply, RequiresSequence                   bool
}

func (s *session) planRebase() (*Plan, error) {
	q := s.request
	p := &Plan{BaseOID: s.target.OID, UpstreamOID: s.target.OID}
	if s.onto.OID != "" {
		p.BaseOID = s.onto.OID
	}
	if q.Rebase.KeepBase == options.Enabled {
		r, e := s.engine.Git.Run(s.ctx, "merge-base", "--all", s.target.OID, s.before)
		if e != nil {
			return nil, e
		}
		bases := strings.Fields(string(r.Stdout))
		if r.ExitCode > 1 || len(bases) != 1 {
			return nil, bad("--keep-base requires exactly one merge base with the upstream")
		}
		p.BaseOID = bases[0]
	}
	cfg, e := s.engine.Git.Run(s.ctx, "config", "--bool", "--get", "rebase.forkPoint")
	if e != nil {
		return nil, e
	}
	if cfg.ExitCode > 1 {
		return nil, bad("Cannot read rebase.forkPoint")
	}
	p.Reapply = q.Rebase.ReapplyCherryPicks == options.Enabled || (q.Rebase.ReapplyCherryPicks == options.Unspecified && q.Rebase.KeepBase == options.Enabled)
	if q.Rebase.KeepBase == options.Enabled && p.Reapply {
		p.UpstreamOID = p.BaseOID
	}
	if q.Rebase.ForkPoint == options.Enabled {
		ref, e := s.pin(q.Target, true)
		if e != nil {
			return nil, e
		}
		if ref.Reference == "" {
			return nil, bad("--fork-point requires a named upstream reference")
		}
		r, e := s.engine.Git.Run(s.ctx, "merge-base", "--fork-point", ref.Reference, s.before)
		if e != nil {
			return nil, e
		}
		if r.ExitCode > 1 {
			return nil, bad("Cannot determine fork point")
		}
		if r.ExitCode == 0 {
			p.ForkOID, e = s.engine.Git.CommitOID(s.ctx, strings.TrimSpace(string(r.Stdout)))
			if e != nil {
				return nil, e
			}
		}
	}
	return p, nil
}
func (s *session) selection() error {
	p := s.plan
	p.SelectionOID = p.UpstreamOID
	if p.ForkOID != "" {
		r, e := s.engine.Git.Run(s.ctx, "merge-base", "--is-ancestor", p.UpstreamOID, p.ForkOID)
		if e != nil {
			return e
		}
		if r.ExitCode == 0 {
			p.SelectionOID = p.ForkOID
		} else {
			r, e = s.engine.Git.Run(s.ctx, "merge-base", "--is-ancestor", p.ForkOID, p.UpstreamOID)
			if e != nil {
				return e
			}
			if r.ExitCode != 0 {
				tree, e := s.text("rev-parse", p.UpstreamOID+"^{tree}")
				if e != nil {
					return e
				}
				p.SelectionOID, e = s.text("-c", "commit.gpgSign=false", "commit-tree", tree, "-p", p.UpstreamOID, "-p", p.ForkOID, "-m", "git-ez pinned rebase selection")
				if e != nil {
					return e
				}
			}
		}
	}
	p.RequiresSequence = p.ForkOID != "" && p.SelectionOID != p.UpstreamOID && p.BaseOID == p.ForkOID
	return s.journal.Save()
}
func (s *session) setupRerere() error {
	if s.request.Rerere.Present() {
		s.rerere = s.request.Rerere == options.Enabled
		value := "false"
		if s.rerere {
			value = "true"
		}
		s.prefix = []string{"-c", "rerere.autoupdate=" + value}
	} else {
		r, e := s.engine.Git.Run(s.ctx, "config", "--bool", "--get", "rerere.autoupdate")
		if e != nil {
			return e
		}
		s.rerere = strings.TrimSpace(string(r.Stdout)) == "true"
	}
	return s.journal.Save()
}
func (s *session) step(editor string, files []*os.File, args ...string) (process.Result, error) {
	return s.stepWithEditors(editor, "", files, args...)
}

func (s *session) stepWithEditors(sequenceEditor, commitEditor string, files []*os.File, args ...string) (process.Result, error) {
	args = s.request.quietArgs(args)
	g := s.engine.Git
	var prior string
	if s.rerere {
		var err error
		prior, _, err = g.AutoMergeTree(s.ctx)
		if err != nil {
			return process.Result{}, err
		}
	}
	r, e := g.RunWithEditors(s.ctx, files, sequenceEditor, commitEditor, s.engine.Out, s.engine.Err, append(append([]string{}, s.prefix...), args...)...)
	if e != nil {
		return r, e
	}
	s.autoResolved = false
	if r.ExitCode != 0 {
		// A failed commit cannot be an eligible replay stop, even if a failing
		// hook manufactured unmerged index entries. Never retry such a hook.
		if len(args) > 0 && (args[0] == "commit" || (args[0] == "merge" && len(args) > 1 && args[1] == "--continue")) {
			return r, journal.Attribute(stopped("Native Git commit/continuation failed: "+strings.TrimSpace(strings.ToValidUTF8(string(r.Stderr), "�"))), "git", "command_failed", "integration")
		}
		s.pendingIndex, e = g.ReadIndex(s.ctx)
		if e != nil {
			return r, e
		}
		active, e := g.Active(s.ctx)
		if e != nil {
			return r, e
		}
		if s.rerere && active {
			current, found, err := g.AutoMergeTree(s.ctx)
			if err != nil {
				return r, err
			}
			s.autoResolved = found && current != prior
		}
		if (len(s.pendingIndex.Conflicts) == 0 || !active) && !s.autoResolved {
			return r, journal.Attribute(stopped("Native Git command failed: "+strings.TrimSpace(strings.ToValidUTF8(string(r.Stderr), "�"))), "git", "command_failed", "integration")
		}
	}
	return r, nil
}

func (s *session) integrate(resumed *position) error {
	if err := s.setupRerere(); err != nil {
		return err
	}
	needsResolution := resumed != nil
	if resumed == nil {
		first, err := s.startIntegration()
		if err != nil {
			return err
		}
		needsResolution = first.ExitCode != 0
	}
	q, g := s.request, s.engine.Git
	var lastStop *position
	pendingLLM := false
	confirm := func() {
		if pendingLLM {
			s.confirmResolution()
			pendingLLM = false
		}
	}
	for needsResolution {
		if q.RecordConflict {
			tree, err := rawMergeTree(s.ctx, g, s.target.OID)
			if err != nil {
				return err
			}
			s.rawMergeTree = tree
		}
		if q.Operation == "rebase" {
			p := s.position()
			if p == nil {
				return stopped("Git stopped without a verifiable rebase replay position")
			}
			if lastStop == nil && resumed != nil && *p != *resumed {
				return stopped("Rebase position changed after native continuation")
			}
			if s.plan != nil && (p.Branch != "refs/heads/"+s.branch || p.Before != s.before || p.Onto != s.plan.BaseOID) {
				return stopped("Rebase branch, original commit or base changed before resolution")
			}
			if lastStop != nil && !p.follows(*lastStop) {
				return stopped("Native rebase did not reach a genuinely new replay conflict")
			}
			confirm()
			lastStop = p
		}
		index := s.pendingIndex
		s.pendingIndex = git.IndexSnapshot{}
		if len(index.Conflicts) == 0 {
			active, err := g.Active(s.ctx)
			if err != nil {
				return err
			}
			if !s.autoResolved || !active {
				return stopped("Git stopped without resolvable conflicts; inspect Git state")
			}
		} else {
			s.observeConflictSet(len(index.Conflicts))
			if s.result.ConflictSets >= s.engine.Config.MaxRounds {
				return stopped("Maximum conflict rounds exceeded")
			}
			if err := s.resolve(index, lastStop); err != nil {
				return err
			}
			pendingLLM = true
		}

		next, err := s.continueIntegration(pendingLLM)
		if err != nil {
			return err
		}
		needsResolution = next.ExitCode != 0
	}
	active, err := g.Active(s.ctx)
	if err != nil {
		return err
	}
	stages, err := g.Conflicts(s.ctx)
	if err != nil {
		return err
	}
	if active || len(stages) > 0 {
		return stopped("Git integration did not complete")
	}
	confirm()
	return s.completed()
}

func (s *session) startIntegration() (process.Result, error) {
	q, g := s.request, s.engine.Git
	branch, err := s.admit(true)
	if err != nil {
		return process.Result{}, err
	}
	before, err := g.BranchOID(s.ctx, s.branch)
	if err != nil {
		return process.Result{}, err
	}
	if branch != s.branch || before != s.before {
		return process.Result{}, stopped("Current branch changed before integration")
	}
	if err := s.verifyPins(); err != nil {
		return process.Result{}, err
	}
	var r process.Result
	switch q.Operation {
	case "merge":
		args := []string{"merge", "--no-autostash", "--no-edit"}
		if q.MergeFF != "" {
			args = append(args, "--"+q.MergeFF)
		}
		args = append(args, q.Commit.Flags(true, false)...)
		args = append(args, s.target.OID)
		r, err = s.step("", nil, args...)
	case "cherry-pick", "revert":
		args := []string{q.Operation}
		if q.Operation == "revert" {
			args = append(args, "--no-edit")
		}
		args = append(args, q.Commit.Flags(false, false)...)
		r, err = s.step("", nil, append(args, s.target.OID)...)
	case "rebase":
		r, err = s.initialRebase()
	}
	// A post-step failure can occur after Git has already integrated the target.
	if err != nil && r.Started && r.ExitCode == 0 {
		active, checkErr := g.Active(s.ctx)
		if checkErr == nil && !active {
			s.result.Integrated = true
			s.result.ResultOID, _ = g.CommitOID(s.ctx, "HEAD")
			s.journal.Integrated(s.result.ResultOID)
		}
	}
	return r, err
}

func (s *session) continueIntegration(assisted bool) (process.Result, error) {
	q, g := s.request, s.engine.Git
	// Assisted stops just verified the complete staged index, refs and
	// sequence. Native rerere has no admitted proposal to verify.
	if !assisted {
		if err := s.verifyNoConflicts(); err != nil {
			return process.Result{}, err
		}
		if err := s.verifyPins(); err != nil {
			return process.Result{}, err
		}
		if s.capture != nil {
			if err := sequence.Verify(*s.capture); err != nil {
				return process.Result{}, err
			}
		}
	}
	var trailer []string
	if assisted && !q.Interactive && s.engine.Config.CommitTrailer {
		model := s.engine.Config.Model
		if strings.ContainsFunc(model, unicode.IsControl) {
			model = strconv.Quote(model)
		}
		trailer = []string{"--trailer=Git-Ez: assisted conflict resolution by " + model}
	}
	switch q.Operation {
	case "cherry-pick", "revert":
		oid, err := g.CommitOID(s.ctx, integrationTargetMarker(q.Operation))
		if err != nil || oid != s.target.OID {
			return process.Result{}, stopped("Git operation target changed before continuation")
		}
		args := append([]string{"commit", "--no-edit"}, q.Commit.Flags(false, false)...)
		return s.step("", nil, append(args, trailer...)...)
	case "merge":
		oid, err := g.CommitOID(s.ctx, "MERGE_HEAD")
		if err != nil || oid != s.target.OID {
			return process.Result{}, stopped("Merge target changed before Git continuation")
		}
		if len(q.Commit.Flags(false, false)) > 0 {
			log, err := g.Run(s.ctx, "config", "--type=bool-or-int", "--get", "merge.log")
			if err != nil {
				return process.Result{}, err
			}
			value := strings.TrimSpace(string(log.Stdout))
			prepared := q.Commit.Log != nil || q.Commit.Cleanup != "" || (value != "" && value != "false" && value != "0")
			args := append([]string{"commit", "--no-edit"}, q.Commit.Flags(false, prepared)...)
			return s.step("", nil, append(args, trailer...)...)
		}
		if len(trailer) > 0 {
			// Like merge --continue, let commit use its default message
			// cleanup. The assisted Git environment supplies a no-op editor.
			return s.step("", nil, append([]string{"commit"}, trailer...)...)
		}
		return s.step("", nil, "merge", "--continue")
	default:
		return s.continueRebase(trailer)
	}
}

func (s *session) continueRebase(trailer []string) (process.Result, error) {
	q, g := s.request, s.engine.Git
	if q.Rebase.Empty != "" {
		diff, err := g.Run(s.ctx, "diff", "--cached", "--quiet", "HEAD")
		if err != nil {
			return process.Result{}, err
		}
		grouped := false
		if q.Rebase.Autosquash == options.Enabled {
			action, err := s.rebaseAction()
			if err != nil {
				return process.Result{}, err
			}
			grouped = action == "fixup" || action == "squash"
		}
		if diff.ExitCode == 0 && !grouped {
			replay, err := g.CommitOID(s.ctx, "REBASE_HEAD")
			if err != nil {
				return process.Result{}, err
			}
			if err = s.journal.Save(); err != nil {
				return process.Result{}, err
			}
			if q.Rebase.Empty == "stop" {
				return process.Result{}, stopped("Rebase resolution is empty; use native Git to retain or skip the commit")
			}
			if q.Rebase.Empty == "keep" {
				args := []string{"commit", "--allow-empty", "--allow-empty-message", "--no-edit", "-C", replay}
				args = append(args, q.Commit.Flags(false, false)...)
				args = append(args, trailer...)
				if _, err = s.step("", nil, args...); err != nil {
					return process.Result{}, err
				}
				trailer = nil
			}
		}
	}
	if len(trailer) > 0 {
		diff, err := g.Run(s.ctx, "diff", "--cached", "--quiet", "HEAD")
		if err != nil {
			return process.Result{}, err
		}
		if diff.ExitCode == 1 {
			return s.continueRebaseWithTrailer(trailer[0])
		}
		if diff.ExitCode != 0 {
			return process.Result{}, stopped("Cannot inspect the staged rebase resolution")
		}
	}
	return s.step("", nil, "rebase", "--continue")
}

func (s *session) initialRebase() (process.Result, error) {
	if e := s.selection(); e != nil {
		return process.Result{}, e
	}
	q := s.request
	p := s.plan
	args := []string{"rebase", "--merge", "--no-autostash", "--no-update-refs", "--no-rebase-merges", "--onto", p.BaseOID, "--no-fork-point"}
	if q.Rebase.ReapplyCherryPicks == options.Unspecified && p.Reapply {
		args = append(args, "--reapply-cherry-picks")
	}
	if p.RequiresSequence && q.Rebase.Autosquash != options.Enabled {
		args = append(args, "--interactive", "--no-autosquash")
		if q.Rebase.Empty == "" {
			args = append(args, "--empty=drop")
		}
	}
	args = append(args, q.Rebase.Flags()...)
	args = append(args, q.Commit.Flags(false, false)...)
	args = append(args, p.SelectionOID)
	if q.Rebase.Autosquash != options.Enabled && !p.RequiresSequence {
		return s.step("", nil, args...)
	}
	executable, e := os.Executable()
	if e != nil {
		return process.Result{}, e
	}
	channel, e := os.CreateTemp("", "git-ez-sequence-")
	if e != nil {
		return process.Result{}, e
	}
	defer channel.Close()
	if e = os.Remove(channel.Name()); e != nil {
		return process.Result{}, e
	}
	capture := sequence.Capture{Directory: s.journal.Directory, Limit: git.ControlFileLimit, Secrets: []string{s.engine.Config.ResolvedAPIKey(s.lookupEnv)}}
	if e = json.NewEncoder(channel).Encode(capture); e != nil {
		return process.Result{}, e
	}
	if _, e = channel.Seek(0, 0); e != nil {
		return process.Result{}, e
	}
	if e = s.journal.Save(); e != nil {
		return process.Result{}, e
	}
	r, stepErr := s.step(sequence.Command(executable), []*os.File{channel}, append([]string{"-c", "rebase.instructionFormat=%s"}, args...)...)
	if _, e = channel.Seek(0, 0); e != nil {
		return r, e
	}
	if e = json.NewDecoder(channel).Decode(&capture); e != nil {
		return r, stopped("Native sequence helper did not report capture")
	}
	capture.Secrets = nil
	s.capture = &capture
	if e = s.journal.JSON("rebase-todo.txt.capture.json", map[string]any{"source_bytes": capture.SourceBytes, "source_sha256": capture.SourceHash, "retained_sha256": capture.Hash, "redacted": capture.Redacted}); e != nil {
		return r, e
	}
	if e = s.journal.Save(); e != nil {
		return r, e
	}
	if e = sequence.Verify(capture); e != nil {
		return r, e
	}
	return r, stepErr
}
func (s *session) rebaseAction() (string, error) {
	b, e := s.engine.Git.ReadMetadata(s.ctx, "rebase-merge/done", git.ControlFileLimit)
	if e != nil {
		return "", e
	}
	lines := strings.Split(string(b), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		fields := strings.Fields(lines[i])
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		switch fields[0] {
		case "pick", "p":
			return "pick", nil
		case "fixup", "f":
			return "fixup", nil
		case "squash", "s":
			return "squash", nil
		}
		break
	}
	return "", stopped("Cannot determine current autosquash action")
}

// The first editor invocation belongs to the resolved replay. Git may also
// invoke the editor for later commits during the same rebase --continue.
func (s *session) continueRebaseWithTrailer(trailer string) (process.Result, error) {
	dir, err := os.MkdirTemp("", "git-ez-commit-editor-")
	if err != nil {
		return process.Result{}, err
	}
	defer os.RemoveAll(dir)
	quote := func(value string) string {
		return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
	}
	editor := `sh -c 'if mkdir "$1" 2>/dev/null; then git interpret-trailers --in-place --no-divider --if-exists replace --if-missing add "$2" -- "$3"; elif test ! -d "$1"; then exit 1; fi' git-ez ` +
		quote(filepath.Join(dir, "used")) + " " + quote(trailer)
	return s.stepWithEditors("", editor, nil, "rebase", "--continue")
}
