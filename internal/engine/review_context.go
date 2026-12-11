// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/pager"
	"github.com/nico97118/git-ez-go/internal/process"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func (s *session) showConflictContext(ctx context.Context, out io.Writer, conflicts []resolver.Conflict) error {
	return pager.DisplayRendered(ctx, s.engine.Git, out, func(dst io.Writer, color termstyle.Color) error {
		for index, conflict := range conflicts {
			if index > 0 {
				if _, err := fmt.Fprintln(dst); err != nil {
					return err
				}
			}
			if err := s.writeConflictContext(ctx, dst, color, conflict); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *session) writeConflictContext(ctx context.Context, out io.Writer, color termstyle.Color, conflict resolver.Conflict) error {
	dir, err := os.MkdirTemp("", "git-ez-conflict-context-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := string(s.journal.Redact([]byte(conflict.Path)))
	path = review.SafeText(strings.ReplaceAll(path, "\n", "\\n"))
	filename := filepath.Base(path)
	if filename == "." || filename == ".." || filename == "/" || strings.EqualFold(filename, ".git") {
		filename = "file"
	}
	writeVersion := func(side string, content *string) (string, error) {
		if content == nil {
			return "/dev/null", nil
		}
		if err := os.Mkdir(filepath.Join(dir, side), 0700); err != nil {
			return "", err
		}
		name := side + "/" + filename
		return name, os.WriteFile(filepath.Join(dir, name), s.journal.Redact([]byte(*content)), 0600)
	}

	base, err := writeVersion("base", conflict.Base)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, "Git conflict context · "+path); err != nil {
		return err
	}
	if conflict.Base == nil {
		if _, err := fmt.Fprintln(out, "This file is absent from the base."); err != nil {
			return err
		}
	}
	ours, theirs := "ours", "theirs"
	if s.request.Operation == "rebase" {
		ours, theirs = "ours (rebased history)", "theirs (commit being replayed)"
	}
	for _, side := range []struct {
		name, label string
		content     *string
	}{
		{"ours", ours, conflict.Ours},
		{"theirs", theirs, conflict.Theirs},
	} {
		target, err := writeVersion(side.name, side.content)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out, "\nBase → "+side.label); err != nil {
			return err
		}
		if err := s.writeConflictComparison(ctx, out, color, dir, base, target); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) writeConflictComparison(ctx context.Context, out io.Writer, color termstyle.Color, dir, base, target string) error {
	patch, err := os.CreateTemp(dir, "comparison-")
	if err != nil {
		return err
	}
	defer patch.Close()
	env := s.engine.Git.Env
	if env == nil {
		env = os.Environ()
	}
	result, err := process.Run(ctx, process.Request{
		Args: []string{"git", "--no-pager", "diff", "--no-index", "--no-color", "--no-ext-diff",
			"--no-textconv", "--no-relative", "--src-prefix=a/", "--dst-prefix=b/", "--", base, target},
		Dir: dir, Env: git.Environment(env, true), Stdout: patch, Timeout: s.engine.Config.TimeoutDuration(),
	})
	if err != nil {
		return err
	}
	switch result.ExitCode {
	case 0:
		_, err := fmt.Fprintln(out, "No differences.")
		return err
	case 1:
		if _, err := patch.Seek(0, io.SeekStart); err != nil {
			return err
		}
		return review.WriteDiff(out, patch, color)
	default:
		return stopped("Cannot render Git conflict context")
	}
}
