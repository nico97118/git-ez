// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"os"
	"path/filepath"

	"github.com/nico97118/git-ez-go/internal/failure"
)

// DiffText compares captured bytes outside the checkout, without running
// external diff drivers or reading a possibly changed worktree file.
func (g Client) DiffText(ctx context.Context, before, after *string) (string, error) {
	dir, err := os.MkdirTemp("", "git-ez-diff-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	names := []string{"before", "after"}
	for i, p := range []*string{before, after} {
		if p == nil {
			names[i] = "/dev/null"
			continue
		}
		if err = os.WriteFile(filepath.Join(dir, names[i]), []byte(*p), 0600); err != nil {
			return "", err
		}
	}
	if before == nil && after == nil {
		return "", nil
	}
	g.Dir = dir
	result, err := g.Run(ctx, "diff", "--no-index", "--text", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "-U3", "--", names[0], names[1])
	if err != nil {
		return "", err
	}
	if result.ExitCode > 1 || result.ExitCode < 0 {
		return "", failure.New(failure.Execution, "Cannot compare conflict evidence")
	}
	return string(result.Stdout), nil
}
