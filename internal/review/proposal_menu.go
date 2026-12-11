// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package review

import (
	"context"
	"fmt"
	"io"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/nico97118/git-ez-go/internal/termstyle"
)

const inspectConflict ProposalDecision = "inspect_conflict"

type proposalAction struct {
	decision ProposalDecision
	label    string
}

type proposalMenu struct {
	*huh.Note
	color           termstyle.Color
	files           []string
	editable        []bool
	conflictContext []bool
	actions         []proposalAction
	file            int
	action          int
	actionFocus     bool
	decision        ProposalDecision
	width           int
	height          int
}

func (r richInput) reviewProposal(ctx context.Context, out io.Writer, p Proposal) (string, string, error) {
	confidenceLabel := "Model-reported confidence"
	if p.UserEdited {
		confidenceLabel = "Model-reported confidence (before user edits)"
	}
	if _, err := fmt.Fprintf(out, "\n%s\n\n%s\n%s\n\n%s: %.0f%%\n",
		p.Color.Text(termstyle.Heading, p.Heading), p.Color.Text(termstyle.Heading, "Model summary"),
		SafeText(p.Summary), confidenceLabel, p.Confidence*100); err != nil {
		return "", "", err
	}
	if err := writeRichValidation(out, p); err != nil {
		return "", "", err
	}

	menu := &proposalMenu{Note: huh.NewNote(), color: p.Color, actionFocus: true}
	for _, file := range p.Files {
		menu.files = append(menu.files, formatProposalFile(file, p.Color))
		menu.editable = append(menu.editable, file.Editable && p.Edit != nil)
		menu.conflictContext = append(menu.conflictContext, file.ConflictContext && p.InspectConflict != nil)
	}
	menu.files = append(menu.files, "All files")
	menu.editable = append(menu.editable, false)
	menu.conflictContext = append(menu.conflictContext, false)
	if p.UserEdited {
		menu.file = p.EditedFile
		menu.actionFocus = false
	}
	if !p.ValidationFailed {
		label := "Accept proposal"
		if p.StageOnly {
			label = "Accept and stage"
		}
		menu.actions = append(menu.actions, proposalAction{ProposalAccept, label})
	}
	menu.actions = append(menu.actions, proposalAction{ProposalRevise, "Revise with feedback"}, proposalAction{ProposalStop, "Stop assistance"})

	for {
		menu.decision = ""
		if err := r.run(ctx, out, menu, richKeys()); err != nil {
			return "", "", err
		}
		switch menu.decision {
		case "":
			index := menu.file
			if index == len(p.Files) {
				index = -1
			}
			if err := p.Inspect(ctx, out, index); err != nil {
				return "", "", err
			}
		case inspectConflict:
			if err := p.InspectConflict(ctx, out, menu.file); err != nil {
				return "", "", err
			}
		case ProposalEdit:
			changed, err := p.Edit(ctx, out, menu.file)
			if err != nil || changed {
				return string(ProposalEdit), "", err
			}
		case ProposalRevise:
			feedback, err := r.prompt(ctx, out, "Revision feedback:")
			if err != nil || feedback != "" {
				return string(ProposalRevise), feedback, err
			}
		default:
			return string(menu.decision), "", nil
		}
	}
}

// The form owns terminal setup and restoration. Both focus zones belong to
// this field so switching between them never submits the proposal.
func (m *proposalMenu) Update(message tea.Msg) (huh.Model, tea.Cmd) {
	event, ok := message.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch event.String() {
	case "tab", "shift+tab":
		m.actionFocus = !m.actionFocus
	case "up", "k":
		if !m.actionFocus {
			m.file = max(0, m.file-1)
		}
	case "down", "j":
		if !m.actionFocus {
			m.file = min(len(m.files)-1, m.file+1)
		}
	case "left", "h":
		if m.actionFocus {
			m.action = max(0, m.action-1)
		}
	case "right", "l":
		if m.actionFocus {
			m.action = min(len(m.actions)-1, m.action+1)
		}
	case "c":
		if !m.actionFocus && m.conflictContext[m.file] {
			m.decision = inspectConflict
			return m, huh.NextField
		}
	case "e":
		if !m.actionFocus && m.editable[m.file] {
			m.decision = ProposalEdit
			return m, huh.NextField
		}
	case "v":
		if !m.actionFocus {
			return m, huh.NextField
		}
	case "enter":
		if m.actionFocus {
			m.decision = m.actions[m.action].decision
		}
		return m, huh.NextField
	}
	return m, nil
}

func (m *proposalMenu) View() string {
	var view strings.Builder
	fmt.Fprintln(&view, m.color.Text(termstyle.Heading, "Proposed files"))
	rows := min(8, len(m.files))
	if m.height > 0 {
		rows = min(rows, max(1, m.height-10))
	}
	start := min(max(0, m.file-rows+1), len(m.files)-rows)
	for index := start; index < start+rows; index++ {
		cursor := "  "
		if index == m.file {
			cursor = "› "
			if !m.actionFocus {
				cursor = "❯ "
			}
		}
		fmt.Fprintln(&view, cursor+m.files[index])
	}
	if rows < len(m.files) {
		fmt.Fprintf(&view, "  %d of %d\n", m.file+1, len(m.files))
	}
	fmt.Fprintln(&view, "\n"+m.color.Text(termstyle.Heading, "Review actions"))
	width := m.width
	if width <= 0 {
		width = 80
	}
	column := 0
	for index, action := range m.actions {
		label := "[ " + action.label + " ]"
		if index == m.action && m.actionFocus {
			label = "❯ " + m.color.Text(termstyle.Heading, label)
		}
		size := lipgloss.Width(label)
		if column > 0 && column+2+size > width {
			fmt.Fprintln(&view)
			column = 0
		}
		if column > 0 {
			view.WriteString("  ")
			column += 2
		}
		view.WriteString(label)
		column += size
	}
	if m.actionFocus {
		view.WriteString("\n\n←/→ Move · Enter Confirm · Tab Files")
	} else {
		view.WriteString("\n\n↑/↓ Move · Enter/v View diff")
		if m.editable[m.file] {
			view.WriteString(" · e Edit")
		}
		if m.conflictContext[m.file] {
			view.WriteString(" · c Context")
		}
		view.WriteString(" · Tab Actions")
	}
	return view.String()
}

func (m *proposalMenu) Skip() bool              { return false }
func (m *proposalMenu) KeyBinds() []key.Binding { return nil }

func (m *proposalMenu) WithWidth(width int) huh.Field {
	m.width = width
	return m
}

func (m *proposalMenu) WithHeight(height int) huh.Field {
	m.height = height
	return m
}
