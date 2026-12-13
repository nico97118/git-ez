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

	"github.com/nico97118/git-ez-go/internal/termstyle"
)

type richInput struct {
	in io.Reader
}

// Select opens a bounded terminal list with an optional inspect action per item.
// An index of -1 indicates dismissal.
func Select(ctx context.Context, in io.Reader, out io.Writer, title string, labels []string, inspectable []bool, selected int) (index int, inspect bool, err error) {
	options := make([]huh.Option[int], 0, len(labels))
	for index, label := range labels {
		options = append(options, huh.NewOption(label, index))
	}
	if len(options) == 0 {
		return -1, false, nil
	}
	field := huh.NewSelect[int]().Title(title).Options(options...).Value(&selected)
	if len(options) > 8 {
		field.Height(10)
	}
	keys := richKeys()
	keys.Select.Submit.SetHelp("enter", "summary")
	if len(labels) <= 4 {
		keys.Select.Filter.SetEnabled(false)
	}
	picker := &listPicker{Select: field, inspectable: inspectable}
	err = (richInput{in: in}).run(ctx, out, picker, keys)
	if errors.Is(err, errPromptAborted) || (err == nil && picker.closed) {
		return -1, false, nil
	}
	return selected, picker.inspect, err
}

type listPicker struct {
	*huh.Select[int]
	inspectable     []bool
	closed, inspect bool
}

var inspectList = key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "inspect"))
var closeList = key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit"))

func (p *listPicker) Update(msg tea.Msg) (huh.Model, tea.Cmd) {
	if press, ok := msg.(tea.KeyPressMsg); ok && !p.GetFiltering() {
		switch {
		case key.Matches(press, closeList):
			p.closed = true
			return p, huh.NextField
		case key.Matches(press, inspectList) && p.canInspect():
			_, cmd := p.Select.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			p.inspect = cmd != nil
			return p, cmd
		}
	}
	_, cmd := p.Select.Update(msg)
	return p, cmd
}

func (p *listPicker) KeyBinds() []key.Binding {
	bindings := p.Select.KeyBinds()
	if !p.GetFiltering() {
		if p.canInspect() {
			bindings = append(bindings, inspectList)
		}
		bindings = append(bindings, closeList)
	}
	return bindings
}

func (p *listPicker) canInspect() bool {
	index := p.GetValue().(int)
	return index >= 0 && index < len(p.inspectable) && p.inspectable[index]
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

func richTheme(dark, color bool) *huh.Styles {
	var styles *huh.Styles
	if color {
		styles = huh.ThemeCharm(dark)
	} else {
		styles = huh.ThemeBase(dark)
	}
	for _, field := range []*huh.FieldStyles{&styles.Focused, &styles.Blurred} {
		field.Title = field.Title.Bold(true)
		field.SelectSelector = field.SelectSelector.SetString("❯ ")
		field.SelectedOption = field.SelectedOption.Bold(true)
		if color {
			accent := field.Title.GetForeground()
			field.SelectSelector = field.SelectSelector.Foreground(accent)
			field.SelectedOption = field.SelectedOption.Foreground(accent)
		}
	}
	return styles
}

// Huh applies the theme again when the terminal reports its background.
// Request it when the single field gains focus, without waiting for a reply.
type richFormField struct {
	huh.Field
	color           bool
	backgroundKnown bool
}

func (f *richFormField) Focus() tea.Cmd {
	focus := f.Field.Focus()
	if f.color && !f.backgroundKnown {
		return tea.Batch(focus, tea.RequestBackgroundColor)
	}
	return focus
}

func (f *richFormField) Update(msg tea.Msg) (huh.Model, tea.Cmd) {
	if _, ok := msg.(tea.BackgroundColorMsg); ok {
		f.backgroundKnown = true
	}
	field, cmd := f.Field.Update(msg)
	f.Field = field.(huh.Field)
	return f, cmd
}

func (r richInput) run(ctx context.Context, out io.Writer, field huh.Field, keys *huh.KeyMap) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	themed := &richFormField{Field: field, color: bool(termstyle.For(out))}
	theme := huh.ThemeFunc(func(dark bool) *huh.Styles {
		return richTheme(dark, themed.color && themed.backgroundKnown)
	})
	form := huh.NewForm(huh.NewGroup(themed)).
		WithInput(r.in).
		WithOutput(out).
		WithTheme(theme).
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
