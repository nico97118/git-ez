// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package review

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func ProposalHeading(set int, rebase string, revision, attempt int) string {
	heading := fmt.Sprintf("Review proposed resolution · Conflict set %d", set)
	if rebase != "" {
		return fmt.Sprintf("%s · Revision %d\n%s", rebase, revision, heading)
	}
	if attempt > 1 {
		heading += fmt.Sprintf(" · Attempt %d", attempt)
	}
	return heading
}

func (p Proposal) checkPreview() string {
	if !p.Check.Failed() {
		return ""
	}
	preview := strings.TrimSpace(strings.TrimSpace(p.Check.StderrPreview) + "\n" + strings.TrimSpace(p.Check.StdoutPreview))
	if code := p.Check.ReturnCode; preview == "" && (code == nil || *code < 0) {
		preview, _, _ = strings.Cut(p.Diagnostic, "\n")
	}
	return preview
}

// writeProposalDiff reads the captured proposal through the engine's evidence
// handle. It never consults the live worktree.
func (s Display) writeProposalDiff(out io.Writer, color termstyle.Color, index int, retained []ProposalFile) error {
	if index < -1 || index >= len(retained) {
		return fmt.Errorf("Invalid proposal file selection")
	}
	diff := "worktree.diff"
	shown := retained
	if index >= 0 {
		shown = retained[index : index+1]
		diff = shown[0].Diff
	}
	if diff != "" {
		heading := "Proposed diff:"
		if index >= 0 {
			heading += " " + SafeText(shown[0].Path)
		}
		if _, err := fmt.Fprintln(out, "\n"+color.Text(termstyle.Heading, heading)); err != nil {
			return err
		}
		if err := s.writeArtifact(out, diff, color); err != nil {
			return err
		}
	}
	for _, file := range shown {
		if file.Diff != "" {
			continue
		}
		path := SafeText(file.Path)
		if file.Artifact == "" {
			if _, err := fmt.Fprintln(out, "\n"+color.Text(termstyle.Heading, "Proposed deletion:")+" "+path); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintln(out, "\n"+color.Text(termstyle.Heading, "Proposed file contents:")+" "+path); err != nil {
			return err
		}
		if err := s.writeArtifact(out, file.Artifact, false); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out); err != nil {
			return err
		}
	}
	return nil
}

func (s Display) writeArtifact(out io.Writer, name string, diffColor termstyle.Color) error {
	source, err := s.Open(name)
	if err != nil {
		return err
	}
	return errors.Join(writeSafe(out, source, bool(diffColor)), source.Close())
}
