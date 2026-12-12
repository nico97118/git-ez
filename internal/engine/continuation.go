// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/journal"
)

type rebaseIdentity struct {
	Backend, Branch, Before, Onto string
}

type position struct {
	rebaseIdentity
	Step int
	OID  string
}

func (s *session) metadata(name string) (string, error) {
	b, e := s.engine.Git.ReadMetadata(s.ctx, name, 4096)
	if e != nil {
		return "", e
	}
	if !utf8.Valid(b) {
		return "", stopped("Non-UTF-8 Git metadata")
	}
	return strings.TrimSpace(string(b)), nil
}

// readRebaseIdentity reads metadata shared by all native stops, including
// interactive stops that cannot establish a replay position for assistance.
func (s *session) readRebaseIdentity() (*rebaseIdentity, error) {
	for _, backend := range []string{"rebase-merge", "rebase-apply"} {
		active, err := s.engine.Git.HasMarker(s.ctx, backend)
		if err != nil {
			return nil, err
		}
		if !active {
			continue
		}
		identity := &rebaseIdentity{Backend: backend}
		if identity.Branch, err = s.metadata(backend + "/head-name"); err != nil {
			return nil, err
		}
		if identity.Before, err = s.metadata(backend + "/orig-head"); err != nil {
			return nil, err
		}
		if identity.Onto, err = s.metadata(backend + "/onto"); err != nil {
			return nil, err
		}
		return identity, nil
	}
	return nil, nil
}

// rebaseProgress formats Git's current replay step and its total when available.
func (s *session) rebaseProgress(p *position) string {
	counter := "end"
	if p.Backend == "rebase-apply" {
		counter = "last"
	}
	raw, _ := s.metadata(p.Backend + "/" + counter)
	total, _ := strconv.Atoi(raw)
	progress := strconv.Itoa(p.Step)
	if total >= p.Step {
		progress += "/" + strconv.Itoa(total)
	}
	return progress
}

func (s *session) position() *position {
	identity, err := s.readRebaseIdentity()
	if err != nil || identity == nil {
		return nil
	}
	return s.replayPosition(*identity)
}

func (s *session) replayPosition(identity rebaseIdentity) *position {
	p := &position{rebaseIdentity: identity}
	counter, commit := "msgnum", "stopped-sha"
	if identity.Backend == "rebase-apply" {
		counter, commit = "next", "original-commit"
	}
	value, e := s.metadata(identity.Backend + "/" + counter)
	if e != nil {
		return nil
	}
	p.Step, e = strconv.Atoi(value)
	if e != nil || p.Step < 1 {
		return nil
	}
	oid, e := s.metadata(identity.Backend + "/" + commit)
	if e != nil {
		return nil
	}
	p.OID, e = s.engine.Git.CommitOID(s.ctx, oid)
	if e != nil {
		return nil
	}
	head, e := s.engine.Git.CommitOID(s.ctx, "REBASE_HEAD")
	if e != nil || head != p.OID {
		return nil
	}
	if identity.Backend == "rebase-merge" {
		done, e := s.engine.Git.ReadMetadata(s.ctx, identity.Backend+"/done", 1_000_000)
		if e != nil {
			return nil
		}
		lines := strings.Split(strings.TrimSpace(string(done)), "\n")
		fields := strings.Fields(lines[len(lines)-1])
		if len(fields) < 2 {
			return nil
		}
		switch fields[0] {
		case "pick", "reword", "squash", "fixup":
		default:
			return nil
		}
		i := 1
		if fields[0] == "fixup" && (fields[1] == "-C" || fields[1] == "-c") {
			i = 2
		}
		if len(fields) <= i || !strings.HasPrefix(p.OID, fields[i]) {
			return nil
		}
	}
	return p
}

func integrationTargetMarker(operation string) string {
	switch operation {
	case "revert":
		return "REVERT_HEAD"
	case "cherry-pick":
		return "CHERRY_PICK_HEAD"
	default:
		return "MERGE_HEAD"
	}
}

