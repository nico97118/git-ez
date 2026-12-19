// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package git

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nico97118/git-ez-go/internal/failure"
)

const defaultMarkerSize = 7

// ConflictMarkerSize reads the attributes of a conflict before the resolver
// can edit them. Paths and attribute values are delimited by NUL in Git's output.
func (c Client) ConflictMarkerSize(ctx context.Context, path string) (int, error) {
	sizes, err := c.ConflictMarkerSizes(ctx, []string{path})
	return sizes[path], err
}

// ConflictMarkerSizes reads attributes for supporting files in one Git call.
func (c Client) ConflictMarkerSizes(ctx context.Context, paths []string) (map[string]int, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	r, err := c.Checked(ctx, append([]string{"check-attr", "-z", "conflict-marker-size", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	fields := bytes.Split(r.Stdout, []byte{0})
	sizes := make(map[string]int, len(paths))
	for _, path := range paths {
		if len(fields) < 4 || string(fields[0]) != path || string(fields[1]) != "conflict-marker-size" {
			return nil, failure.New(failure.Execution, "Unexpected Git conflict marker attribute output")
		}
		size, err := strconv.Atoi(string(fields[2]))
		if err != nil || size < 1 {
			size = defaultMarkerSize
		}
		sizes[path] = size
		fields = fields[3:]
	}
	if len(fields) != 1 || len(fields[0]) != 0 {
		return nil, failure.New(failure.Execution, "Unexpected Git conflict marker attribute output")
	}
	return sizes, nil
}

// ConflictMarker identifies only the repeated symbols, never the trailing label.
type ConflictMarker struct {
	Line  int
	Token string
}

func (m ConflictMarker) separator() bool { return m.Token[0] == '=' }

// ConflictMarkers returns candidate markers in file order, with one-based lines.
func ConflictMarkers(content []byte, size int) []ConflictMarker {
	if size <= 0 {
		size = defaultMarkerSize
	}
	var markers []ConflictMarker
	number := 0
	for line := range bytes.SplitSeq(content, []byte{'\n'}) {
		number++
		if len(line) == 0 || strings.IndexByte("=<|>", line[0]) < 0 {
			continue
		}
		n := 1
		for n < len(line) && line[n] == line[0] {
			n++
		}
		// Git requires the exact separator width followed by whitespace or
		// end of line. Explicit markers retain stricter safeguards.
		marked := n >= defaultMarkerSize || (n == size && n < len(line) && line[n] == ' ')
		if line[0] == '=' {
			marked = n == size && (n == len(line) || line[n] == ' ' || line[n] == '\t' || line[n] == '\r')
		}
		if marked {
			markers = append(markers, ConflictMarker{Line: number, Token: string(line[:n])})
		}
	}
	return markers
}

// ProposalMarkers keeps explicit markers anywhere. Only ambiguous separators
// need a diff against our index entry (stage 2, or 0 for a supporting file).
func (g Client) ProposalMarkers(ctx context.Context, path string, raw []byte, size int, limit int64) ([]ConflictMarker, error) {
	markers := ConflictMarkers(raw, size)
	first := slices.IndexFunc(markers, ConflictMarker.separator)
	if first < 0 {
		return markers, nil
	}
	index, err := g.Checked(ctx, "ls-files", "--stage", "-z", "--", path)
	if err != nil {
		return nil, err
	}
	for entry, err := range IndexEntries(index.Stdout) {
		if err != nil {
			return nil, err
		}
		if entry.Path != path || (entry.Number != 0 && entry.Number != 2) {
			continue
		}
		old, err := g.Blob(ctx, path, entry.Stage, limit)
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(old, []byte(markers[first].Token)) {
			return markers, nil
		}
		before, after := string(old), string(raw)
		diff, err := g.DiffText(ctx, &before, &after)
		if err != nil {
			return nil, err
		}
		added, err := addedSeparatorLines(diff)
		if err != nil {
			return nil, err
		}
		return slices.DeleteFunc(markers, func(m ConflictMarker) bool {
			return m.separator() && !added[m.Line]
		}), nil
	}
	return markers, nil
}

// In a unified diff, only additions and context advance the new file's line.
func addedSeparatorLines(diff string) (map[int]bool, error) {
	added := make(map[int]bool)
	var line int
	for row := range strings.SplitSeq(diff, "\n") {
		switch {
		case strings.HasPrefix(row, "@@ "):
			var oldRange string
			if _, err := fmt.Sscanf(row, "@@ %s +%d", &oldRange, &line); err != nil {
				return nil, failure.New(failure.Execution, "Invalid Git diff hunk header")
			}
		case strings.HasPrefix(row, "+"), strings.HasPrefix(row, " "):
			if strings.HasPrefix(row, "+=") {
				added[line] = true
			}
			line++
		}
	}
	return added, nil
}
