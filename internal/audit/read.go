// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package audit consults saved intervention evidence without model configuration,
// provider initialization, worktree mutation or framework message deserialization.
package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

const metadataLimit = journal.MetadataLimit

type savedRun struct {
	nativeOnly bool
	directory  string
	data       map[string]any
}

func openRoot(path string) (*os.Root, error) {
	absolute, e := filepath.Abs(path)
	if e != nil {
		return nil, e
	}
	// macOS exposes temporary directories through fixed system aliases.
	// Normalize only their expected targets and still walk every component.
	if runtime.GOOS == "darwin" {
		first, _, _ := strings.Cut(strings.TrimPrefix(absolute, "/"), "/")
		if first == "tmp" || first == "var" {
			alias := "/" + first
			if target, err := os.Readlink(alias); err == nil && (target == "private/"+first || target == "/private/"+first) {
				absolute = "/private" + absolute
			}
		}
	}
	root, e := os.OpenRoot("/")
	if e != nil {
		return nil, e
	}
	for _, part := range strings.Split(strings.TrimPrefix(absolute, "/"), "/") {
		if part == "" {
			continue
		}
		info, e := root.Lstat(part)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			root.Close()
			return nil, fmt.Errorf("Audit path must contain real directories")
		}
		next, e := root.OpenRoot(part)
		root.Close()
		if e != nil {
			return nil, e
		}
		root = next
	}
	return root, nil
}

// source is either a held directory root or a validated ZIP directory.
type source interface{ FS() fs.FS }

func read(root source, name string, limit int64) ([]byte, error) {
	f, err := openArtifact(root, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || limit < 0 || (limit > 0 && info.Size() > limit) {
		return nil, fmt.Errorf("Evidence is not bounded regular data")
	}
	if limit == 0 {
		return nil, nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("Evidence exceeds read limit")
	}
	return raw, err
}

func decodeRun(directory string) (savedRun, error) {
	root, e := openRoot(directory)
	if e != nil {
		return savedRun{}, e
	}
	defer root.Close()
	return readManifest(root, directory)
}

func readManifest(root source, directory string) (savedRun, error) {
	raw, e := read(root, "run.json", metadataLimit)
	if e != nil {
		return savedRun{}, e
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var data map[string]any
	if e = decoder.Decode(&data); e != nil {
		return savedRun{}, e
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return savedRun{}, fmt.Errorf("Trailing journal data")
	}
	if data["layout"] != journal.AuditLayout {
		return savedRun{}, fmt.Errorf("Unsupported audit layout (expected %s)", journal.AuditLayout)
	}
	if data["schema_version"] != json.Number("4") {
		return savedRun{}, fmt.Errorf("Unsupported journal schema")
	}
	for _, key := range []string{"id", "created_at", "operation", "branch", "status"} {
		if value, ok := data[key].(string); !ok || len(value) > 8192 {
			return savedRun{}, fmt.Errorf("Invalid journal field: %s", key)
		}
	}
	for _, key := range []string{"worktree", "target"} {
		if value, ok := data[key].(string); ok && len(value) > 8192 {
			return savedRun{}, fmt.Errorf("Invalid journal summary field: %s", key)
		}
	}
	if _, ok := data["conflicts"].([]any); !ok {
		return savedRun{}, fmt.Errorf("Invalid conflict collection")
	}
	for _, key := range []string{"reviews", "sessions"} {
		if value, present := data[key]; present {
			if _, ok := value.([]any); !ok {
				return savedRun{}, fmt.Errorf("Invalid %s collection", key)
			}
		}
	}
	if _, ok := data["integrated"].(bool); !ok {
		return savedRun{}, fmt.Errorf("Invalid integration status")
	}
	return savedRun{directory: directory, data: data}, nil
}
func discover(ctx context.Context, g git.Client, warnings io.Writer, includeNative bool) ([]savedRun, error) {
	gitdir, e := g.GitDir(ctx)
	if e != nil {
		return nil, e
	}
	path := journal.AuditDir(gitdir, "")
	if _, e = os.Lstat(path); os.IsNotExist(e) {
		return nil, nil
	}
	root, e := openRoot(path)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	dir, e := root.Open(".")
	if e != nil {
		return nil, e
	}
	defer dir.Close()
	entries, e := dir.ReadDir(10001)
	if e != nil && e != io.EOF {
		return nil, e
	}
	if len(entries) > 10000 {
		return nil, fmt.Errorf("Audit discovery limit exceeded; use --path for a specific run")
	}
	runs := []savedRun{}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		directory := filepath.Join(path, entry.Name())
		if journal.IsExecutionID(entry.Name()) {
			report, err := loadExecution(gitdir, entry.Name())
			if errors.Is(err, errReportVersion) {
				continue
			}
			// A journal can precede its report. Keep it discoverable even if
			// the published report is damaged.
			if err != nil && !os.IsNotExist(err) && warnings != nil {
				fmt.Fprintln(warnings, "Warning: unreadable execution report:", entry.Name())
			}
			if err == nil && archived(report) {
				idx := report.Index
				if idx == nil || idx.Count < 0 || len(idx.Created) > 8192 || len(idx.Branch) > 8192 || len(idx.Status) > 8192 {
					if warnings != nil {
						fmt.Fprintln(warnings, "Warning: invalid archive index:", entry.Name())
					}
					continue
				}
				runs = append(runs, savedRun{directory: directory, data: fields{
					"id": entry.Name(), "created_at": idx.Created, "operation": report.Summary.Operation.Type, "branch": idx.Branch, "status": idx.Status, "worktree": report.Worktree, "conflict_count": idx.Count,
				}})
				continue
			}
			if err == nil && includeNative && report.AuditPath == nil {
				runs = append(runs, savedRun{nativeOnly: true, directory: directory, data: map[string]any{
					"id": report.Summary.ExecutionID, "created_at": report.Summary.Timing.StartedAt.Format(time.RFC3339Nano),
					"operation": report.Summary.Operation.Type, "branch": "-", "status": report.Summary.Outcome.Status,
					"worktree": report.Worktree, "conflict_count": 0,
				}})
				continue
			}
		}
		run, e := decodeRun(directory)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || run.data["id"] != entry.Name() {
			if warnings != nil {
				fmt.Fprintln(warnings, review.SafeText("Warning: unreadable journal: "+directory))
			}
			continue
		}
		summary := map[string]any{"conflict_count": len(array(run.data["conflicts"]))}
		for _, key := range []string{"id", "created_at", "operation", "branch", "status", "worktree", "target"} {
			summary[key] = run.data[key]
		}
		run.data = summary
		runs = append(runs, run)
	}
	sort.Slice(runs, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339Nano, text(runs[i].data["created_at"]))
		b, _ := time.Parse(time.RFC3339Nano, text(runs[j].data["created_at"]))
		if a.Equal(b) {
			return text(runs[i].data["id"]) > text(runs[j].data["id"])
		}
		return a.After(b)
	})
	return runs, nil
}

