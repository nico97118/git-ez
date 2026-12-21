// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package git delegates repository semantics to the native Git executable.
package git

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/process"
)

// ControlFileLimit bounds Git metadata independently of working tree contents.
const ControlFileLimit = 10_000_000

type Client struct {
	Dir string
	Env []string
}

func New(directory string) (Client, error) {
	if directory == "" {
		directory = "."
	}
	// Resolve before Abs: lexical cleaning would erase symlink/.. semantics.
	p, e := filepath.EvalSymlinks(directory)
	if e != nil {
		return Client{}, e
	}
	p, e = filepath.Abs(p)
	if e != nil {
		return Client{}, e
	}
	return Client{Dir: p}, nil
}
func (c Client) environment(assisted bool) []string {
	base := c.Env
	if base == nil {
		base = os.Environ()
	}
	return Environment(base, assisted)
}

// Environment only removes checkout-redirection settings. Native Git config,
// identities, hooks, signing and transport settings remain the caller's.
func Environment(base []string, assisted bool) []string {
	out := make([]string, 0, len(base)+3)
	for _, entry := range base {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX":
			continue
		}
		if assisted && (key == "GIT_TERMINAL_PROMPT" || key == "GIT_EDITOR" || key == "GIT_SEQUENCE_EDITOR") {
			continue
		}
		out = append(out, entry)
	}
	if assisted {
		out = append(out, "GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true", "GIT_SEQUENCE_EDITOR=true")
	}
	return out
}
func (c Client) Run(ctx context.Context, args ...string) (process.Result, error) {
	return c.RunWithFiles(ctx, nil, "", args...)
}

// RunWithFiles scopes the capture-only sequence editor and inherited descriptors
// to this invocation. os/exec exposes ExtraFiles at descriptors 3, 4, ... .
func (c Client) RunWithFiles(ctx context.Context, files []*os.File, sequenceEditor string, args ...string) (process.Result, error) {
	return c.RunWithFilesStreams(ctx, files, sequenceEditor, nil, nil, args...)
}

// RunWithFilesStreams mirrors native output while retaining the engine capture.
func (c Client) RunWithFilesStreams(ctx context.Context, files []*os.File, sequenceEditor string, out, diagnostics io.Writer, args ...string) (process.Result, error) {
	return c.RunWithEditors(ctx, files, sequenceEditor, "", out, diagnostics, args...)
}

// RunWithEditors scopes editor overrides to this Git subprocess.
func (c Client) RunWithEditors(ctx context.Context, files []*os.File, sequenceEditor, commitEditor string, out, diagnostics io.Writer, args ...string) (process.Result, error) {
	env := c.environment(true)
	for i, entry := range env {
		if sequenceEditor != "" && strings.HasPrefix(entry, "GIT_SEQUENCE_EDITOR=") {
			env[i] = "GIT_SEQUENCE_EDITOR=" + sequenceEditor
		}
		if commitEditor != "" && strings.HasPrefix(entry, "GIT_EDITOR=") {
			env[i] = "GIT_EDITOR=" + commitEditor
		}
	}
	argv := append([]string{"git", "--literal-pathspecs", "-c", "merge.conflictStyle=diff3"}, args...)
	// Native Git retains its process-group semantics, including hooks. Owned
	// agent/check subprocess groups are a separate explicit process.Run mode.
	request := process.Request{Args: argv, Dir: c.Dir, Env: env, ExtraFiles: files, Foreground: true}
	// Only the Git process that acquired index.lock can safely remove it.
	request.InterruptFirst = len(args) > 0 && (args[0] == "add" || args[0] == "update-index")
	if out == nil && diagnostics == nil {
		return process.Run(ctx, request)
	}
	var stdout, stderr streamCapture
	ow, ew := io.Writer(&stdout), io.Writer(&stderr)
	if out != nil {
		ow = io.MultiWriter(out, &stdout)
	}
	if diagnostics != nil {
		ew = io.MultiWriter(diagnostics, &stderr)
	}
	request.Stdout, request.Stderr = ow, ew
	result, err := process.Run(ctx, request)
	result.Stdout, result.Stderr = stdout.snapshot(), stderr.snapshot()
	return result, err
}

// A cleanup-uncertain process may still own a pipe writer when Run returns.
// Snapshot captures without racing those writers or assuming they have stopped.
type streamCapture struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (c *streamCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buffer.Write(p)
}
func (c *streamCapture) snapshot() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.buffer.Bytes()...)
}

