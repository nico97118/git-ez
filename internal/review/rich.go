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
	keys := richKeys()
	if len(choices) <= 4 {
		keys.Select.Filter.SetEnabled(false)
	}
	if err := r.run(ctx, out, field, keys); err != nil {
		return "", err
	}
	return selected, nil
}

func (r richInput) prompt(ctx context.Context, out io.Writer, label string) (string, error) {
	var value string
	field := huh.NewText().Title(label).ExternalEditor(false).CharLimit(0).Value(&value)
	if err := r.run(ctx, out, field, richKeys()); err != nil {
		return "", err
	}
	return strings.TrimSpace(value), nil
}

func richKeys() *huh.KeyMap {
	keys := huh.NewDefaultKeyMap()
	keys.Quit.SetKeys("ctrl+c", "ctrl+d")
	keys.Select.Submit.SetHelp("enter", "select")
	keys.Text.Submit.SetHelp("enter", "send")
	return keys
}

func richTheme(dark bool) *huh.Styles {
	styles := huh.ThemeCharm(dark)
	styles.Focused.SelectSelector = styles.Focused.SelectSelector.SetString("❯ ")
	styles.Focused.SelectedOption = styles.Focused.SelectedOption.Bold(true)
	return styles
}

func (r richInput) run(ctx context.Context, out io.Writer, field huh.Field, keys *huh.KeyMap) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	form := huh.NewForm(huh.NewGroup(field)).
		WithInput(r.in).
		WithOutput(out).
		WithTheme(huh.ThemeFunc(richTheme)).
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
