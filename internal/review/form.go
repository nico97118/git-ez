// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package review

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/term"

	"github.com/nico97118/git-ez-go/internal/options"
)

// Form keeps a single input reader across menus and single-line fields.
type Form struct {
	input promptInput
	out   io.Writer
	tty   *os.File
}

func NewForm(mode options.UIMode, in io.Reader, out io.Writer) Form {
	if RichAvailable(mode, in, out) {
		return Form{input: richInput{in}, out: out}
	}
	plain := NewInput(in)
	f := Form{input: plain, out: out}
	if plain.tty {
		f.tty = in.(*os.File)
	}
	return f
}

func (f Form) Field(ctx context.Context, label string) (string, error) {
	if rich, ok := f.input.(richInput); ok {
		var value string
		err := rich.run(ctx, f.out, huh.NewInput().Title(label).Value(&value), richKeys())
		return strings.TrimSpace(value), formError(err)
	}
	return f.input.prompt(ctx, f.out, label)
}

// Secret never preloads the current key. Keep the plain reader so cancellation
// still releases the prompt and restores the terminal even during a read.
func (f Form) Secret(ctx context.Context, label string) (value string, err error) {
	if rich, ok := f.input.(richInput); ok {
		field := huh.NewInput().Title(label).EchoMode(huh.EchoModePassword).Value(&value)
		err := rich.run(ctx, f.out, field, richKeys())
		return strings.TrimSpace(value), formError(err)
	}
	if f.tty != nil {
		fd := f.tty.Fd()
		state, readErr := term.GetState(fd)
		if readErr != nil {
			return "", readErr
		}
		hidden := *state
		hidden.Lflag &^= syscall.ECHO | syscall.ECHONL
		if err := term.SetState(fd, &hidden); err != nil {
			return "", err
		}
		defer func() {
			err = errors.Join(err, term.Restore(fd, state))
			fmt.Fprintln(f.out)
		}()
	}
	return f.input.prompt(ctx, f.out, label)
}

type Option struct{ Key, Label string }

func (f Form) Choose(ctx context.Context, title, initial string, items ...Option) (string, error) {
	var menu strings.Builder
	var choices []choice
	fmt.Fprintln(&menu, title)
	for _, item := range items {
		choices = append(choices, choice{item.Key, item.Label})
		fmt.Fprintf(&menu, "  [%s] %s\n", item.Key, item.Label)
	}
	if rich, ok := f.input.(richInput); ok {
		value, err := rich.choose(ctx, f.out, title, "", choices, initial)
		return value, formError(err)
	}
	for {
		value, err := f.input.choose(ctx, f.out, "Choice ["+initial+"]", menu.String(), choices, initial)
		if err != nil || value == "" {
			return initial, err
		}
		for _, item := range items {
			if strings.EqualFold(value, item.Key) || strings.EqualFold(value, item.Label) {
				return item.Key, nil
			}
		}
	}
}

func formError(err error) error {
	if errors.Is(err, errPromptAborted) {
		return context.Canceled
	}
	return err
}
