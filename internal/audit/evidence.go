// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nico97118/git-ez-go/internal/journal"
)

// evidenceGroup resolves logical filenames in both a working directory
// (including legacy runs) and an immutable, manifest-selected JSONL record.
type evidenceGroup struct {
	root   source
	id     string
	record *journal.EvidenceRecord
	err    error
}

// Read only the committed range. A partial append after it is not part
// of this snapshot. Verify the digest before interpreting any events.
func section(root source, name string, ref journal.RecordRange, limit int64, visit func(io.Reader) error) error {
	if ref.Offset < 0 || ref.Length <= 0 || ref.Length > limit {
		return fmt.Errorf("invalid evidence range")
	}
	if a, ok := root.(*archiveSource); ok {
		if data, cached := a.inspectLogs[name]; cached {
			if err := a.ctx.Err(); err != nil {
				return err
			}
			if ref.Offset > int64(len(data))-ref.Length {
				return fmt.Errorf("truncated evidence range")
			}
			return visitVerified(data[ref.Offset:ref.Offset+ref.Length], ref, visit)
		}
	}
	// Avoid replaying a Deflate prefix twice for normal ranges. For large
	// ranges verify first, then stream a second pass with bounded memory.
	if ref.Length <= 4<<20 {
		var data []byte
		err := visitRange(root, name, ref, func(r io.Reader) error {
			var err error
			data, err = io.ReadAll(r)
			return err
		})
		if err != nil {
			return err
		}
		return visitVerified(data, ref, visit)
	}
	h := sha256.New()
	err := visitRange(root, name, ref, func(r io.Reader) error {
		n, err := io.Copy(h, r)
		if err != nil || n != ref.Length || fmt.Sprintf("%x", h.Sum(nil)) != ref.SHA256 {
			return fmt.Errorf("invalid evidence digest")
		}
		return nil
	})
	if err != nil {
		return err
	}
	return visitRange(root, name, ref, visit)
}

func visitVerified(data []byte, ref journal.RecordRange, visit func(io.Reader) error) error {
	if int64(len(data)) != ref.Length || fmt.Sprintf("%x", sha256.Sum256(data)) != ref.SHA256 {
		return fmt.Errorf("invalid evidence digest")
	}
	return visit(bytes.NewReader(data))
}

func visitRange(root source, name string, ref journal.RecordRange, visit func(io.Reader) error) error {
	f, err := openArtifact(root, name)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || ref.Offset > info.Size()-ref.Length {
		return fmt.Errorf("truncated evidence range")
	}
	if local, ok := f.(*os.File); ok {
		return visit(io.NewSectionReader(local, ref.Offset, ref.Length))
	}
	if _, err := io.CopyN(io.Discard, f, ref.Offset); err != nil {
		return err
	}
	if info.Size()-ref.Offset == ref.Length {
		return visit(f)
	}
	return visit(io.LimitReader(f, ref.Length))
}

func decodeLine(root source, name string, ref journal.RecordRange, target any) error {
	return section(root, name, ref, metadataLimit, func(r io.Reader) error {
		raw, err := io.ReadAll(r)
		if err != nil || int64(len(raw)) != ref.Length || raw[len(raw)-1] != '\n' || bytes.Count(raw, []byte{'\n'}) != 1 {
			return fmt.Errorf("incomplete audit record")
		}
		return json.Unmarshal(raw, target)
	})
}

func group(root source, item fields, log string) evidenceGroup {
	g := evidenceGroup{root: root, id: text(item["artifacts"])}
	raw, present := item["record"]
	if !present {
		return g
	}
	var ref journal.RecordRange
	b, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(b, &ref) != nil {
		g.err = fmt.Errorf("invalid record reference")
		return g
	}
	g.record = &journal.EvidenceRecord{}
	g.err = decodeLine(root, log, ref, g.record)
	if g.record.ID != g.id || g.record.Stop != text(item["stop_id"]) {
		g.err = fmt.Errorf("mismatched evidence record")
	}
	return g
}

func (g evidenceGroup) read(name string, limit int64) ([]byte, error) {
	if g.err != nil {
		return nil, g.err
	}
	if g.record == nil {
		return read(g.root, g.id+"/"+name, limit)
	}
	if name == "" || filepath.Base(name) != name {
		return nil, fmt.Errorf("invalid evidence name")
	}
	if hash, ok := g.record.Blobs[name]; ok {
		if len(hash) != 64 || filepath.Base(hash) != hash {
			return nil, fmt.Errorf("invalid blob name")
		}
		data, err := read(g.root, "artifacts/"+hash, limit)
		if err == nil && limit > 0 && fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
			return nil, fmt.Errorf("invalid blob digest")
		}
		return data, err
	}
	raw := g.record.Files[name]
	if ref, ok := g.record.Shared[name]; ok {
		var shared struct {
			Kind  string
			Value json.RawMessage
		}
		if err := decodeLine(g.root, "sessions.jsonl", ref, &shared); err != nil || shared.Kind != "shared" {
			return nil, fmt.Errorf("invalid shared value")
		}
		raw = shared.Value
	}
	if raw == nil {
		return nil, os.ErrNotExist
	}
	if int64(len(raw)) > limit && limit != 0 {
		return nil, fmt.Errorf("evidence too large")
	}
	if name == "instructions.txt" {
		var s string
		err := json.Unmarshal(raw, &s)
		return []byte(s), err
	}
	return raw, nil
}

func (g evidenceGroup) events(visit func(fields)) error {
	if g.err != nil {
		return g.err
	}
	if g.record == nil {
		return scanRecords(g.root, g.id+"/events.jsonl", visit)
	}
	if g.record.Events == nil {
		return fmt.Errorf("missing session events")
	}
	return section(g.root, "events.jsonl", *g.record.Events, archiveLimit, func(r io.Reader) error {
		mismatch := false
		err := parseRecords(r, func(event fields) {
			if event["session_id"] != g.id {
				mismatch = true
				return
			}
			visit(event)
		})
		if mismatch {
			return fmt.Errorf("unexpected event session")
		}
		return err
	})
}