func (c Client) Checked(ctx context.Context, args ...string) (process.Result, error) {
	r, e := c.Run(ctx, args...)
	if e != nil {
		return r, e
	}
	if r.ExitCode != 0 {
		op := "command"
		if len(args) > 0 {
			op = args[0]
		}
		return r, failure.New(failure.Execution, "Git "+op+" failed: "+strings.TrimSpace(strings.ToValidUTF8(string(r.Stderr), "�")))
	}
	return r, nil
}
func (c Client) Text(ctx context.Context, args ...string) (string, error) {
	return checkedText(c.Checked(ctx, args...))
}

func checkedText(r process.Result, e error) (string, error) {
	if e != nil {
		return "", e
	}
	if !utf8.Valid(r.Stdout) {
		return "", failure.New(failure.Execution, "Git returned non-UTF-8 text")
	}
	return strings.TrimSpace(string(r.Stdout)), nil
}

// AutoMergeTree reads the tree named by Git's AUTO_MERGE root ref.
func (c Client) AutoMergeTree(ctx context.Context) (oid string, found bool, err error) {
	// With ambiguity warnings disabled, rev-parse reports the first match
	// using Git's precedence. A root ref takes precedence over branches and tags.
	r, err := c.Run(ctx, "-c", "core.warnAmbiguousRefs=false", "rev-parse", "--verify", "--quiet", "--symbolic-full-name", "AUTO_MERGE")
	if err != nil {
		return "", false, err
	}
	if r.ExitCode == 1 && len(r.Stderr) == 0 {
		return "", false, nil
	}
	if r.ExitCode != 0 {
		return "", false, failure.New(failure.Execution, "Cannot resolve Git AUTO_MERGE: "+strings.TrimSpace(strings.ToValidUTF8(string(r.Stderr), "�")))
	}
	if strings.TrimSpace(string(r.Stdout)) != "AUTO_MERGE" {
		return "", false, nil
	}
	oid, err = c.Text(ctx, "rev-parse", "--verify", "AUTO_MERGE^{tree}")
	return oid, err == nil, err
}

// HasConflictEvidence covers both sides of staging for --record-conflict.
func (c Client) HasConflictEvidence(ctx context.Context) (bool, error) {
	conflicts, err := c.Conflicts(ctx)
	if err != nil || len(conflicts) > 0 {
		return len(conflicts) > 0, err
	}
	r, err := c.Checked(ctx, "ls-files", "--resolve-undo", "-z")
	return len(r.Stdout) > 0, err
}

// DiffColor resolves color.diff and its color.ui fallback with Git's own rules.
func (c Client) DiffColor(ctx context.Context, stdoutIsTTY bool) (bool, error) {
	// The caller supplies the effective terminal state, including color.pager.
	c.Env = append(c.environment(false), "GIT_PAGER_IN_USE=false")
	result, err := c.Text(ctx, "config", "--get-colorbool", "color.diff", strconv.FormatBool(stdoutIsTTY))
	return result == "true", err
}

func (c Client) Foreground(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, args ...string) (process.Result, error) {
	return process.Run(ctx, process.Request{Args: append([]string{"git"}, args...), Dir: c.Dir, Env: c.environment(false), Stdin: stdin, Stdout: stdout, Stderr: stderr, Foreground: true})
}

// DecodePath removes only Git's output delimiter. Whitespace, including a
// preceding newline, can be part of the actual filesystem name.
func DecodePath(raw []byte) (string, error) {
	if !utf8.Valid(raw) {
		return "", failure.New(failure.Execution, "Git returned a non-UTF-8 path")
	}
	return strings.TrimSuffix(string(raw), "\n"), nil
}

func (c Client) RevParsePath(ctx context.Context, args ...string) (string, error) {
	r, err := c.Checked(ctx, append([]string{"rev-parse"}, args...)...)
	if err != nil {
		return "", err
	}
	return DecodePath(r.Stdout)
}

func (c Client) Root(ctx context.Context) (Client, error) {
	r, e := c.Run(ctx, "rev-parse", "--show-toplevel")
	if e != nil {
		return Client{}, e
	}
	if r.ExitCode != 0 {
		// Keep Git's explanation for missing, bare or untrusted worktrees.
		return Client{}, failure.New(failure.Precondition, strings.TrimSpace(string(r.Stderr)))
	}
	root, e := DecodePath(r.Stdout)
	if e != nil {
		return Client{}, e
	}
	other, e := New(root)
	if e != nil {
		return Client{}, e
	}
	if c.Env != nil {
		other.Env = append([]string{}, c.Env...)
	}
	return other, nil
}
func (c Client) GitDir(ctx context.Context) (string, error) {
	return c.RevParsePath(ctx, "--absolute-git-dir")
}
func (c Client) CommonDir(ctx context.Context) (string, error) {
	return c.RevParsePath(ctx, "--path-format=absolute", "--git-common-dir")
}
func (c Client) Path(ctx context.Context, name string) (string, error) {
	// --path-format=absolute canonicalizes the leaf on recent Git versions,
	// hiding a symlink from a later O_NOFOLLOW open. Resolve the lexical mapping
	// ourselves so metadata readers can actually enforce their non-follow policy.
	p, e := c.RevParsePath(ctx, "--git-path", name)
	if e != nil {
		return "", e
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(c.Dir, p)
	}
	return p, nil
}
func (c Client) CommitOID(ctx context.Context, revision string) (string, error) {
	return c.Text(ctx, commitArgs(revision)...)
}

