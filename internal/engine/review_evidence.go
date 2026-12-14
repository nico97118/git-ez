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
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/process"
	"github.com/nico97118/git-ez-go/internal/proposal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func (s *session) proposalFiles(conflicts []resolver.Conflict, baseline map[string]*git.Fingerprint, extra []string) ([]string, []fileEvidence, error) {
	g := s.engine.Git
	candidates, err := proposal.Candidates(s.ctx, g, conflicts, baseline, extra)
	if err != nil {
		return nil, nil, err
	}
	paths := make([]string, 0, len(candidates))
	files := make([]fileEvidence, 0, len(candidates))
	for _, f := range candidates {
		content, err := f.Read(g, int64(s.engine.Config.MaxFileBytes))
		if err != nil {
			return nil, nil, err
		}
		paths = append(paths, f.Path)
		files = append(files, fileEvidence{Path: f.Path, Content: content, Fingerprint: f.Fingerprint, MarkerSize: f.MarkerSize})
	}
	return paths, files, nil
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
