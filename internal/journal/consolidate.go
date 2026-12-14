// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package journal

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"unicode/utf8"
)

// RecordRange addresses filtered bytes, including the terminating LF.
type RecordRange struct {
	Offset int64  `json:"offset"`
	Length int64  `json:"length"`
	SHA256 string `json:"sha256"`
}

type EvidenceRecord struct {
	ID     string                     `json:"id"`
	Stop   string                     `json:"stop_id"`
	Files  map[string]json.RawMessage `json:"files,omitempty"`
	Blobs  map[string]string          `json:"blobs,omitempty"`
	Shared map[string]RecordRange     `json:"shared,omitempty"`
	Events *RecordRange               `json:"events,omitempty"`
}

// Only the engine writes these logs, after all owners of an individual
// stop have closed their evidence. Failed appends poison the stream.
type RunLogs struct {
	sessions, proposals, events, analyses *AppendLog
	shared                                map[[32]byte]RecordRange
	working                               map[string]os.FileInfo
	blobs                                 *Journal
	failed                                bool
}

func (j *Journal) NewRunLogs() *RunLogs {
	return &RunLogs{
		sessions: j.AppendLog("sessions.jsonl"), proposals: j.AppendLog("proposals.jsonl"),
		events: j.AppendLog("events.jsonl"), analyses: j.AppendLog("analysis.jsonl"),
		shared: make(map[[32]byte]RecordRange), working: make(map[string]os.FileInfo),
	}
}

// Track binds a working directory to its identity when first registered.
// Consolidation must never delete a replacement with the same name.
func (l *RunLogs) Track(id string) {
	if !sessionName.MatchString(id) && !proposalName.MatchString(id) {
		return
	}
	if _, ok := l.working[id]; !ok {
		l.working[id], _ = l.sessions.journal.root.Lstat(id)
	}
}

// Analysis returns the run-owned append log for interactive guidance.
func (l *RunLogs) Analysis() *AppendLog { return l.analyses }

func (l *RunLogs) Close() error {
	err := errors.Join(l.sessions.Close(), l.proposals.Close(), l.events.Close(), l.analyses.Close())
	if l.blobs != nil {
		err = errors.Join(err, l.blobs.Close())
	}
	return err
}

// Append already filtered evidence without applying the message compressor
// a second time. Re-read the new range before releasing any working files.
func (l *AppendLog) appendVerified(emit func(io.Writer) error) (RecordRange, error) {
	var ref RecordRange
	if l.file != nil {
		if err := l.check(); err != nil {
			return ref, err
		}
	}
	ref.Offset = l.size
	h := sha256.New()
	if err := emit(io.MultiWriter(appendWriter{l}, h)); err != nil {
		return ref, err
	}
	if err := l.sync(); err != nil {
		return ref, err
	}
	ref.Length = l.size - ref.Offset
	ref.SHA256 = fmt.Sprintf("%x", h.Sum(nil))
	return ref, l.verify(ref)
}

func (l *AppendLog) verify(ref RecordRange) error {
	f, err := l.journal.OpenEvidence(l.name)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.NewSectionReader(f, ref.Offset, ref.Length))
	if err != nil || n != ref.Length || fmt.Sprintf("%x", h.Sum(nil)) != ref.SHA256 {
		return fmt.Errorf("cannot verify %s range", l.name)
	}
	return nil
}

func (l *AppendLog) record(v any) (RecordRange, error) {
	return l.appendVerified(func(w io.Writer) error { return json.NewEncoder(w).Encode(v) })
}

var sessionName = regexp.MustCompile(`^agent-[0-9a-f]{32}$`)
var proposalName = regexp.MustCompile(`^proposal-[0-9]{4,}$`)
var extraEvidence = regexp.MustCompile(`^(stdout|stderr|tool-results\.jsonl|validation\.(stdout|stderr)|worktree\.diff|file-[0-9]+\.(txt|diff)|resolution-[0-9]+\.diff)$`)

