// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package review

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/pager"
	"github.com/nico97118/git-ez-go/internal/process"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/termstyle"
	"github.com/nico97118/git-ez-go/internal/validation"
)

// Display renders retained evidence without deciding whether it may be staged.
type Display struct {
	Open      func(string) (*os.File, error)
	Git       git.Client
	Operation string
	Timeout   time.Duration
	Redact    func([]byte) []byte
}

func (s Display) ShowConflictContext(ctx context.Context, out io.Writer, conflicts []resolver.Conflict) error {
	return pager.DisplayRendered(ctx, s.Git, out, func(dst io.Writer, color termstyle.Color) error {
		for index, conflict := range conflicts {
			if index > 0 {
				if _, err := fmt.Fprintln(dst); err != nil {
					return err
				}
			}
			if err := s.writeConflictContext(ctx, dst, color, conflict); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s Display) writeConflictContext(ctx context.Context, out io.Writer, color termstyle.Color, conflict resolver.Conflict) error {
	dir, err := os.MkdirTemp("", "git-ez-conflict-context-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := string(s.Redact([]byte(conflict.Path)))
	path = SafeText(strings.ReplaceAll(path, "\n", "\\n"))
	filename := filepath.Base(path)
	if filename == "." || filename == ".." || filename == "/" || strings.EqualFold(filename, ".git") {
		filename = "file"
	}
	writeVersion := func(side string, content *string) (string, error) {
		if content == nil {
			return "/dev/null", nil
		}
		if err := os.Mkdir(filepath.Join(dir, side), 0700); err != nil {
			return "", err
		}
		name := side + "/" + filename
		return name, os.WriteFile(filepath.Join(dir, name), s.Redact([]byte(*content)), 0600)
	}

	base, err := writeVersion("base", conflict.Base)
	if err != nil {
		return err
	}
	header := "Git conflict context · " + path
	if conflict.Base == nil {
		header += "\nThis file is absent from the base."
	}
	if _, err := fmt.Fprintln(out, header); err != nil {
		return err
	}
	ours, theirs := "ours", "theirs"
	if s.Operation == "rebase" {
		ours, theirs = "ours (rebased history)", "theirs (commit being replayed)"
	}
	for _, side := range []struct {
		name, label string
		content     *string
	}{
		{"ours", ours, conflict.Ours},
		{"theirs", theirs, conflict.Theirs},
	} {
		target, err := writeVersion(side.name, side.content)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out, "\nBase → "+side.label); err != nil {
			return err
		}
		if err := s.writeConflictComparison(ctx, out, color, dir, base, target); err != nil {
			return err
		}
	}
	return nil
}

func (s Display) writeConflictComparison(ctx context.Context, out io.Writer, color termstyle.Color, dir, base, target string) error {
	patch, err := os.CreateTemp(dir, "comparison-")
	if err != nil {
		return err
	}
	defer patch.Close()
	env := s.Git.Env
	if env == nil {
		env = os.Environ()
	}
	result, err := process.Run(ctx, process.Request{
		Args: []string{"git", "--no-pager", "diff", "--no-index", "--no-color", "--no-ext-diff",
			"--no-textconv", "--no-relative", "--src-prefix=a/", "--dst-prefix=b/", "--", base, target},
		Dir: dir, Env: git.Environment(env, true), Stdout: patch, Timeout: s.Timeout,
	})
	if err != nil {
		return err
	}
	switch result.ExitCode {
	case 0:
		_, err := fmt.Fprintln(out, "No differences.")
		return err
	case 1:
		if _, err := patch.Seek(0, io.SeekStart); err != nil {
			return err
		}
		return WriteDiff(out, patch, color)
	default:
		return failure.New(failure.Execution, "Cannot render Git conflict context")
	}
}

func (s Display) ShowCheckLogs(ctx context.Context, out io.Writer, command string, check *validation.Result) error {
	return pager.DisplayRendered(ctx, s.Git, out, func(dst io.Writer, _ termstyle.Color) error {
		header := "Check logs\n  Command: " + SafeText(command)
		if code := check.ReturnCode; code != nil {
			header += fmt.Sprintf("\n  Exit code: %d", *code)
		}
		if _, err := fmt.Fprintln(dst, header); err != nil {
			return err
		}
		for _, stream := range []string{"stdout", "stderr"} {
			available, preview := check.Stream(stream)
			var file *os.File
			if available {
				file, _ = s.Open("validation." + stream)
			}
			if file == nil {
				if _, err := fmt.Fprintf(dst, "\n%s (incomplete evidence)\n%s\n", stream, SafeText(preview)); err != nil {
					return err
				}
				continue
			}
			_, err := fmt.Fprintln(dst, "\n"+stream)
			if err == nil {
				err = WriteSafe(dst, file)
			}
			file.Close()
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func (s Display) ShowDiff(ctx context.Context, out io.Writer, index int, files []ProposalFile) error {
	return pager.DisplayRendered(ctx, s.Git, out, func(dst io.Writer, color termstyle.Color) error {
		return s.writeProposalDiff(dst, color, index, files)
	})
}

func RebaseContext(progress, oid, subject string) string {
	if subject == "" {
		subject = fmt.Sprintf("%.7s", oid)
	}
	return fmt.Sprintf("Rebase %s · %s", progress, SafeText(subject))
}

func EditorUnavailable(out io.Writer) error {
	_, err := fmt.Fprintln(out, "Git could not determine an editor. Set GIT_EDITOR or core.editor.")
	return err
}
func EditorCopy(out io.Writer, message, path string) error {
	_, err := fmt.Fprintf(out, "%s Editor copy retained at %s\n", message, SafeText(path))
	return err
}
func EditorFailed(out io.Writer) error {
	_, err := fmt.Fprintln(out, "Editor exited unsuccessfully. The proposal is unchanged.")
	return err
}
