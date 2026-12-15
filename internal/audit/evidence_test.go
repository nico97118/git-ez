// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
)

func TestRunLogsSelectCommittedSessionRanges(t *testing.T) {
	j, err := promotedJournal(t.TempDir(), fields{"operation": "rebase", "branch": "topic"}, "sensitive-token")
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	logs := j.NewRunLogs()
	defer logs.Close()
	ids := []string{}
	for i := range 2 {
		child, err := journal.Session(j.Directory, "sensitive-token")
		if err != nil {
			t.Fatal(err)
		}
		id := filepath.Base(child.Directory)
		ids = append(ids, id)
		for name, value := range map[string]string{
			"session.json":     fmt.Sprintf(`{"step":%d}`, i),
			"mission.json":     `{"file":"README"}`,
			"instructions.txt": "sensitive-token\nété",
			"config.json":      `{"model":"demo"}`,
			"stdout":           "\xff\x00sensitive-token",
			"events.jsonl":     fmt.Sprintf("{\"sequence\":1,\"event\":\"step%d\",\"data\":{\"note\":\"été\"}}\n", i),
		} {
			if err := child.Write(name, []byte(value)); err != nil {
				t.Fatal(err)
			}
		}
		if err := child.Close(); err != nil {
			t.Fatal(err)
		}
		if err := logs.RetainSession(fmt.Sprint(i), i+1, 1, nil, resolver.Evidence{Directory: child.Directory, Status: "resolved"}); err != nil {
			t.Fatal(err)
		}
		if err := logs.CommitStop(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(child.Directory); !os.IsNotExist(err) {
			t.Fatal("obsolete directory retained", err)
		}
	}
	root, err := openRoot(j.Directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	run, err := decodeRun(j.Directory)
	if err != nil {
		t.Fatal(err)
	}
	data, err := read(root, "sessions.jsonl", metadataLimit)
	if err != nil || bytes.Count(data, []byte("\n")) != 4 || bytes.Contains(data, []byte("sensitive-token")) {
		t.Fatal(string(data), err)
	}
	blobs, err := os.ReadDir(filepath.Join(j.Directory, "artifacts"))
	if err != nil || len(blobs) != 1 {
		t.Fatal(blobs, err)
	}
	for i, item := range array(run.data["sessions"]) {
		g := group(root, object(item), "sessions.jsonl")
		for name, want := range map[string]string{"instructions.txt": "<redacted>\nété", "stdout": "\xff\x00<redacted>", "config.json": `{"model":"demo"}`, "session.json": fmt.Sprintf(`{"step":%d}`, i)} {
			got, err := g.read(name, metadataLimit)
			if err != nil || string(got) != want {
				t.Fatalf("%s = %q, %v", name, got, err)
			}
		}
		count := 0
		err = g.events(func(e fields) {
			count++
			if e["session_id"] != ids[i] || e["event"] != fmt.Sprintf("step%d", i) {
				t.Fatal(e)
			}
		})
		if err != nil || count != 1 {
			t.Fatal(count, err)
		}
	}
	f, err := os.OpenFile(filepath.Join(j.Directory, "events.jsonl"), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte("!"), 2); err != nil {
		t.Fatal(err)
	}
	f.Close()
	sessions := array(run.data["sessions"])
	if err := group(root, object(sessions[0]), "sessions.jsonl").events(func(fields) { t.Fatal("read tampered event") }); err == nil {
		t.Fatal("undetected corruption")
	}
	if err := group(root, object(sessions[1]), "sessions.jsonl").events(func(fields) {}); err != nil {
		t.Fatal(err)
	}
	object(sessions[1])["record"] = object(sessions[0])["record"]
	if group(root, object(sessions[1]), "sessions.jsonl").err == nil {
		t.Fatal("cross-session reference accepted")
	}
}

func TestConsolidationFailureKeepsWorkingEvidence(t *testing.T) {
	for _, fault := range []string{"truncated", "symlink", "manifest", "replaced", "unknown"} {
		t.Run(fault, func(t *testing.T) {
			j, err := promotedJournal(t.TempDir(), fields{"operation": "rebase", "branch": "topic"})
			if err != nil {
				t.Fatal(err)
			}
			defer j.Close()
			logs := j.NewRunLogs()
			defer logs.Close()
			child, err := journal.Session(j.Directory)
			if err != nil {
				t.Fatal(err)
			}
			defer child.Close()
			raw := "{\"sequence\":1}\n"
			if fault == "truncated" {
				raw += `{"sequence":2}`
			}
			if err = child.Write("events.jsonl", []byte(raw)); err != nil {
				t.Fatal(err)
			}
			if err = child.JSON("session.json", fields{"status": "resolved"}); err != nil {
				t.Fatal(err)
			}
			if err = logs.RetainSession("stop", 1, 1, nil, resolver.Evidence{Directory: child.Directory, Status: "resolved"}); err != nil {
				t.Fatal(err)
			}
			switch fault {
			case "symlink":
				err = os.Symlink(filepath.Join(j.Directory, "run.json"), filepath.Join(child.Directory, "stdout"))
			case "manifest":
				j.View["validation"] = func() {} // Exercise failure on a published field.
			case "replaced":
				err = os.WriteFile(filepath.Join(j.Directory, "sessions.jsonl"), []byte("old"), 0600)
			case "unknown":
				err = child.Write("unowned", []byte("keep"))
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = logs.CommitStop(); err == nil {
				t.Fatal("expected consolidation to fail")
			}
			// A later checkpoint must not publish the rejected range.
			delete(j.View, "validation")
			if err = j.Save(); err != nil {
				t.Fatal(err)
			}
			run, err := decodeRun(j.Directory)
			if err != nil {
				t.Fatal(err)
			}
			item := object(array(run.data["sessions"])[0])
			if item["record"] != nil {
				t.Fatal(item)
			}
			data, err := os.ReadFile(filepath.Join(child.Directory, "events.jsonl"))
			if err != nil || string(data) != raw {
				t.Fatal(string(data), err)
			}
			if fault == "truncated" {
				root, err := openRoot(j.Directory)
				if err != nil {
					t.Fatal(err)
				}
				defer root.Close()
				count := 0
				err = group(root, item, "sessions.jsonl").events(func(fields) { count++ })
				if count != 1 || err == nil {
					t.Fatal("incomplete record treated as complete")
				}
			}
		})
	}
}

func TestEvidenceRejectsInvalidRanges(t *testing.T) {
	root, err := openRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = root.WriteFile("sessions.jsonl", []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, span := range []journal.RecordRange{{Offset: -1, Length: 1}, {Offset: 1 << 62, Length: 1 << 62}, {Length: 3, SHA256: strings.Repeat("0", 64)}, {Length: metadataLimit + 1}} {
		var row json.RawMessage
		if err := decodeLine(root, "sessions.jsonl", span, &row); err == nil {
			t.Fatal(span)
		}
	}
}

func TestMixedProposalsAfterDirectoryReplacement(t *testing.T) {
	j, err := promotedJournal(t.TempDir(), fields{"operation": "rebase", "branch": "topic"})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	logs := j.NewRunLogs()
	defer logs.Close()
	for i := 1; i <= 2; i++ {
		item, err := logs.BeginReview("stop", i, "head", nil)
		if err != nil {
			t.Fatal(err)
		}
		child, id := item.Artifacts, item.Name
		if i == 2 {
			child.Close()
			if err := os.Rename(child.Directory, child.Directory+".retained"); err != nil {
				t.Fatal(err)
			}
			child, err = j.Child(id)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := child.JSON("decision.json", fields{"attempt": i}); err != nil {
			t.Fatal(err)
		}
		child.Close()
		err = logs.CommitStop()
		if (err != nil) != (i == 2) || (item.Record == nil) != (i == 2) {
			t.Fatal(i, err, item)
		}
	}
	root, err := openRoot(j.Directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := j.Save(); err != nil {
		t.Fatal(err)
	}
	run, err := decodeRun(j.Directory)
	if err != nil {
		t.Fatal(err)
	}
	for i, raw := range array(run.data["reviews"]) {
		data, err := group(root, object(raw), "proposals.jsonl").read("decision.json", metadataLimit)
		var decision struct{ Attempt int }
		if err != nil || json.Unmarshal(data, &decision) != nil || decision.Attempt != i+1 {
			t.Fatal(i, string(data), err)
		}
	}
}
