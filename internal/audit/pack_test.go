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
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/journal"
)

func prepareRun(t *testing.T) (string, string, journal.ExecutionReport) {
	t.Helper()
	gitdir := t.TempDir()
	j, err := promotedJournal(gitdir, fields{"branch": "topic", "operation": "rebase"})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	patches, err := j.Child("conflicts")
	if err != nil {
		t.Fatal(err)
	}
	defer patches.Close()
	patch := []byte("+change\n")
	if err := patches.Write("conflict-0001.diff", patch); err != nil {
		t.Fatal(err)
	}
	c := j.NewConflict("file", "s", "head", 1)
	c.Evidence = journal.Patch{File: "conflicts/conflict-0001.diff", Kind: "stages", Bytes: len(patch), SHA256: fmt.Sprintf("%x", sha256.Sum256(patch))}
	j.AddConflict(c)
	if err = j.Write("events.jsonl", []byte("{\"sequence\":1}\n")); err != nil {
		t.Fatal(err)
	}
	if err = j.Finish(nil); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(j.Directory, "run.json")
	return gitdir, j.Directory, journal.ExecutionReport{SchemaVersion: journal.ExecutionReportVersion, AuditPath: &manifest, Summary: journal.Summary{SchemaVersion: 1, ExecutionID: filepath.Base(j.Directory), Outcome: journal.OutcomeSummary{Status: "success"}}}
}

