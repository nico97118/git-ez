// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/validation"
)

// evidenceGroup resolves logical filenames in both a working directory
// and an immutable, manifest-selected JSONL record.
type evidenceGroup struct {
	root   source
	item   fields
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
	g := evidenceGroup{root: root, item: item, id: text(item["artifacts"])}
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

// An interrupted attempt can end before the resolver supplies a decision.
func (g evidenceGroup) decision() (fields, error) {
	expected, linked := g.item["decision_sha256"]
	if !linked {
		return nil, nil
	}
	var decision fields
	if err := g.readVerified("decision.json", expected, &decision); err != nil {
		return nil, err
	}
	return decision, nil
}

func (g evidenceGroup) readVerified(name string, expected, target any) error {
	raw, err := g.read(name, metadataLimit)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != expected {
		return fmt.Errorf("%s digest mismatch", name)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return decoder.Decode(target)
}

// Only earlier reviews in this stop can supply feedback. Both audit views
// consume the same verified messages.
// Reviews are written in order. Edits can reuse the last request, but a new
// revision request supersedes it. Keep at most one full diagnostic in memory.
type reviewHistory struct {
	stop, id string
	feedback fields
	preview  bool
}

func (h *reviewHistory) messages(g evidenceGroup) fields {
	a := g.item
	stop, _ := a["stop_id"].(string)
	result := pick(a, "user_feedback")
	if from, _ := a["feedback_from_review_id"].(string); from != "" {
		if stop != "" && stop == h.stop && from == h.id && h.feedback != nil {
			maps.Copy(result, h.feedback)
		} else {
			result["feedback_incomplete"] = true
		}
	}

	var next fields
	if feedback, ok := a["user_feedback"].(string); ok && feedback != "" {
		next = fields{"feedback": feedback}
	}
	if digest, linked := a["diagnostic_sha256"]; linked {
		var d validation.Diagnostic
		if err := g.readVerified("validation.json", digest, &d); err != nil {
			result["diagnostic_unavailable"] = true
		} else {
			result["validation_diagnostic"] = d.Message
			if d.Instruction != "" {
				next = h.retry(d.Feedback(), object(a["validation"]))
			}
		}
	}
	if next != nil {
		h.stop, h.feedback = stop, next
		h.id, _ = a["id"].(string)
	}
	return result
}

// Bound the conflict view across many retries. Inspect shows the full text.
// The display limit never applies to user input.
func (h *reviewHistory) retry(feedback string, check fields) fields {
	const limit = 16 << 10
	result := fields{}
	if h.preview && len(feedback) > limit {
		n := limit
		for !utf8.RuneStart(feedback[n]) {
			n--
		}
		feedback = strings.Clone(feedback[:n])
		result["feedback_truncated"] = true
	}
	if check["diagnostics_incomplete"] == true {
		result["feedback_incomplete"] = true
	}
	result["feedback"] = feedback
	return result
}