// ConsultTo renders into out and selects formatting for the final destination,
// which may differ from out when the CLI spools through a pager.
func ConsultTo(ctx context.Context, g git.Client, action string, id, path *string, verbose bool, warnings, out, destination io.Writer) error {
	if out == nil {
		return fmt.Errorf("Audit output is required")
	}
	if action != "list" {
		run, err := selectRun(ctx, g, id, path, warnings)
		if err != nil {
			return err
		}
		return renderTo(run, verbose, out, termstyle.For(destination))
	}
	runs, e := discover(ctx, g, warnings, true)
	if e != nil {
		return e
	}
	if len(runs) == 0 {
		_, e = io.WriteString(out, "No audit runs found.\n")
		return e
	}
	return renderList(out, runs, termstyle.For(destination), termstyle.IsTTY(destination))
}

func selectRun(ctx context.Context, g git.Client, id, path *string, warnings io.Writer) (savedRun, error) {
	if path != nil {
		canonical, err := filepath.EvalSymlinks(*path)
		if err != nil {
			return savedRun{}, err
		}
		return decodeRun(canonical)
	}
	if id != nil && journal.IsExecutionID(*id) {
		gitdir, err := g.GitDir(ctx)
		if err != nil {
			return savedRun{}, err
		}
		run, err := decodeRun(journal.AuditDir(gitdir, *id))
		if err != nil {
			return savedRun{}, err
		}
		if run.data["id"] != *id {
			return savedRun{}, fmt.Errorf("Audit run identifier mismatch")
		}
		return run, nil
	}
	runs, err := discover(ctx, g, warnings, false)
	if err != nil {
		return savedRun{}, err
	}
	var matches []savedRun
	for _, run := range runs {
		if id == nil || strings.HasPrefix(text(run.data["id"]), *id) {
			matches = append(matches, run)
		}
	}
	if len(matches) == 0 {
		return savedRun{}, fmt.Errorf("No matching audit run found")
	}
	if id != nil && len(matches) > 1 {
		return savedRun{}, fmt.Errorf("Ambiguous audit run identifier; use a longer prefix")
	}
	return decodeRun(matches[0].directory)
}
func text(value any) string {
	if value == nil {
		return "unavailable"
	}
	if s, ok := value.(string); ok {
		return s
	}
	raw, e := json.Marshal(value)
	if e != nil {
		return "invalid"
	}
	return string(raw)
}

// openArtifact resolves only real directories and a regular leaf under the held
// root. Content is streamed; its size is not an admission policy.
func openArtifact(src source, name string) (fs.File, error) {
	if a, ok := src.(*archiveSource); ok {
		return a.open(name)
	}
	root := src.(*os.Root)
	if name == "" || filepath.IsAbs(name) {
		return nil, fmt.Errorf("Unsafe artifact path")
	}
	parts := strings.Split(filepath.ToSlash(name), "/")
	current := root
	var opened []*os.Root
	defer func() {
		for _, r := range opened {
			r.Close()
		}
	}()
	for i, part := range parts {
		if part == "" || part == "." || part == ".." {
			return nil, fmt.Errorf("Unsafe artifact path")
		}
		if i == len(parts)-1 {
			file, e := current.OpenFile(part, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
			if e != nil {
				return nil, e
			}
			info, e := file.Stat()
			if e != nil || !info.Mode().IsRegular() {
				file.Close()
				return nil, fmt.Errorf("Artifact must be regular")
			}
			return file, nil
		}
		info, e := current.Lstat(part)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("Unsafe artifact parent")
		}
		next, e := current.OpenRoot(part)
		if e != nil {
			return nil, e
		}
		opened = append(opened, next)
		current = next
	}
	return nil, fmt.Errorf("Invalid artifact")
}
