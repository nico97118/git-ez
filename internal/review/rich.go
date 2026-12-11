// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package review

import (
	"context"
	"errors"
	"io"
	"strings"

	"charm.land/huh/v2"
)

type richInput struct {
	in io.Reader
}

func (r richInput) choose(ctx context.Context, out io.Writer, label, _ string, choices []choice, selected string) (string, error) {
	options := make([]huh.Option[string], 0, len(choices))
	for _, item := range choices {
		options = append(options, huh.NewOption(item.label, item.key))
	}
	field := huh.NewSelect[string]().Title(label).Options(options...).Value(&selected)
	if err := r.run(ctx, out, field); err != nil {
		return "", err
	}
	return selected, nil
}

func (r richInput) prompt(ctx context.Context, out io.Writer, label string) (string, error) {
	var value string
	field := huh.NewText().Title(label).ExternalEditor(false).CharLimit(0).Value(&value)
	if err := r.run(ctx, out, field); err != nil {
		return "", err
	}
	return strings.TrimSpace(value), nil
}

func (r richInput) run(ctx context.Context, out io.Writer, field huh.Field) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	keys := huh.NewDefaultKeyMap()
	keys.Quit.SetKeys("ctrl+c", "ctrl+d")
	form := huh.NewForm(huh.NewGroup(field)).
		WithInput(r.in).
		WithOutput(out).
		WithKeyMap(keys)
	err := form.RunWithContext(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, huh.ErrUserAborted) {
		return errPromptAborted
	}
	if err == nil && form.State != huh.StateCompleted {
		return io.EOF
	}
	return err
}