func TestPublicationAndTargetedReads(t *testing.T) {
	gitdir, dir, r := prepareRun(t)
	ctx := context.Background()
	var warn bytes.Buffer
	if err := Publish(ctx, gitdir, r, &warn); err != nil || warn.Len() > 0 {
		t.Fatal(err, warn.String())
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
	local, err := latestExecution(gitdir)
	if err != nil || !archived(local) || local.Index == nil || local.Index.Count != 1 {
		t.Fatal(err, local)
	}
	name := *local.AuditPath
	info, err := os.Stat(name)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	// An offline reader must work even when no extraction directory can be created.
	t.Setenv("TMPDIR", filepath.Join(dir, "missing"))
	var out bytes.Buffer
	if err = ShowArchive(ctx, name, true, false, &out, &out); err != nil {
		t.Fatal(err)
	}
	var portable journal.ExecutionReport
	if err = json.Unmarshal(out.Bytes(), &portable); err != nil || portable.Index != nil || portable.AuditPath == nil || *portable.AuditPath != "run.json" {
		t.Fatal(err, out.String())
	}
	archive, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	var offset int64
	for _, f := range archive.File {
		if f.Name == "events.jsonl" {
			offset, err = f.DataOffset()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	archive.Close()
	if offset <= 0 {
		t.Fatal("missing events")
	}
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte{255, 255, 255}, offset); err != nil {
		t.Fatal(err)
	}
	f.Close()
	// Unrequested events do not block access to the report. Full verification
	// must still detect the corruption before export.
	if err = ShowArchive(ctx, name, true, false, &out, &out); err != nil {
		t.Fatal(err)
	}
	f, err = os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if verifyArchive(ctx, f, r.Summary.ExecutionID, nil) == nil {
		t.Fatal("accepted corrupt export")
	}
}

func TestPackingFallback(t *testing.T) {
	for _, fault := range []string{"broken-reference", "cancelled", "unexpected", "collision", "symlink", "oversized", "report"} {
		t.Run(fault, func(t *testing.T) {
			gitdir, dir, r := prepareRun(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var err error
			switch fault {
			case "broken-reference":
				raw, e := os.ReadFile(*r.AuditPath)
				if e != nil {
					t.Fatal(e)
				}
				var run fields
				if err = json.Unmarshal(raw, &run); err != nil {
					t.Fatal(err)
				}
				object(array(run["conflicts"])[0])["evidence"] = fields{"file": "conflicts/conflict-0001.diff", "sha256": "wrong"}
				raw, err = json.Marshal(run)
				if err == nil {
					err = os.WriteFile(*r.AuditPath, raw, 0600)
				}
			case "cancelled":
				cancel()
			case "unexpected":
				err = os.WriteFile(filepath.Join(dir, "unknown"), []byte("private"), 0600)
			case "collision":
				err = os.WriteFile(filepath.Join(dir, evidenceName), []byte("unpublished"), 0600)
			case "symlink":
				err = os.Symlink("run.json", filepath.Join(dir, "sessions.jsonl"))
			case "oversized":
				err = os.Truncate(filepath.Join(dir, "events.jsonl"), archiveLimit+1)
			case "report":
				err = os.Mkdir(filepath.Join(dir, "report.json"), 0700)
			}
			if err != nil {
				t.Fatal(err)
			}
			var warn bytes.Buffer
			err = Publish(ctx, gitdir, r, &warn)
			if _, e := os.Stat(*r.AuditPath); e != nil {
				t.Fatal("lost original", e)
			}
			if fault == "report" {
				if err == nil {
					t.Fatal("replaced existing report")
				}
				return
			}
			if err != nil || warn.Len() == 0 {
				t.Fatal(err, warn.String())
			}
			got, err := latestExecution(gitdir)
			if err != nil || archived(got) || got.AuditPath == nil {
				t.Fatal(err, got)
			}
			if fault == "collision" {
				raw, err := os.ReadFile(filepath.Join(dir, evidenceName))
				if err != nil || string(raw) != "unpublished" {
					t.Fatal(err, string(raw))
				}
			}
		})
	}
}

func TestUnpublishedArchiveAndReplacedEvidence(t *testing.T) {
	gitdir, dir, r := prepareRun(t)
	root, err := openRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	p := &packing{temp: ".packing-test", files: map[string]snapshot{}, dirs: map[string]os.FileInfo{}}
	info, err := p.create(context.Background(), root, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = latestExecution(gitdir); !os.IsNotExist(err) {
		t.Fatal("unpublished archive became latest", err)
	}
	if err = root.Rename("events.jsonl", "old"); err != nil {
		t.Fatal(err)
	}
	if err = root.WriteFile("events.jsonl", []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = p.cleanup(context.Background(), root, info); err == nil {
		t.Fatal("removed replacement")
	}
	raw, err := root.ReadFile("events.jsonl")
	if err != nil || string(raw) != "replacement" {
		t.Fatal(err)
	}
}

func TestInspectionCache(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range map[string]string{"sessions.jsonl": "abc", "proposals.jsonl": strings.Repeat("x", 4<<20+1), "events.jsonl": "abc"} {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(f, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	a, err := validateArchive(context.Background(), z)
	if err != nil {
		t.Fatal(err)
	}
	a.cacheInspectionLogs()
	if len(a.inspectLogs) != 1 || string(a.inspectLogs["sessions.jsonl"]) != "abc" {
		t.Fatal("unexpected inspection cache")
	}
	ref := journal.RecordRange{Offset: 1, Length: 2, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("bc")))}
	var out bytes.Buffer
	visit := func(r io.Reader) error { _, err := io.Copy(&out, r); return err }
	if err = section(a, "sessions.jsonl", ref, archiveLimit, visit); err != nil || out.String() != "bc" {
		t.Fatal(err, out.String())
	}
	out.Reset()
	for _, ref.Offset = range []int64{0, 2} {
		if err = section(a, "sessions.jsonl", ref, archiveLimit, visit); err == nil || out.Len() != 0 {
			t.Fatal("accepted invalid cached range")
		}
	}
}

func TestReadDeflatedRange(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("events.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	prefix := strings.Repeat("x", 100000)
	payload := "élément\n"
	if _, err = io.WriteString(f, prefix+payload+"tail"); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	a, err := validateArchive(context.Background(), z)
	if err != nil {
		t.Fatal(err)
	}
	span := journal.RecordRange{Offset: int64(len(prefix)), Length: int64(len(payload)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))}
	var out bytes.Buffer
	visit := func(r io.Reader) error { _, err := io.Copy(&out, r); return err }
	if err = section(a, "events.jsonl", span, archiveLimit, visit); err != nil || out.String() != payload {
		t.Fatal(err, out.String())
	}
	span.Offset++
	out.Reset()
	if err = section(a, "events.jsonl", span, archiveLimit, visit); err == nil || out.Len() != 0 {
		t.Fatal("read incorrect range")
	}
}

func TestArchivePreflight(t *testing.T) {
	_, dir, r := prepareRun(t)
	root, err := openRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var raw bytes.Buffer
	if err := writeArchive(context.Background(), &raw, root, r, nil); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "test.audit")
	for _, count := range []uint16{0, 1, archiveFiles + 1} {
		data := bytes.Clone(raw.Bytes())
		end := data[len(data)-22:]
		binary.LittleEndian.PutUint16(end[8:], count)
		binary.LittleEndian.PutUint16(end[10:], count)
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		file, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		err = checkDirectory(file, int64(len(data)))
		file.Close()
		if err == nil {
			t.Fatal("Invalid central entry count accepted", count)
		}
	}
}

func TestLargeDeflatedRange(t *testing.T) {
	// Reproducible, poorly compressible data exercises the streaming path.
	data := make([]byte, 5<<20)
	rng := rand.NewChaCha8([32]byte{1})
	if _, err := rng.Read(data); err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	out := zip.NewWriter(&raw)
	f, err := out.Create("large")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = out.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(raw.Bytes()), int64(raw.Len()))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := validateArchive(ctx, z)
	if err != nil {
		t.Fatal(err)
	}
	span := journal.RecordRange{Offset: 128, Length: int64(len(data) - 128), SHA256: fmt.Sprintf("%x", sha256.Sum256(data[128:]))}
	visit := func(r io.Reader) error {
		h := sha256.New()
		if _, err := io.Copy(h, r); err != nil {
			return err
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != span.SHA256 {
			t.Fatal("Wrong stream")
		}
		return nil
	}
	if err = section(a, "large", span, archiveLimit, visit); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err = section(a, "large", span, archiveLimit, visit); err == nil {
		t.Fatal("cancelled stream opened")
	}
}

func TestLatestSkipsUnsupportedReportsWithoutHidingCorruption(t *testing.T) {
	gitdir := t.TempDir()
	publish := func(version int) string {
		t.Helper()
		id := journal.ID()
		report := journal.ExecutionReport{SchemaVersion: version, Summary: journal.Summary{SchemaVersion: 1, ExecutionID: id, Outcome: journal.OutcomeSummary{Status: "success"}}}
		if err := journal.PublishExecutionReport(gitdir, report); err != nil {
			t.Fatal(err)
		}
		return id
	}
	old := publish(1)
	current := publish(journal.ExecutionReportVersion)
	if _, err := loadExecution(gitdir, old); !errors.Is(err, errReportVersion) {
		t.Fatal(err)
	}
	if report, err := latestExecution(gitdir); err != nil || report.Summary.ExecutionID != current {
		t.Fatal(report, err)
	}
	publish(0)
	if _, err := latestExecution(gitdir); err == nil {
		t.Fatal("ignored malformed report")
	}
}
