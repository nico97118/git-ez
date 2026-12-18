// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unicode/utf8"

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
	if report.AuditPath != nil && !archived(report) {
		run, err := readManifest(root, source)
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
	if archived(report) {
		if err := copyVerified(ctx, root, file, idValue); err != nil {
			return "", err
		}
	} else if err := writeArchive(ctx, file, root, report, nil); err != nil {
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

func writeArchive(ctx context.Context, output io.Writer, root *os.Root, report journal.ExecutionReport, pack *packing) error {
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
		if pack != nil {
			if path == pack.temp {
				return nil
			}
			if entry.IsDir() {
				if path != "." && path != "conflicts" && path != "artifacts" {
					return fmt.Errorf("Unconsolidated working directory")
				}
				info, err := entry.Info()
				if err != nil {
					return err
				}
				pack.dirs[path] = info
			} else if !packable.MatchString(path) {
				return fmt.Errorf("Unexpected audit file")
			}
		} else if path == evidenceName || strings.HasPrefix(path, ".packing-") {
			return nil
		}
		if entry.IsDir() || path == journal.ExecutionReportName {
			return nil
		}
		count++
		if count > archiveFiles || !validArchivePath(path) || !entry.Type().IsRegular() {
			return fmt.Errorf("Invalid archive entry or file limit exceeded: %q", path)
		}
		file, err := openArtifact(root, path)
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
		h := sha256.New()
		if pack != nil {
			dest = io.MultiWriter(dest, h)
		}
		size, err := io.Copy(dest, io.LimitReader(archiveFile{file, ctx}, remaining+1))
		if size != info.Size() {
			return fmt.Errorf("Audit file resized during export")
		}
		if pack != nil {
			pack.files[path] = snapshot{info, [32]byte(h.Sum(nil))}
		}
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

const evidenceName = "evidence.audit"

type archiveSource struct {
	ctx         context.Context
	reader      *zip.Reader
	names       []string
	inspectLogs map[string][]byte
}

// Full inspection revisits the shared logs for every attempt. Keep at most
// 4 MiB per metadata log to avoid repeatedly inflating the same prefix.
// Larger logs and the event stream always use the streaming reader.
func (a *archiveSource) cacheInspectionLogs() {
	a.inspectLogs = make(map[string][]byte)
	for _, name := range []string{"sessions.jsonl", "proposals.jsonl"} {
		if data, err := read(a, name, 4<<20); err == nil {
			a.inspectLogs[name] = data
		}
	}
}

func (a *archiveSource) FS() fs.FS { return a.reader }

type archiveFile struct {
	fs.File
	ctx context.Context
}

func (f archiveFile) Read(b []byte) (int, error) {
	if err := f.ctx.Err(); err != nil {
		return 0, err
	}
	return f.File.Read(b)
}

func (a *archiveSource) open(name string) (fs.File, error) {
	if !validArchivePath(name) {
		return nil, fmt.Errorf("Unsafe artifact path")
	}
	f, err := a.reader.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("Expected regular archive entry")
	}
	return archiveFile{f, a.ctx}, nil
}

// Check the actual number of central records before archive/zip allocates a
// File for each one. The export limits fit a single ordinary ZIP directory.
func checkDirectory(f *os.File, size int64) error {
	invalid := fmt.Errorf("Invalid or oversized ZIP directory")
	if size < 22 || size > archiveLimit {
		return invalid
	}
	tail := make([]byte, min(size, 65535+22))
	if _, err := f.ReadAt(tail, size-int64(len(tail))); err != nil {
		return err
	}
	i := bytes.LastIndex(tail, []byte("PK\x05\x06"))
	if i < 0 || len(tail)-i < 22 {
		return invalid
	}
	end := tail[i:]
	u16 := func(b []byte) int64 { return int64(binary.LittleEndian.Uint16(b)) }
	u32 := func(b []byte) int64 { return int64(binary.LittleEndian.Uint32(b)) }
	count, offset, length := u16(end[10:]), u32(end[16:]), u32(end[12:])
	if u32(end[4:]) != 0 || count != u16(end[8:]) || count > archiveFiles || offset+length != size-int64(len(end)) || u16(end[20:])+22 != int64(len(end)) {
		return invalid
	}
	// git-ez never emits ZIP64, multi-volume or self-extracting archives.
	var header [46]byte
	pos := offset
	for range count {
		if pos+46 > offset+length {
			return invalid
		}
		if _, err := f.ReadAt(header[:], pos); err != nil {
			return err
		}
		if string(header[:4]) != "PK\x01\x02" {
			return invalid
		}
		pos += 46 + u16(header[28:]) + u16(header[30:]) + u16(header[32:])
	}
	if pos != offset+length {
		return invalid
	}
	return nil
}

func validateArchive(ctx context.Context, z *zip.Reader) (*archiveSource, error) {
	if len(z.File) > archiveFiles {
		return nil, fmt.Errorf("Audit archive file limit exceeded")
	}
	a := &archiveSource{ctx: ctx, reader: z}
	remaining := uint64(archiveLimit)
	seen := map[string]bool{}
	for _, entry := range z.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := entry.Name
		if !validArchivePath(name) || !utf8.ValidString(name) || strings.Count(name, "/") > 64 || !entry.Mode().IsRegular() || entry.UncompressedSize64 > remaining || seen[name] || entry.Flags&1 != 0 || (entry.Method != zip.Deflate && entry.Method != zip.Store) {
			return nil, fmt.Errorf("Invalid archive entry or size limit exceeded: %q", name)
		}
		// Opening the requested entry validates its local header. Listing
		// entries only needs the central directory.
		if entry.CompressedSize64 > archiveLimit {
			return nil, fmt.Errorf("Invalid compressed size")
		}
		seen[name] = true
		a.names = append(a.names, name)
		remaining -= entry.UncompressedSize64
	}
	for name := range seen {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if seen[parent] {
				return nil, fmt.Errorf("Conflicting audit archive paths")
			}
		}
	}
	sort.Strings(a.names)
	return a, nil
}

