// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

func renderList(out io.Writer, runs []savedRun, color termstyle.Color, aligned bool) error {
	columns := [...]struct{ key, heading string }{
		{"id", "ID"},
		{"created_at", "Started"},
		{"operation", "Operation"},
		{"branch", "Branch"},
		{"status", "Status"},
		{"worktree", "Checkout"},
	}
	var header [len(columns)]string
	for i, column := range columns {
		header[i] = column.heading
	}
	// The final checkout column wraps without contributing to table padding.
	var widths [len(columns) - 1]int
	cells := func(run savedRun) [len(columns)]string {
		var row [len(columns)]string
		for i, column := range columns {
			row[i] = review.SafeText(text(run.data[column.key]))
			if aligned {
				row[i] = strings.ReplaceAll(row[i], "\n", `\n`)
			}
		}
		return row
	}
	if aligned {
		for i := range widths {
			widths[i] = len(header[i])
		}
		for _, run := range runs {
			row := cells(run)
			for i := range widths {
				widths[i] = max(widths[i], utf8.RuneCountInString(row[i]))
			}
		}
	}
	line := func(row [len(columns)]string, heading bool) error {
		var parts [len(columns)]string
		for i, cell := range row {
			part := cell
			if !heading && columns[i].key == "status" {
				part = color.Text(statusStyle(cell), cell)
			}
			if aligned && i < len(widths) {
				part += strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell))
			}
			parts[i] = part
		}
		text := strings.Join(parts[:], "  ")
		if heading {
			text = color.Text(termstyle.Heading, text)
		}
		_, err := fmt.Fprintln(out, text)
		return err
	}
	if err := line(header, true); err != nil {
		return err
	}
	for _, run := range runs {
		if err := line(cells(run), false); err != nil {
			return err
		}
	}
	return nil
}
