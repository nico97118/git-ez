// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"slices"

	"github.com/nico97118/git-ez-go/internal/failure"
)

type IndexHint struct {
	AssumeUnchanged bool
	SkipWorktree    bool
}

func (c Client) IndexHints(ctx context.Context, paths ...string) (map[string]IndexHint, error) {
	result, err := c.Checked(ctx, append([]string{"ls-files", "-v", "-z", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	hints := make(map[string]IndexHint)
	for entry := range bytes.SplitSeq(result.Stdout, []byte{0}) {
		if len(entry) < 3 {
			continue
		}
		tag := entry[0]
		hint := IndexHint{AssumeUnchanged: tag >= 'a' && tag <= 'z', SkipWorktree: tag == 'S' || tag == 's'}
		if hint.AssumeUnchanged || hint.SkipWorktree {
			hints[string(entry[2:])] = hint
		}
	}
	return hints, nil
}

// ProposalPaths includes tracked paths whose index hints can hide worktree edits.
// Callers compare their contents against the snapshot taken at the conflict stop.
func (c Client) ProposalPaths(ctx context.Context) ([]string, error) {
	diff, err := c.Checked(ctx, "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-only", "-z", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	untracked, err := c.Checked(ctx, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	paths, err := Paths(append(diff.Stdout, untracked.Stdout...))
	if err != nil {
		return nil, err
	}
	hints, err := c.IndexHints(ctx)
	if err != nil {
		return nil, err
	}
	for path := range hints {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

type Fingerprint struct {
	Mode os.FileMode `json:"mode"`
	Hash string      `json:"sha256"`
}

func SameFingerprint(a, b *Fingerprint) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// Fingerprint identifies regular files and opaque symlinks. Link targets are
// never opened. Eligibility for edits is checked separately with SafePath.
func (c Client) Fingerprint(name string) (*Fingerprint, error) {
	path, err := c.safePath(name, true)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return nil, err
		}
		digest := sha256.Sum256([]byte(target))
		return &Fingerprint{Mode: os.ModeSymlink, Hash: hex.EncodeToString(digest[:])}, nil
	}
	if !info.Mode().IsRegular() {
		return nil, failure.New(failure.Execution, "Changed file is not regular text: "+name)
	}
	f, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil {
		return nil, err
	}
	digest := sha256.New()
	if _, err = io.Copy(digest, f); err != nil {
		return nil, err
	}
	return &Fingerprint{Mode: actual.Mode().Perm(), Hash: hex.EncodeToString(digest.Sum(nil))}, nil
}