func commitArgs(revision string, flags ...string) []string {
	args := append([]string{"rev-parse", "--verify"}, flags...)
	return append(args, "--end-of-options", revision+"^{commit}")
}

// ResolveCommit distinguishes an invalid user revision from a Git failure.
func (c Client) ResolveCommit(ctx context.Context, revision string) (string, error) {
	result, err := c.Checked(ctx, commitArgs(revision)...)
	if result.ExitCode != 128 || len(result.Stderr) == 0 || !failure.IsKind(err, failure.Execution) {
		return checkedText(result, err)
	}
	// Classify in the C locale and keep the original diagnostic for the user.
	c.Env = append(c.environment(false), "LC_ALL=C")
	r, probeErr := c.Run(ctx, commitArgs(revision, "--quiet")...)
	if probeErr != nil {
		return "", probeErr
	}
	// A reflog error exits 128 and disappears with --quiet, leaving any warnings.
	suppressed := len(r.Stderr) < len(result.Stderr) && bytes.HasPrefix(result.Stderr, r.Stderr)
	missingUpstream := bytes.Contains(r.Stderr, []byte("fatal: no upstream configured for branch"))
	if r.ExitCode == 1 || (r.ExitCode == 128 && (suppressed || missingUpstream)) {
		detail := strings.TrimSpace(strings.ToValidUTF8(string(result.Stderr), "�"))
		return "", failure.New(failure.Precondition, detail)
	}
	return "", err
}

func (c Client) BranchOID(ctx context.Context, branch string) (string, error) {
	r, e := c.Run(ctx, "check-ref-format", "--branch", branch)
	if e != nil {
		return "", e
	}
	if r.ExitCode != 0 {
		return "", failure.New(failure.Precondition, "Invalid branch name: "+branch)
	}
	return c.Text(ctx, "rev-parse", "--verify", "refs/heads/"+branch+"^{commit}")
}

type Stage struct {
	Mode string `json:"mode"`
	OID  string `json:"oid"`
}
type Conflicts map[string]map[int]Stage

// IndexSnapshot binds the conflict stages to the complete index that Git
// reported in the same read, including paths it merged cleanly.
type IndexSnapshot struct {
	Entries   []byte
	Conflicts Conflicts
}

func (c Client) ReadIndex(ctx context.Context) (IndexSnapshot, error) {
	r, err := c.Checked(ctx, "ls-files", "--stage", "-z")
	if err != nil {
		return IndexSnapshot{}, err
	}
	conflicts, err := parseConflicts(r.Stdout, true)
	if err != nil {
		return IndexSnapshot{}, err
	}
	return IndexSnapshot{Entries: r.Stdout, Conflicts: conflicts}, nil
}

func ParseUnmerged(raw []byte) (Conflicts, error) {
	return parseConflicts(raw, false)
}

