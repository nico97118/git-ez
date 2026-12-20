// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package conflictstate detects changes to tracked files and Git operation
// metadata without writing to the checkout.
package conflictstate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"syscall"

	"github.com/nico97118/git-ez-go/internal/git"
)

// Tracked catches changes that Git can hide, for example when core.fileMode
// is disabled or an index entry has the assume-unchanged bit.
type Tracked struct {
	g          git.Client
	files      map[string]*git.Fingerprint
	submodules []string
}

var controlNames = []string{"rebase-merge", "rebase-apply", "MERGE_HEAD", "MERGE_MSG", "MERGE_MODE", "MERGE_AUTOSTASH", "AUTO_MERGE", "REBASE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "ORIG_HEAD", "BISECT_START", "sequencer", "index.lock"}

// Control records Git operation metadata independently of the worktree and index.
type Control struct {
	directory string
	digests   map[string]string
}

func CaptureControl(ctx context.Context, g git.Client) (Control, error) {
	directory, err := g.GitDir(ctx)
	if err != nil {
		return Control{}, err
	}
	control := Control{directory: directory, digests: make(map[string]string, len(controlNames))}
	for _, name := range controlNames {
		source := filepath.Join(directory, name)
		digest, err := nodeDigest(source)
		if err != nil {
			return Control{}, err
		}
		control.digests[name] = digest
	}
	return control, nil
}

func (c Control) Verify() error {
	for _, name := range controlNames {
		digest, err := nodeDigest(filepath.Join(c.directory, name))
		if err != nil {
			return err
		}
		if digest != c.digests[name] {
			return fmt.Errorf("Git operation metadata changed during resolution: %s", name)
		}
	}
	return nil
}

// Track reads each tracked path once, even when it has multiple index stages.
func Track(ctx context.Context, g git.Client, index []byte) (*Tracked, error) {
	s := &Tracked{g: g, files: make(map[string]*git.Fingerprint)}
	for entry, err := range git.IndexEntries(index) {
		if err != nil {
			return nil, err
		}
		name := entry.Path
		if entry.Mode == "160000" {
			if entry.Number != 0 {
				return nil, fmt.Errorf("Submodule conflict requires manual resolution: %s", name)
			}
			s.submodules = append(s.submodules, name)
			continue
		}
		if entry.Mode != "100644" && entry.Mode != "100755" && entry.Mode != "120000" {
			return nil, fmt.Errorf("Unsupported tracked file: %s", name)
		}
		if _, seen := s.files[name]; !seen {
			fp, err := g.Fingerprint(name)
			if err != nil {
				return nil, err
			}
			s.files[name] = fp
		}
	}
	return s, s.VerifyGitlinks(ctx)
}

func (s *Tracked) Changed() ([]string, error) {
	out := []string{}
	for name, old := range s.files {
		now, err := s.g.Fingerprint(name)
		if err != nil {
			return nil, err
		}
		if !git.SameFingerprint(old, now) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (s *Tracked) VerifyGitlinks(ctx context.Context) error {
	return s.g.VerifyCleanGitlinks(ctx, s.submodules)
}

func openRegular(path string) (*os.File, error) {
	fd, e := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), path)
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("Git metadata is not a regular file")
	}
	return f, nil
}
func nodeDigest(path string) (string, error) {
	info, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return "absent", nil
	}
	if e != nil {
		return "", e
	}
	h := sha256.New()
	if info.Mode()&os.ModeSymlink != 0 {
		link, e := os.Readlink(path)
		return "link:" + link, e
	}
	if info.IsDir() {
		entries, e := os.ReadDir(path)
		if e != nil {
			return "", e
		}
		for _, entry := range entries {
			value, e := nodeDigest(filepath.Join(path, entry.Name()))
			if e != nil {
				return "", e
			}
			fmt.Fprintf(h, "%q:%q;", entry.Name(), value)
		}
	} else {
		f, e := openRegular(path)
		if e != nil {
			return "", e
		}
		_, e = io.Copy(h, f)
		_ = f.Close()
		if e != nil {
			return "", e
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
