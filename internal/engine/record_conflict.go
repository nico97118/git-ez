// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"strings"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/terminal"
)

type pendingMerge struct {
	branch, before, target, tree string
}

// CanRecordConflict is advisory. Continuation always repeats these checks
// under the checkout lock before letting Git commit.
func CanRecordConflict(ctx context.Context, g git.Client) bool {
	_, err := inspectPendingMerge(ctx, g)
	return err == nil
}

func inspectPendingMerge(ctx context.Context, g git.Client) (pendingMerge, error) {
	var m pendingMerge
	m.branch, _ = g.Text(ctx, "symbolic-ref", "HEAD")
	m.before, _ = g.CommitOID(ctx, "HEAD")
	m.target, _ = g.CommitOID(ctx, "MERGE_HEAD")
	if !strings.HasPrefix(m.branch, "refs/heads/") || m.before == "" || m.target == "" {
		return pendingMerge{}, bad("--record-conflict requires a merge in progress on a local branch")
	}
	evidence, err := g.HasConflictEvidence(ctx)
	if err != nil {
		return pendingMerge{}, err
	}
	if !evidence {
		return pendingMerge{}, bad("--record-conflict found no evidence of a merge conflict in the index")
	}
	m.tree, err = rawMergeTree(ctx, g, m.target)
	return m, err
}

func rawMergeTree(ctx context.Context, g git.Client, target string) (string, error) {
	parent, err := g.ReadMetadata(ctx, "MERGE_HEAD", 4096)
	if err != nil || strings.TrimSpace(string(parent)) != target {
		return "", stopped("--record-conflict requires MERGE_HEAD to name a single commit directly")
	}
	tree, found, err := g.AutoMergeTree(ctx)
	if err != nil {
		return "", err
	}
	if !found {
		return "", stopped("--record-conflict requires the native AUTO_MERGE tree")
	}
	return tree, nil
}

// The native merge has already completed. Publish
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
	s.journal.RecordMerge(raw, resolved)
	s.result.ResultOID = resolved
	if !s.request.Quiet {
		s.engine.Report.Info(terminal.Recorded, raw, resolved)
	}
	return nil
}
