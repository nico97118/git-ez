// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
// Package pager displays terminal content using the configured Git pager.
package pager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/process"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func lookup(g git.Client, key string) (string, bool) {
	if g.Env == nil {
		return os.LookupEnv(key)
	}
	for _, entry := range g.Env {
		if k, v, ok := strings.Cut(entry, "="); ok && k == key {
			return v, true
		}
	}
	return "", false
}
func DisplayReader(ctx context.Context, g git.Client, input io.Reader, out, diagnostics io.Writer) error {
	_, err := displayReader(ctx, g, command(ctx, g, out), input, out, diagnostics, "FRX")
	return err
}

func command(ctx context.Context, g git.Client, out io.Writer) string {
	inUse, _ := lookup(g, "GIT_PAGER_IN_USE")
	if !termstyle.IsTTY(out) || inUse != "" {
		return ""
	}
	if pager, explicit := lookup(g, "GIT_PAGER"); explicit {
		return pager
	}
	configured, _ := g.Text(ctx, "config", "--get", "pager.ez")
	switch strings.ToLower(configured) {
	case "false", "no", "off", "0":
		return ""
	case "", "true", "yes", "on", "1":
		pager, _ := g.Text(ctx, "var", "GIT_PAGER")
		return pager
	default:
		return configured
	}
}

func displayReader(ctx context.Context, g git.Client, pager string, input io.Reader, out, diagnostics io.Writer, lessOptions string) (inline bool, err error) {
	direct := func() error { _, e := io.Copy(out, input); return e }
	if pager == "" || pager == "cat" {
		return true, direct()
	}
	env := g.Env
	if env == nil {
		env = os.Environ()
	}
	env = append([]string{}, env...)
	if _, ok := lookup(g, "LESS"); !ok {
		env = append(env, "LESS="+lessOptions)
	}
	result, e := process.Run(ctx, process.Request{Args: []string{"/bin/sh", "-c", pager}, Dir: g.Dir, Env: env, Stdin: input, Stdout: out, Stderr: diagnostics, Foreground: true})
	if e != nil || ctx.Err() != nil {
		return false, errors.Join(e, ctx.Err())
	}
	if result.ExitCode == 126 || result.ExitCode == 127 {
		if seeker, ok := input.(io.Seeker); ok {
			if _, err := seeker.Seek(0, io.SeekStart); err != nil {
				return false, err
			}
		}
		return true, direct()
	}
	if result.ExitCode != 0 {
		return false, failure.New(failure.Execution, fmt.Sprintf("Pager exited with status %d", result.ExitCode))
	}
	return false, nil
}

// DisplayRendered spools the sanitized display before lending the terminal
// to the pager. The seekable input allows a full fallback if the pager fails
// to start, and closing the pager early cannot interrupt the renderer.
func DisplayRendered(ctx context.Context, g git.Client, out io.Writer, render func(io.Writer, termstyle.Color) error) error {
	pager := command(ctx, g, out)
	tty := termstyle.IsTTY(out)
	inUse, _ := lookup(g, "GIT_PAGER_IN_USE")
	if tty && ((pager != "" && pager != "cat") || inUse == "true") {
		value, err := g.Text(ctx, "config", "--type=bool", "--default=true", "--get", "color.pager")
		if err != nil {
			return err
		}
		tty = value == "true"
	}
	color, err := g.DiffColor(ctx, tty)
	if err != nil {
		return err
	}
	_, err = displayFile(ctx, g, pager, out, "FR", func(dst io.Writer) error {
		return render(dst, termstyle.Color(color))
	})
	return err
}

// DisplayLogs keeps even a one-screen log open in less by default. It reports
// direct output so the review can wait before redrawing over the logs.
func DisplayLogs(ctx context.Context, g git.Client, in io.Reader, out io.Writer, render func(io.Writer) error) (inline bool, err error) {
	// A pager can wait on /dev/tty even when review answers come from a pipe.
	var pager string
	if termstyle.IsTTY(in) {
		pager = command(ctx, g, out)
	}
	return displayFile(ctx, g, pager, out, "R", render)
}

func displayFile(ctx context.Context, g git.Client, pager string, out io.Writer, lessOptions string, render func(io.Writer) error) (inline bool, err error) {
	file, err := os.CreateTemp("", "git-ez-proposed-diff-")
	if err != nil {
		return false, err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := render(file); err != nil {
		return false, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	if terminal, ok := out.(*os.File); ok && termstyle.IsTTY(terminal) {
		state, stateErr := term.GetState(terminal.Fd())
		if stateErr != nil {
			return false, stateErr
		}
		defer func() {
			if restoreErr := term.Restore(terminal.Fd(), state); restoreErr != nil {
				err = errors.Join(err, failure.Wrap(failure.Cleanup, "Cannot restore terminal after paging", restoreErr))
			}
		}()
	}
	return displayReader(ctx, g, pager, file, out, out, lessOptions)
}
