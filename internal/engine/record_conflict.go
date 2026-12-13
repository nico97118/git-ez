// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine

import "strings"

func (s *session) captureRawMerge(target string) error {
	parent, err := s.metadata("MERGE_HEAD")
	if err != nil || parent != target {
		return stopped("--record-conflict requires a merge with one upstream parent")
	}
	tree, found, err := s.engine.Git.AutoMergeTree(s.ctx)
	if err != nil {
		return err
	}
	if !found {
		return stopped("--record-conflict requires the native AUTO_MERGE tree; resolve any conflicts and use git merge --continue")
	}
	s.rawMergeTree = tree
	return nil
}

// The native merge has already completed and passed final validation. Publish
// the same resolved tree with a separate commit for the raw merge.
func (s *session) recordConflict() error {
	native := s.result.ResultOID
	parents, err := s.text("rev-list", "--parents", "-1", native)
	if err != nil {
		return err
	}
	if parents != native+" "+s.before+" "+s.target.OID {
		return stopped("--record-conflict found unexpected native merge parents")
	}
	g := s.engine.Git
	commit, err := g.Checked(s.ctx, "cat-file", "commit", native)
	if err != nil {
		return err
	}
	headers, message, ok := strings.Cut(string(commit.Stdout), "\n\n")
	if !ok {
		return stopped("Cannot read the native merge commit message")
	}
	signing := "--no-gpg-sign"
	if strings.Contains(headers, "\ngpgsig ") || strings.Contains(headers, "\ngpgsig-sha256 ") {
		signing = "-S" + s.request.Commit.Signing.Key
	}
	tree, err := s.text("rev-parse", "--verify", native+"^{tree}")
	if err != nil {
		return err
	}
	raw, err := s.text("commit-tree", signing, s.rawMergeTree, "-p", s.before, "-p", s.target.OID, "-m", "Record merge conflicts")
	if err != nil {
		return err
	}
	input := strings.NewReader("Resolve merge conflicts\n\n" + message)
	created, err := g.Foreground(s.ctx, input, nil, nil, "commit-tree", signing, tree, "-p", raw, "-F", "-")
	if err != nil {
		return err
	}
	if created.ExitCode != 0 {
		return stopped("Git commit-tree failed: " + strings.TrimSpace(strings.ToValidUTF8(string(created.Stderr), "�")))
	}
	resolved := strings.TrimSpace(string(created.Stdout))
	ref := "refs/heads/" + s.branch
	current, err := s.text("symbolic-ref", "HEAD")
	if err != nil || current != ref {
		return stopped("Checked-out branch changed before recording the merge conflict")
	}
	if _, err = g.Checked(s.ctx, "update-ref", "-m", "git-ez: record merge conflict and resolution", ref, resolved, native); err != nil {
		return err
	}
	for _, item := range s.journal.View["conflicts"].([]any) {
		item.(map[string]any)["raw_commit_oid"] = raw
	}
	s.result.ResultOID = resolved
	s.journal.View["result_oid"] = resolved
	if !s.request.Quiet {
		s.engine.Report.Info("git-ez: Recorded conflict %s and resolution %s", raw, resolved)
	}
	return nil
}