func validArchivePath(name string) bool {
	return name != "." && fs.ValidPath(name) && filepath.IsLocal(name) && !strings.ContainsAny(name, "\\:\x00")
}

type archiveVisitor func(*archiveSource, savedRun, journal.ExecutionReport) error

func withArchive(ctx context.Context, name string, visit archiveVisitor) error {
	root, err := openRoot(filepath.Dir(name))
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.OpenFile(filepath.Base(name), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return visitArchive(ctx, f, name, visit)
}

func visitArchive(ctx context.Context, f *os.File, name string, visit archiveVisitor) error {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("Invalid audit archive")
	}
	if err = checkDirectory(f, info.Size()); err != nil {
		return err
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return err
	}
	a, err := validateArchive(ctx, z)
	if err != nil {
		return err
	}
	raw, err := read(a, journal.ExecutionReportName, metadataLimit)
	if err != nil {
		return err
	}
	var report journal.ExecutionReport
	if err = json.Unmarshal(raw, &report); err != nil {
		return err
	}
	id := report.Summary.ExecutionID
	if report.SchemaVersion != journal.ExecutionReportVersion || report.Summary.SchemaVersion != 1 || !journal.IsExecutionID(id) {
		return fmt.Errorf("Invalid execution report in archive")
	}
	var run savedRun
	if report.AuditPath != nil {
		if *report.AuditPath != "run.json" {
			return fmt.Errorf("Invalid audit path in archive")
		}
		run, err = readManifest(a, name)
		if err != nil {
			return err
		}
		if run.data["id"] != id {
			return fmt.Errorf("Detailed audit identifier mismatch")
		}
	} else if len(z.File) != 1 {
		return fmt.Errorf("Unexpected evidence in native archive")
	}
	return visit(a, run, report)
}

func ShowArchive(ctx context.Context, name string, machine, inspect bool, output, destination io.Writer) error {
	return showArchive(ctx, name, "", machine, inspect, output, destination)
}

func showArchive(ctx context.Context, name, expected string, machine, inspect bool, output, destination io.Writer) error {
	return withArchive(ctx, name, func(a *archiveSource, run savedRun, report journal.ExecutionReport) error {
		if expected != "" && report.Summary.ExecutionID != expected {
			return fmt.Errorf("Detailed audit identifier mismatch")
		}
		if !inspect {
			return renderExecution(output, report, machine, termstyle.For(destination))
		}
		if report.AuditPath == nil {
			return fmt.Errorf("No assistance journal was recorded for %s", report.Summary.ExecutionID)
		}
		if len(array(run.data["reviews"])) > 1 {
			a.cacheInspectionLogs()
		}
		return renderSource(a, run, true, output, termstyle.For(destination))
	})
}
