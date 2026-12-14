// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

const archiveLimit = journal.ArchiveBytes
const archiveFiles = journal.ArchiveEntries

// Export writes a portable snapshot of one finalized audit.
func Export(ctx context.Context, g git.Client, id *string, output string) (string, error) {
	gitdir, err := g.GitDir(ctx)
	if err != nil {
		return "", err
	}
	var report journal.ExecutionReport
	if id == nil {
		report, err = latestExecution(gitdir)
	} else if journal.IsExecutionID(*id) {
		report, err = loadExecution(gitdir, *id)
	} else {
		return "", fmt.Errorf("Audit export requires a full execution report ID")
	}
	if os.IsNotExist(err) {
		return "", fmt.Errorf("No matching finalized audit to export")
	}
	if err != nil {
		return "", err
	}
	idValue := report.Summary.ExecutionID
	source := journal.AuditDir(gitdir, idValue)
	root, err := openAuditPath(source)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if report.AuditPath != nil {
		run, err := decodeRun(source)
		if err != nil {
			return "", err
		}
		if run.data["id"] != idValue {
			return "", fmt.Errorf("Detailed audit identifier mismatch")
		}
		name := "run.json"
		report.AuditPath = &name
	}
	if output == "" {
		output = idValue + ".audit"
	}
	if filepath.Ext(output) != ".audit" {
		return "", fmt.Errorf("Audit export path must end in .audit")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil {
		return "", err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(source, parent)
	if err != nil {
		return "", err
	}
	if relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("Audit export must be outside the source audit directory")
	}
	file, err := os.CreateTemp(parent, ".git-ez-audit-")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := writeArchive(ctx, file, root, report); err != nil {
		return "", err
	}
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() > archiveLimit {
		return "", fmt.Errorf("Audit archive size limit exceeded")
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	if err := os.Link(file.Name(), filepath.Join(parent, filepath.Base(output))); err != nil {
		return "", err
	}
	return output, nil
}

func writeArchive(ctx context.Context, output io.Writer, root *os.Root, report journal.ExecutionReport) error {
	writer := zip.NewWriter(output)
	entry, err := writer.Create(journal.ExecutionReportName)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	if _, err = entry.Write(append(raw, '\n')); err != nil {
		return err
	}
	remaining, count := int64(archiveLimit-len(raw)-1), 1
	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() || path == journal.ExecutionReportName {
			return nil
		}
		count++
		if count > archiveFiles || !validArchivePath(path) || !entry.Type().IsRegular() {
			return fmt.Errorf("Invalid archive entry or file limit exceeded: %q", path)
		}
		file, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > remaining {
			return fmt.Errorf("Invalid audit file or archive size limit exceeded: %q", path)
		}
		dest, err := writer.Create(path)
		if err != nil {
			return err
		}
		size, err := io.Copy(dest, io.LimitReader(file, remaining+1))
		remaining -= size
		if remaining < 0 {
			return fmt.Errorf("Audit archive size limit exceeded")
		}
		return err
	})
	closeErr := writer.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// ShowArchive reads one exported audit outside its original worktree.
func ShowArchive(ctx context.Context, path string, machine, inspect bool, output, destination io.Writer) error {
	return withArchive(ctx, path, func(dir string, report journal.ExecutionReport) error {
		if inspect {
			if report.AuditPath == nil {
				return fmt.Errorf("No assistance journal was recorded for %s", report.Summary.ExecutionID)
			}
			run, err := decodeRun(dir)
			if err != nil {
				return err
			}
			return renderTo(run, true, output, termstyle.For(destination))
		}
		return renderExecution(output, report, machine, termstyle.For(destination))
	})
}
func withArchive(ctx context.Context, path string, visit func(string, journal.ExecutionReport) error) error {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > archiveLimit {
		return fmt.Errorf("Invalid audit archive or archive size limit exceeded")
	}
	reader, err := zip.NewReader(file, info.Size())
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "git-ez-audit-import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	// Use a real path for the same no-follow reader used by live audits.
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	if err := unpackArchive(ctx, reader, dir); err != nil {
		return err
	}
	root, err := openRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	raw, err := read(root, journal.ExecutionReportName, metadataLimit)
	if err != nil {
		return err
	}
	var report journal.ExecutionReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return err
	}
	id := report.Summary.ExecutionID
	if report.SchemaVersion != 1 || report.Summary.SchemaVersion != 1 || !journal.IsExecutionID(id) {
		return fmt.Errorf("Invalid execution report in archive")
	}
	if report.AuditPath != nil {
		if *report.AuditPath != "run.json" {
			return fmt.Errorf("Invalid audit path in archive")
		}
		run, err := decodeRun(dir)
		if err != nil {
			return err
		}
		if run.data["id"] != id {
			return fmt.Errorf("Detailed audit identifier mismatch")
		}
	}
	return visit(dir, report)
}

func unpackArchive(ctx context.Context, archive *zip.Reader, directory string) error {
	if len(archive.File) > archiveFiles {
		return fmt.Errorf("Audit archive file limit exceeded")
	}
	remaining := uint64(archiveLimit)
	for _, entry := range archive.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !validArchivePath(entry.Name) || !entry.Mode().IsRegular() || entry.UncompressedSize64 > remaining {
			return fmt.Errorf("Invalid archive entry or size limit exceeded: %q", entry.Name)
		}
		path := filepath.Join(directory, filepath.FromSlash(entry.Name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err := unpackFile(entry, path); err != nil {
			return err
		}
		remaining -= entry.UncompressedSize64
	}
	return nil
}

func unpackFile(entry *zip.File, path string) error {
	in, err := entry.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	size, err := io.Copy(file, io.LimitReader(in, int64(entry.UncompressedSize64)+1))
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if uint64(size) != entry.UncompressedSize64 {
		return fmt.Errorf("Invalid expanded audit file size: %q", entry.Name)
	}
	return closeErr
}

func validArchivePath(name string) bool {
	return name != "." && fs.ValidPath(name) && filepath.IsLocal(name) && !strings.ContainsAny(name, "\\:\x00")
}
