// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package review

import (
	"context"
	"errors"
	"io"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

type richInput struct {
	in io.Reader
}

// Select opens a bounded terminal list and returns -1 when the user closes it.
func Select(ctx context.Context, in io.Reader, out io.Writer, title string, labels []string, selected int) (int, error) {
	options := make([]huh.Option[int], 0, len(labels))
	for index, label := range labels {
		options = append(options, huh.NewOption(label, index))
	}
	if len(options) == 0 {
		return -1, nil
	}
	field := huh.NewSelect[int]().Title(title).Options(options...).Value(&selected)
	if len(options) > 8 {
		field.Height(10)
	}
	keys := richKeys()
	if len(labels) <= 4 {
		keys.Select.Filter.SetEnabled(false)
	}
	picker := &listPicker{Select: field}
	err := (richInput{in: in}).run(ctx, out, picker, keys)
	if errors.Is(err, errPromptAborted) || (err == nil && picker.closed) {
		return -1, nil
	}
	return selected, err
}

type listPicker struct {
	*huh.Select[int]
	closed bool
}

var closeList = key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit"))

func (p *listPicker) Update(msg tea.Msg) (huh.Model, tea.Cmd) {
	if press, ok := msg.(tea.KeyPressMsg); ok && !p.GetFiltering() && key.Matches(press, closeList) {
		p.closed = true
		return p, huh.NextField
	}
	_, cmd := p.Select.Update(msg)
	return p, cmd
}

func (p *listPicker) KeyBinds() []key.Binding {
	bindings := p.Select.KeyBinds()
	if !p.GetFiltering() {
		bindings = append(bindings, closeList)
	}
	return bindings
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
