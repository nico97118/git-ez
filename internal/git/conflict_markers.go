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