func (l *RunLogs) storeBlob(src *Journal, name string, sum [32]byte) error {
	if l.blobs == nil {
		j, err := l.sessions.journal.Child("artifacts")
		if err != nil {
			return err
		}
		l.blobs = j
	}
	key := fmt.Sprintf("%x", sum)
	if _, err := l.blobs.root.Lstat(key); os.IsNotExist(err) {
		in, err := src.OpenEvidence(name)
		if err != nil {
			return err
		}
		defer in.Close()
		dst, err := l.blobs.Capture(key)
		if err != nil {
			return err
		}
		if _, err = io.Copy(dst, in); err != nil {
			return errors.Join(err, dst.Abort())
		}
		if err = dst.Close(); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	got, _, err := l.blobs.Digest(key)
	if err != nil || got != sum {
		return fmt.Errorf("invalid shared artifact")
	}
	return nil
}

func (l *RunLogs) capture(child *Journal, rec *EvidenceRecord, name string, sum [32]byte, size int64) error {
	if name == "events.jsonl" && size > 0 {
		f, err := child.OpenEvidence(name)
		if err != nil {
			return err
		}
		defer f.Close()
		ref, err := l.events.appendVerified(func(w io.Writer) error {
			h := sha256.New()
			input := bufio.NewScanner(io.TeeReader(io.LimitReader(f, size), h))
			input.Buffer(nil, 16<<20)
			for input.Scan() {
				line := input.Bytes()
				if len(line)+len(rec.ID)+20 >= eventLimit || len(line) < 3 || line[0] != '{' || !json.Valid(line) {
					return fmt.Errorf("invalid session event")
				}
				if _, err := fmt.Fprintf(w, "{\"session_id\":%q,%s\n", rec.ID, line[1:]); err != nil {
					return err
				}
			}
			if err := input.Err(); err != nil {
				return err
			}
			var last [1]byte
			if _, err := f.ReadAt(last[:], size-1); err != nil || last[0] != '\n' || !bytes.Equal(h.Sum(nil), sum[:]) {
				return fmt.Errorf("incomplete or changed events")
			}
			return nil
		})
		rec.Events = &ref
		return err
	}
	if extraEvidence.MatchString(name) || name == "events.jsonl" || size > 1<<20 {
		if err := l.storeBlob(child, name, sum); err != nil {
			return err
		}
		rec.Blobs[name] = fmt.Sprintf("%x", sum)
		return nil
	}
	raw, err := child.Window(name, 0, size+1)
	if err != nil || sha256.Sum256(raw) != sum || !utf8.Valid(raw) {
		return fmt.Errorf("changed or invalid evidence")
	}
	if name == "instructions.txt" {
		raw, err = json.Marshal(string(raw))
		if err != nil {
			return err
		}
	}
	if !json.Valid(raw) {
		return fmt.Errorf("invalid JSON evidence")
	}
	if name == "config.json" || name == "instructions.txt" {
		ref, ok := l.shared[sum]
		if !ok {
			ref, err = l.sessions.record(map[string]any{"kind": "shared", "sha256": fmt.Sprintf("%x", sum), "value": json.RawMessage(raw)})
			if err != nil {
				return err
			}
			l.shared[sum] = ref
		} else if err := l.sessions.verify(ref); err != nil {
			return err
		}
		rec.Shared[name] = ref
	} else {
		rec.Files[name] = raw
	}
	return nil
}

type closedGroup struct {
	child *Journal
	sums  map[string][32]byte
	item  map[string]any
	ref   RecordRange
}

func (l *RunLogs) prepare(g *closedGroup, id string, log *AppendLog) error {
	j := log.journal
	info, err := j.root.Lstat(id)
	if err != nil || !info.IsDir() || !private(info) || !os.SameFile(info, l.working[id]) {
		return fmt.Errorf("unsafe evidence directory")
	}
	child, err := j.openChild(id)
	if err != nil {
		return err
	}
	g.child = child
	held, err := child.root.Stat(".")
	if err != nil || !os.SameFile(info, held) {
		return fmt.Errorf("evidence directory replaced")
	}
	dir, err := child.root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(ArchiveEntries + 1)
	if (err != nil && err != io.EOF) || len(names) > ArchiveEntries {
		return fmt.Errorf("unavailable evidence directory")
	}
	stop, _ := g.item["stop_id"].(string)
	rec := EvidenceRecord{ID: id, Stop: stop, Files: map[string]json.RawMessage{}, Blobs: map[string]string{}, Shared: map[string]RecordRange{}}
	g.sums = map[string][32]byte{}
	for _, name := range names {
		switch name {
		case "config.json", "instructions.txt", "mission.json", "session.json", "events.jsonl", "files.json", "decision.json", "diff-capture.json":
		default:
			if !extraEvidence.MatchString(name) {
				return fmt.Errorf("unexpected working file")
			}
		}
		sum, size, err := child.Digest(name)
		if err != nil {
			return err
		}
		if err = l.capture(child, &rec, name, sum, size); err != nil {
			return err
		}
		g.sums[name] = sum
	}
	g.ref, err = log.record(rec)
	return err
}

// CommitStop publishes ranges in run.json only after verifying all new
// records. An interrupted append leaves the old per-attempt files authoritative.
func (l *RunLogs) CommitStop() (err error) {
	if l.failed {
		return nil
	}
	j := l.sessions.journal
	var groups []*closedGroup
	defer func() {
		if err != nil {
			l.failed = true
		}
		for _, g := range groups {
			if g.child != nil {
				g.child.Close()
			}
		}
	}()
	for _, key := range []string{"sessions", "reviews"} {
		items, _ := j.View[key].([]any)
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			id, _ := item["artifacts"].(string)
			if id == "" || item["record"] != nil || item["capture_error"] != nil || item["application"] == "staging_failed" {
				continue
			}
			log := l.sessions
			if key == "reviews" {
				if !proposalName.MatchString(id) {
					continue
				}
				log = l.proposals
			} else if !sessionName.MatchString(id) || item["status"] == "running" {
				continue
			}
			g := &closedGroup{item: item}
			groups = append(groups, g)
			if err = l.prepare(g, id, log); err != nil {
				return err
			}
		}
	}
	if len(groups) == 0 {
		return nil
	}
	for _, g := range groups {
		g.item["record"] = g.ref
	}
	if err = j.Save(); err != nil {
		for _, g := range groups {
			delete(g.item, "record")
		}
		return err
	}
	for _, g := range groups {
		for name, sum := range g.sums {
			if err = g.child.DiscardEvidence(name, sum); err != nil {
				return err
			}
		}
		if err = g.child.Check(); err != nil {
			return err
		}
		id := filepath.Base(g.child.Directory)
		if err = j.root.Remove(id); err != nil {
			return err
		}
		delete(l.working, id)
	}
	return nil
}
