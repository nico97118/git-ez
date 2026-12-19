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
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/process"
	"github.com/nico97118/git-ez-go/internal/proposal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/review"
)

type editedProposal struct {
	parentID     string
	decision     resolver.Decision // Historical warning in the editor only.
	path, parent string
	expected     map[string]*git.Fingerprint
	fingerprint  *git.Fingerprint
}

// editProposalFile lends the terminal to the user's editor. Only validated
// bytes from the private copy can replace the selected worktree file.
func (s *session) editProposalFile(ctx context.Context, out io.Writer, file fileEvidence, verify func() error) (*git.Fingerprint, error) {
	if file.Content == nil || file.Fingerprint == nil {
		return nil, stopped("Only existing proposal files can be edited")
	}
	if err := verify(); err != nil {
		return nil, err
	}
	client := s.engine.Git
	result, err := client.Foreground(ctx, nil, nil, nil, "var", "GIT_EDITOR")
	if err != nil && (cleanupUncertain(err) || ctx.Err() != nil) {
		return nil, err
	}
	editor := strings.TrimRight(string(result.Stdout), "\r\n")
	if err != nil || result.ExitCode != 0 || strings.TrimSpace(editor) == "" {
		return nil, review.EditorUnavailable(out)
	}
	dir, err := os.MkdirTemp("", "git-ez-edit-")
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(dir)
		}
	}()
	path := filepath.Join(dir, filepath.Base(file.Path))
	if err = os.WriteFile(path, []byte(*file.Content), 0600); err != nil {
		return nil, err
	}

	input, ok := s.engine.In.(*os.File)
	if !ok {
		return nil, stopped("Editing a proposal requires a terminal")
	}
	terminal, err := term.GetState(input.Fd())
	if err != nil {
		return nil, err
	}
	env := client.Env
	if env == nil {
		env = os.Environ()
	}
	result, runErr := process.Run(ctx, process.Request{
		Args: []string{"/bin/sh", "-c", editor + ` "$@"`, editor, path},
		Dir:  client.Dir, Env: git.Environment(env, false),
		Stdin: input, Stdout: out, Stderr: out, Foreground: true,
	})
	restoreErr := term.Restore(input.Fd(), terminal)
	preserve := func(message string) error {
		keep = true
		return review.EditorCopy(out, message, path)
	}
	if cleanupUncertain(runErr) || ctx.Err() != nil || restoreErr != nil {
		return nil, errors.Join(runErr, ctx.Err(), restoreErr, preserve("Editing was interrupted."))
	}
	raw, readErr := journal.ReadSource(path, file.Path, int64(s.engine.Config.MaxFileBytes))
	changed := readErr == nil && !bytes.Equal(raw, []byte(*file.Content))
	if err := verify(); err != nil {
		if changed || readErr != nil {
			err = errors.Join(err, preserve("The proposal changed during editing."))
		}
		return nil, err
	}
	if runErr != nil || result.ExitCode != 0 {
		if changed || readErr != nil {
			return nil, preserve("Editor exited unsuccessfully.")
		}
		return nil, review.EditorFailed(out)
	}
	if failure.IsKind(readErr, failure.FileSize) {
		return nil, preserve(readErr.Error())
	}
	if readErr != nil {
		return nil, preserve("Edited contents must be bounded UTF-8 text without conflict markers.")
	}
	if err := proposal.CheckText(ctx, client, file.Path, raw, file.MarkerSize, int64(s.engine.Config.MaxFileBytes)); err != nil {
		if cleanupUncertain(err) || ctx.Err() != nil {
			return nil, errors.Join(err, preserve("Editing was interrupted."))
		}
		return nil, preserve(review.SafeText(err.Error()))
	}
	if !changed {
		return nil, nil
	}

	if err := s.replaceEditedFile(file, raw); err != nil {
		return nil, errors.Join(err, preserve("Could not apply the edited contents."))
	}
	return &git.Fingerprint{Mode: file.Fingerprint.Mode, Hash: fmt.Sprintf("%x", sha256.Sum256(raw))}, nil
}

func (s *session) replaceEditedFile(file fileEvidence, raw []byte) error {
	client := s.engine.Git
	target, err := client.SafePath(file.Path)
	if err != nil {
		return err
	}
	checkout, err := os.OpenRoot(client.Dir)
	if err != nil {
		return err
	}
	defer checkout.Close()
	parent, err := checkout.OpenRoot(filepath.Dir(filepath.FromSlash(file.Path)))
	if err != nil {
		return err
	}
	defer parent.Close()

	name := ".git-ez-edit-" + journal.ID()
	staged, err := parent.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer parent.Remove(name)
	_, writeErr := staged.Write(raw)
	if err := errors.Join(writeErr, staged.Chmod(file.Fingerprint.Mode.Perm()), staged.Close()); err != nil {
		return err
	}
	if err := s.checkFiles([]fileEvidence{file}); err != nil {
		return err
	}
	return parent.Rename(name, filepath.Base(target))
}
