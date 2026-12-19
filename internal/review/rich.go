// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package review

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/nico97118/git-ez-go/internal/termstyle"
)

type richInput struct {
	in io.Reader
}

// Shortcut adds an action to a list. A nil Enabled allows it on every row.
type Shortcut struct {
	Key, Action string
	Enabled     func(int) bool
}

// Select returns the selected row and action. Escape returns to the parent.
func Select(ctx context.Context, in io.Reader, out io.Writer, title string, labels []string, selected int, shortcuts ...Shortcut) (int, string, error) {
	options := make([]huh.Option[int], 0, len(labels))
	for index, label := range labels {
		options = append(options, huh.NewOption(label, index))
	}
	if len(options) == 0 {
		return -1, "back", nil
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
	picker := &listPicker{Select: field, shortcuts: shortcuts, action: "summary"}
	err := (richInput{in: in}).run(ctx, out, picker, keys)
	if errors.Is(err, errPromptAborted) {
		return -1, "quit", nil
	}
	return selected, picker.action, err
}

type listPicker struct {
	*huh.Select[int]
	shortcuts []Shortcut
	action    string
}

func (p *listPicker) available() []Shortcut {
	index := p.GetValue().(int)
	var keys []Shortcut
	for _, s := range p.shortcuts {
		if s.Enabled == nil || s.Enabled(index) {
			keys = append(keys, s)
		}
	}
	return append(keys, Shortcut{Key: "q", Action: "quit"})
}

func (p *listPicker) Update(msg tea.Msg) (huh.Model, tea.Cmd) {
	if press, ok := msg.(tea.KeyPressMsg); ok && !p.GetFiltering() {
		for _, s := range p.available() {
			if press.String() != s.Key {
				continue
			}
			if s.Action == "quit" || s.Action == "back" {
				p.action = s.Action
				return p, huh.NextField
			}
			_, cmd := p.Select.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			if cmd != nil {
				p.action = s.Action
			}
			return p, cmd
		}
	}
	_, cmd := p.Select.Update(msg)
	return p, cmd
}
func (p *listPicker) KeyBinds() []key.Binding {
	bindings := p.Select.KeyBinds()
	if !p.GetFiltering() {
		for _, s := range p.available() {
			bindings = append(bindings, key.NewBinding(key.WithKeys(s.Key), key.WithHelp(s.Key, s.Action)))
		}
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

func (r richInput) pauseAfterLogs(ctx context.Context, out io.Writer) error {
	// A check can finish without a trailing newline.
	if _, err := fmt.Fprintln(out); err != nil {
		return err
	}
	keys := richKeys()
	keys.Note.Submit.SetHelp("any key", "return to review")
	return r.run(ctx, out, huh.NewNote().Title(endOfLogs), keys)
}

func richKeys() *huh.KeyMap {
	keys := huh.NewDefaultKeyMap()
	keys.Quit.SetKeys("ctrl+c", "ctrl+d")
	keys.Select.Submit.SetHelp("enter", "select")
	keys.Text.Submit.SetHelp("enter", "send")
	return keys
}

func richTheme(dark, color bool) *huh.Styles {
	styles := huh.ThemeBase(dark)
	accent := lipgloss.LightDark(dark)(lipgloss.Color("#006879"), lipgloss.Color("#65D5E8"))
	for _, field := range []*huh.FieldStyles{&styles.Focused, &styles.Blurred} {
		field.Title = field.Title.Bold(true)
		field.NoteTitle = field.NoteTitle.Bold(true)
		field.SelectSelector = field.SelectSelector.SetString("❯ ")
		field.SelectedOption = field.SelectedOption.Bold(true)
		if color {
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
