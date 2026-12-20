// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"strconv"
	"strings"
	"unicode/utf8"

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

func (p position) follows(previous position) bool {
	return p.rebaseIdentity == previous.rebaseIdentity &&
		p.Step > previous.Step && p.OID != previous.OID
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
	// A revision lookup alone can follow a symbolic ref or fall back to
	// a branch named REBASE_HEAD when the actual marker is absent.
	ref, e := s.engine.Git.Text(s.ctx, "rev-parse", "--symbolic-full-name", "--verify", "--end-of-options", "REBASE_HEAD")
	if e != nil || ref != "REBASE_HEAD" {
		return nil
	}
	// The recorded stop must contain the full ID, never a revision expression.
	p.OID, e = s.engine.Git.CommitOID(s.ctx, "REBASE_HEAD")
	if e != nil || oid != p.OID {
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
		// Match an abbreviation against objects only. A revision lookup
		// could accept a ref whose name happens to be a short prefix.
		if fields[i] != p.OID {
			resolved, err := s.engine.Git.Text(s.ctx, "rev-parse", "--disambiguate="+fields[i])
			if err != nil || resolved != p.OID {
				return nil
			}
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
		return s.result, gitPrecondition("no_active_operation", "No "+q.Operation+" in progress")
	}
	if q.Operation == "cherry-pick" || q.Operation == "revert" {
		seq, e := g.HasMarker(s.ctx, "sequencer")
		if e != nil {
			return s.result, e
		}
		if seq {
			return s.result, bad("Sequences require native Git continuation. Check git status for the current operation")
		}
	}
	var previous *position
	var merge pendingMerge
	if q.Operation == "rebase" {
		previous = s.position()
	} else if q.RecordConflict {
		merge, e = inspectPendingMerge(s.ctx, g)
		if e != nil {
			return s.result, e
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
	if code == 0 && q.RecordConflict {
		if !s.result.Integrated {
			return s.result, stopped("Git stopped before recording the merge conflict")
		}
		current, e := s.text("symbolic-ref", "HEAD")
		if e != nil {
			return s.result, e
		}
		if current != merge.branch {
			return s.result, stopped("Git completed; checked-out branch changed before recording the merge conflict")
		}
		s.branch = strings.TrimPrefix(merge.branch, "refs/heads/")
		s.before = merge.before
		s.target.OID = merge.target
		s.request.Target = merge.target
		s.rawMergeTree = merge.tree
		if e = s.startJournal(); e != nil {
			return s.result, e
		}
		if e = s.completed(); e != nil {
			return s.result, e
		}
		return s.execute(nil)
	}
	if code == 0 || q.Operation != "rebase" {
		return s.result, nil
	}
	following := s.position()
	if previous == nil || following == nil || !following.follows(*previous) || !strings.HasPrefix(previous.Branch, "refs/heads/") {
		return s.result, nil
	}
	s.pendingIndex, e = g.ReadIndex(s.ctx)
	if e != nil {
		return s.result, e
	}
	if len(s.pendingIndex.Conflicts) == 0 {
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
	if e = s.loadAssistance(); e != nil {
		return s.result, e
	}
	if e = s.startJournal(); e != nil {
		return s.result, e
	}
	s.result.NativeStatus = nil
	return s.execute(following)
}
