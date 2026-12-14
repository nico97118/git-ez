// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

// Browse returns to the selected audit after displaying its report.
func Browse(ctx context.Context, g git.Client, in io.Reader, out io.Writer, show func(string, string) (bool, error)) error {
	runs, err := discover(ctx, g, out, true)
	if err != nil {
		return err
	}
	if len(runs) == 0 {
		_, err := fmt.Fprintln(out, "No audit runs found.")
		return err
	}
	labels := make([]string, 0, len(runs))
	inspectable := make([]bool, 0, len(runs))
	for _, run := range runs {
		inspectable = append(inspectable, !run.nativeOnly)
		data := run.data
		started := text(data["created_at"])
		if instant, err := time.Parse(time.RFC3339Nano, started); err == nil {
			started = instant.Format("2006-01-02 15:04 -0700")
		}
		label := fmt.Sprintf("%s · %s · %s · %.8s · %s", started, text(data["operation"]),
			text(data["status"]), text(data["id"]), text(data["branch"]))
		label += fmt.Sprintf(" · %v conflicts", data["conflict_count"])
		labels = append(labels, review.SafeText(strings.ReplaceAll(label, "\n", `
`)))
	}
	selected := 0
	for {
		index, action, err := review.Select(ctx, in, out, "Select an audit", labels, selected,
			review.Shortcut{Key: "i", Action: "inspect", Enabled: func(i int) bool { return i >= 0 && i < len(inspectable) && inspectable[i] }},
			review.Shortcut{Key: "c", Action: "conflicts", Enabled: func(i int) bool { return i >= 0 && i < len(runs) && runs[i].data["conflict_count"] != 0 }})
		if err != nil || index < 0 || action == "quit" {
			return err
		}
		selected = index
		quit, err := show(text(runs[index].data["id"]), action)
		if err != nil || quit {
			return err
		}
	}
}

// ListJSON exposes only the compact discovery fields, including native runs.
// Keep damaged-record warnings on stderr, outside the JSON document.
func ListJSON(ctx context.Context, g git.Client, warnings, out io.Writer) error {
	runs, err := discover(ctx, g, warnings, true)
	if err != nil {
		return err
	}
	items := make([]fields, 0, len(runs))
	for _, run := range runs {
		row := pick(run.data, "id", "created_at", "operation", "branch", "status", "worktree", "conflict_count")
		row["has_journal"] = !run.nativeOnly
		items = append(items, row)
	}
	return json.NewEncoder(out).Encode(fields{"schema_version": 1, "runs": items})
}

func renderList(out io.Writer, runs []savedRun, color termstyle.Color, aligned bool) error {
	columns := [...]struct{ key, heading string }{
		{"id", "ID"},
		{"created_at", "Started"},
		{"operation", "Operation"},
		{"branch", "Branch"},
		{"status", "Status"},
		{"conflict_count", "Conflicts"},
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
