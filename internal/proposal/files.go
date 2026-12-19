// SPDX-License-Identifier: GPL-3.0-only

// Package proposal checks worktree changes without modifying the index.
// The engine repeats these checks independently of any resolver preflight.
package proposal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

type Candidate struct {
	Path        string
	Fingerprint *git.Fingerprint
	MarkerSize  int
}

// Candidates includes every original conflict and every change relative to
// the conflict stop. Extra paths come from the tracked files at that stop.
func Candidates(ctx context.Context, g git.Client, conflicts []resolver.Conflict, baseline map[string]*git.Fingerprint, extra []string) ([]Candidate, error) {
	paths, err := g.ProposalPaths(ctx)
	if err != nil {
		return nil, err
	}
	widths := make(map[string]int, len(conflicts))
	for _, c := range conflicts {
		paths = append(paths, c.Path)
		widths[c.Path] = c.MarkerSize
	}
	forced := make(map[string]bool, len(extra))
	for _, p := range extra {
		paths = append(paths, p)
		forced[p] = true
	}
	for p := range baseline {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	var files []Candidate
	var supporting []string
	for _, p := range slices.Compact(paths) {
		fp, err := g.Fingerprint(p)
		if err != nil {
			return nil, err
		}
		width, conflict := widths[p]
		// A clean tracked path is absent from the baseline. Its deletion
		// must be included even though both map lookup and fingerprint are nil.
		if old, known := baseline[p]; known && !conflict && !forced[p] && git.SameFingerprint(old, fp) {
			continue
		}
		files = append(files, Candidate{Path: p, Fingerprint: fp, MarkerSize: width})
		if !conflict && fp != nil {
			supporting = append(supporting, p)
		}
	}
	sizes, err := g.ConflictMarkerSizes(ctx, supporting)
	if err != nil {
		return nil, err
	}
	for i, f := range files {
		if n, ok := sizes[f.Path]; ok {
			files[i].MarkerSize = n
		}
	}
	return files, nil
}

// CheckText validates the same captured bytes for agent, engine and editor.
func CheckText(ctx context.Context, g git.Client, path string, raw []byte, markerSize int, limit int64) error {
	if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return failure.New(failure.Execution, "Invalid binary or non-UTF-8 proposal: "+path)
	}
	markers, err := g.ProposalMarkers(ctx, path, raw, markerSize, limit)
	if err != nil {
		return err
	}
	if len(markers) > 0 {
		return failure.New(failure.Execution, "Unresolved conflict markers: "+path+" ("+markerDetails(markers)+")")
	}
	return nil
}

// Keep tool feedback short even for a file full of markers.
func markerDetails(markers []git.ConflictMarker) string {
	const maxShown = 8
	var details []string
	for _, marker := range markers[:min(len(markers), maxShown)] {
		token := marker.Token
		if len(token) > 32 {
			token = fmt.Sprintf("%c repeated %d times", token[0], len(token))
		}
		details = append(details, fmt.Sprintf("line %d: %s", marker.Line, token))
	}
	if len(markers) > maxShown {
		details = append(details, fmt.Sprintf("%d more", len(markers)-maxShown))
	}
	return strings.Join(details, ", ")
}

// Read returns nil for a confirmed deletion and a non-nil string for an empty file.
func (f Candidate) Read(ctx context.Context, g git.Client, limit int64) (*string, error) {
	path, err := g.SafePath(f.Path)
	if err != nil {
		return nil, err
	}
	raw, err := journal.ReadSource(path, f.Path, limit)
	if failure.IsKind(err, failure.FileSize) {
		return nil, err
	}
	if os.IsNotExist(err) && f.Fingerprint == nil {
		return nil, nil
	}
	if err != nil {
		return nil, failure.Wrap(failure.Execution, "Proposal requires bounded regular text: "+f.Path, err)
	}
	if f.Fingerprint == nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != f.Fingerprint.Hash {
		return nil, failure.New(failure.Execution, "Proposed contents changed during evidence capture: "+f.Path)
	}
	if err := CheckText(ctx, g, f.Path, raw, f.MarkerSize, limit); err != nil {
		return nil, err
	}
	text := string(raw)
	return &text, nil
}