func (s *session) continueNative() (Result, error) {
	q := s.request
	g := s.engine.Git
	active, e := g.IntegrationActive(s.ctx, q.Operation)
	if e != nil {
		return s.result, e
	}
	if !active {
		return s.result, bad("No " + q.Operation + " in progress")
	}
	if q.Operation == "cherry-pick" || q.Operation == "revert" {
		seq, e := g.HasMarker(s.ctx, "sequencer")
		if e != nil {
			return s.result, e
		}
		if seq {
			return s.result, bad("Sequences require native Git continuation for " + q.Operation)
		}
	}
	var previous *position
	branch, before, base := "", "", ""
	if q.Operation == "rebase" {
		identity, _ := s.readRebaseIdentity()
		if identity != nil {
			branch, before, base = identity.Branch, identity.Before, identity.Onto
			previous = s.replayPosition(*identity)
		}
	} else if len(q.Validation) > 0 || q.RecordConflict {
		branch, _ = s.text("symbolic-ref", "HEAD")
		before, _ = g.CommitOID(s.ctx, "HEAD")
		base, _ = g.CommitOID(s.ctx, integrationTargetMarker(q.Operation))
	}
	if q.RecordConflict {
		if !strings.HasPrefix(branch, "refs/heads/") || before == "" || base == "" {
			return s.result, bad("--record-conflict requires a merge in progress on a local branch")
		}
		conflicts, err := g.Conflicts(s.ctx)
		if err != nil {
			return s.result, err
		}
		if len(conflicts) == 0 {
			resolved, err := g.HasResolveUndo(s.ctx)
			if err != nil {
				return s.result, err
			}
			if !resolved {
				return s.result, bad("--record-conflict found no evidence of a merge conflict in the index; use git merge --continue to finish the merge")
			}
		}
		if e = s.captureRawMerge(base); e != nil {
			return s.result, e
		}
	}
	checkConfig := s.engine.Config
	if len(q.Validation) > 0 {
		if !strings.HasPrefix(branch, "refs/heads/") || before == "" || base == "" {
			return s.result, bad("Cannot continue with final validation without the original Git operation metadata")
		}
		if checkConfig.Model == "" {
			checkConfig, e = config.LoadCheck(s.ctx, g)
		} else {
			e = checkConfig.ValidateCheck()
		}
		if e != nil {
			return s.result, failure.Wrap(failure.Configuration, "Cannot continue with final validation: "+e.Error(), e)
		}
	}
	gitdir, e := g.GitDir(s.ctx)
	if e != nil {
		return s.result, e
	}
	if e = journal.Preflight(gitdir); e != nil {
		return s.result, e
	}
	r, e := g.Foreground(s.ctx, s.engine.In, s.engine.Out, s.engine.Err, q.Operation, "--continue")
	if e != nil {
		return s.result, e
	}
	code := r.ExitCode
	s.result.NativeStatus = &code
	if code == 0 {
		active, checkErr := g.Active(s.ctx)
		if checkErr != nil {
			return s.result, checkErr
		}
		if !active {
			s.result.Integrated = true
			s.result.ResultOID, _ = g.CommitOID(s.ctx, "HEAD")
			s.result.Status = "native_completed"
		}
	}
	if code == 0 && (len(q.Validation) > 0 || q.RecordConflict) {
		active, e = g.Active(s.ctx)
		if e != nil {
			return s.result, e
		}
		if active {
			return s.result, stopped("Git stopped before completion; final validation was not run")
		}
		current, e := s.text("symbolic-ref", "HEAD")
		if e != nil {
			return s.result, e
		}
		if current != branch {
			return s.result, stopped("Git completed; checked-out branch changed before final validation")
		}
		s.branch = strings.TrimPrefix(branch, "refs/heads/")
		s.before = before
		s.target.OID = base
		s.request.Target = base
		s.engine.Config = checkConfig
		if e = s.startJournal(); e != nil {
			return s.result, e
		}
		s.journal.View["continuation"] = true
		if e = s.completed(); e != nil {
			return s.result, e
		}
		return s.execute(false)
	}
	if code == 0 || q.Operation != "rebase" {
		return s.result, nil
	}
	following := s.position()
	if previous == nil || following == nil || previous.rebaseIdentity != following.rebaseIdentity || following.Step <= previous.Step || following.OID == previous.OID || !strings.HasPrefix(previous.Branch, "refs/heads/") {
		return s.result, nil
	}
	conflicts, e := g.Conflicts(s.ctx)
	if e != nil {
		return s.result, e
	}
	if len(conflicts) == 0 {
		return s.result, nil
	}
	s.branch = strings.TrimPrefix(previous.Branch, "refs/heads/")
	oid, e := g.BranchOID(s.ctx, s.branch)
	if e != nil || oid != previous.Before {
		return s.result, nil
	}
	s.before = previous.Before
	s.target.OID = previous.Onto
	s.request.Target = previous.Onto
	if s.engine.Config.Model == "" {
		c, configErr := config.Load(s.ctx, g)
		if configErr != nil {
			return s.result, configErr
		}
		s.engine.Config = c
	}
	if e = s.engine.Config.Validate(); e != nil {
		return s.result, e
	}
	if e = s.startJournal(); e != nil {
		return s.result, e
	}
	s.journal.View["continuation"] = true
	s.result.NativeStatus = nil
	return s.execute(true)
}