func parseConflicts(raw []byte, fullIndex bool) (Conflicts, error) {
	out := Conflicts{}
	for entry, err := range IndexEntries(raw) {
		if err != nil {
			return nil, err
		}
		if fullIndex && entry.Number == 0 {
			continue
		}
		if !utf8.ValidString(entry.Path) {
			return nil, failure.New(failure.Precondition, "Non-UTF-8 filenames require manual resolution")
		}
		if entry.Number == 0 {
			return nil, failure.New(failure.Execution, "Invalid Git conflict stage")
		}
		if out[entry.Path] == nil {
			out[entry.Path] = map[int]Stage{}
		}
		out[entry.Path][entry.Number] = entry.Stage
	}
	return out, nil
}
func (c Client) Conflicts(ctx context.Context) (Conflicts, error) {
	r, e := c.Checked(ctx, "ls-files", "--unmerged", "-z")
	if e != nil {
		return nil, e
	}
	return ParseUnmerged(r.Stdout)
}
func Paths(raw []byte) ([]string, error) {
	if !utf8.Valid(raw) {
		return nil, failure.New(failure.Precondition, "Non-UTF-8 changed filenames require manual resolution")
	}
	if len(raw) == 0 {
		return []string{}, nil
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00"), nil
}
func (c Client) SafePath(name string) (string, error) {
	return c.safePath(name, false)
}

func (c Client) safePath(name string, allowLeafSymlink bool) (string, error) {
	if strings.HasPrefix(name, "/") {
		return "", failure.New(failure.Precondition, "Unsafe conflict path: "+name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." || strings.EqualFold(part, ".git") {
			return "", failure.New(failure.Precondition, "Unsafe conflict path: "+name)
		}
	}
	p := filepath.Join(c.Dir, filepath.FromSlash(name))
	relative, e := filepath.Rel(c.Dir, p)
	if e != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", failure.New(failure.Precondition, "Conflict path escapes worktree")
	}
	for q := p; q != c.Dir; q = filepath.Dir(q) {
		info, e := os.Lstat(q)
		if e == nil && info.Mode()&os.ModeSymlink != 0 && !(allowLeafSymlink && q == p) {
			return "", failure.New(failure.Precondition, "Symlinks require manual resolution: "+name)
		}
		if e != nil && !os.IsNotExist(e) {
			return "", e
		}
	}
	return p, nil
}
func (c Client) Blob(ctx context.Context, name string, s Stage, limit int64) ([]byte, error) {
	size, e := c.Text(ctx, "cat-file", "-s", s.OID)
	if e != nil {
		return nil, e
	}
	n, e := strconv.ParseInt(size, 10, 64)
	if e != nil {
		return nil, e
	}
	if n > limit {
		return nil, failure.FileTooLarge(name, n, limit)
	}
	r, e := c.Checked(ctx, "cat-file", "blob", s.OID)
	return r.Stdout, e
}
func (c Client) HasMarker(ctx context.Context, name string) (bool, error) {
	p, e := c.Path(ctx, name)
	if e != nil {
		return false, e
	}
	_, e = os.Lstat(p)
	if os.IsNotExist(e) {
		return false, nil
	}
	return e == nil, e
}

var operationMarkers = []struct {
	path, operation string
	directory       bool
}{
	{"rebase-merge", "rebase", true},
	{"rebase-apply", "rebase", true},
	{"MERGE_HEAD", "merge", false},
	{"CHERRY_PICK_HEAD", "cherry-pick", false},
	{"REVERT_HEAD", "revert", false},
	{"sequencer", "", true},
	{"BISECT_START", "", false},
}

func (c Client) Active(ctx context.Context) (bool, error) {
	for _, marker := range operationMarkers {
		yes, e := c.HasMarker(ctx, marker.path)
		if e != nil {
			return false, e
		}
		if yes {
			return true, nil
		}
	}
	return false, nil
}

// RecoveryOperation identifies a native command for display only. Incomplete
// or overlapping operation markers are not enough to recommend a command.
func (c Client) RecoveryOperation(ctx context.Context) (operation string, sequence bool) {
	for _, marker := range operationMarkers {
		path, err := c.Path(ctx, marker.path)
		if err != nil {
			return "", false
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || (marker.directory && !info.IsDir()) || (!marker.directory && !info.Mode().IsRegular()) {
			return "", false
		}
		if marker.path == "sequencer" {
			sequence = true
			continue
		}
		if operation != "" || marker.operation == "" {
			return "", false
		}
		operation = marker.operation
		if marker.path == "rebase-apply" {
			// Git am and the apply backend share this directory.
			applying, err := c.HasMarker(ctx, "rebase-apply/applying")
			rebasing, otherErr := c.HasMarker(ctx, "rebase-apply/rebasing")
			if err != nil || otherErr != nil || applying == rebasing {
				return "", false
			}
			if applying {
				operation = "am"
			}
		}
	}
	if sequence && operation != "cherry-pick" && operation != "revert" {
		return "", false
	}
	return operation, sequence
}

func (c Client) IntegrationActive(ctx context.Context, operation string) (bool, error) {
	var names []string
	switch operation {
	case "rebase":
		names = []string{"rebase-merge", "rebase-apply"}
	case "merge":
		names = []string{"MERGE_HEAD"}
	case "revert":
		names = []string{"REVERT_HEAD"}
	case "cherry-pick":
		names = []string{"CHERRY_PICK_HEAD", "sequencer"}
	default:
		return false, failure.New(failure.Usage, "Unsupported integration operation")
	}
	for _, name := range names {
		yes, e := c.HasMarker(ctx, name)
		if e != nil {
			return false, e
		}
		if yes {
			return true, nil
		}
	}
	return false, nil
}

// ReadMetadata refuses symlinks and bounded/nonregular metadata. Interpreting
// rebase counters/identity to admit later assistance belongs to the engine.
func (c Client) ReadMetadata(ctx context.Context, name string, limit int64) ([]byte, error) {
	p, e := c.Path(ctx, name)
	if e != nil {
		return nil, e
	}
	f, e := openRegular(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("Git metadata exceeds capture limit")
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("Git metadata exceeds capture limit")
	}
	return b, e
}
