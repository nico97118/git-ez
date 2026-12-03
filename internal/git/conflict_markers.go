// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package git

import (
	"bytes"
	"context"
	"strconv"

	"github.com/nico97118/git-ez-go/internal/failure"
)

const defaultMarkerSize = 7

// ConflictMarkerSize reads the attributes of a conflict before the resolver
// can edit them. Paths and attribute values are delimited by NUL in Git's output.
func (c Client) ConflictMarkerSize(ctx context.Context, path string) (int, error) {
	r, err := c.Checked(ctx, "check-attr", "-z", "conflict-marker-size", "--", path)
	if err != nil {
		return 0, err
	}
	fields := bytes.Split(r.Stdout, []byte{0})
	if len(fields) != 4 || string(fields[0]) != path || string(fields[1]) != "conflict-marker-size" || len(fields[3]) != 0 {
		return 0, failure.New(failure.Execution, "Unexpected Git conflict marker attribute output")
	}
	size, err := strconv.Atoi(string(fields[2]))
	if err != nil || size < 1 {
		return defaultMarkerSize, nil
	}
	return size, nil
}

// HasConflictMarkers also recognizes standard markers in rewritten content.
// For shorter widths, recognize labeled markers only: a short bare separator
// such as === can legitimately be part of the text.
func HasConflictMarkers(content []byte, size int) bool {
	for len(content) > 0 {
		line, rest, _ := bytes.Cut(content, []byte{'\n'})
		content = rest
		if len(line) == 0 {
			continue
		}
		switch line[0] {
		case '<', '|', '=', '>':
			n := 1
			for n < len(line) && line[n] == line[0] {
				n++
			}
			if n >= defaultMarkerSize {
				return true
			}
			if size > 0 && n == size && line[0] != '=' && n < len(line) && line[n] == ' ' {
				return true
			}
		}
	}
	return false
}
