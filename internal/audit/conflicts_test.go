// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/git"
)

func TestConflictViewIsolatesStopsAndWithholdsDamagedData(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "conflicts"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "conflicts", "conflict-0002.diff"), []byte("altered patch"), 0600); err != nil {
		t.Fatal(err)
	}
	// An old edited review may include a stale model decision. Neither renderer
	// should attribute it to the new revision or include the other stop.
	manifest := `{"layout":"jsonl-v1","schema_version":4,"id":"example","created_at":"2026-01-01","operation":"rebase","branch":"main","status":"succeeded","integrated":true,
 "conflicts":[{"id":"a","stop_id":"first","number":1,"path":"same"},{"id":"b","stop_id":"second","number":2,"path":"same","evidence":{"file":"conflicts/conflict-0002.diff","sha256":"wrong"}}],
 "reviews":[{"id":"r1","stop_id":"first","conflict_ids":["a"],"resolution":{"rationale":"unrelated","confidence":1}},
 {"id":"r2","stop_id":"second","conflict_ids":["b"],"origin":"user_edit","resolution":{"rationale":"stale","confidence":0.95}}]}`
	if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	for _, machine := range []bool{false, true} {
		var out bytes.Buffer
		if err := Conflicts(context.Background(), git.Client{}, nil, &dir, "b", "", machine, &out); err != nil {
			t.Fatal(err)
		}
		for _, token := range []string{"altered patch", "unrelated", "stale", "0.95"} {
			if strings.Contains(out.String(), token) {
				t.Fatal(out.String())
			}
		}
		if machine {
			var view conflictView
			if err := json.Unmarshal(out.Bytes(), &view); err != nil || len(view.Diagnostics) == 0 || view.Detail.Patch != nil || len(view.Detail.Reviews) != 1 || view.Detail.Reviews[0]["assessment_status"] != "not_evaluated" {
				t.Fatal(out.String(), err)
			}
		} else if !strings.Contains(out.String(), "unavailable") {
			t.Fatal(out.String())
		}
	}
}

func TestUnstagedPatchInOfflineViews(t *testing.T) {
	_, j := fixture(t)
	child, err := j.Child("proposal-0001")
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close()
	patch := []byte("+first attempt\n")
	name := "resolution-0001.diff"
	ref := fields{"scope": "proposal", "file": name, "sha256": fmt.Sprintf("%x", sha256.Sum256(patch)), "base": "conflict"}
	if err = child.JSON("files.json", []fields{{"path": "same", "patch": ref, "state": "file"}}); err != nil {
		t.Fatal(err)
	}
	conflict := j.NewConflict("same", "stop", "head", 1)
	conflict.ID = "abc"
	j.AddConflict(conflict)
	j.View["reviews"] = []any{fields{"artifacts": "proposal-0001", "stop_id": "stop", "conflict_ids": []string{"abc"}, "application": "not_staged", "attempt": 1}}
	if err = j.Save(); err != nil {
		t.Fatal(err)
	}
	for _, damaged := range []bool{false, true} {
		if damaged {
			patch = []byte("+tampered")
		}
		if err = child.Write(name, patch); err != nil {
			t.Fatal(err)
		}
		for _, machine := range []bool{false, true} {
			var out bytes.Buffer
			if err = Conflicts(context.Background(), git.Client{}, nil, &j.Directory, "abc", "", machine, &out); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "tampered") || strings.Contains(out.String(), "+first attempt") == damaged || damaged && !strings.Contains(out.String(), "proposal_evidence_unavailable") {
				t.Fatal(out.String())
			}
		}
	}
}

func TestAmbiguousRunPrefix(t *testing.T) {
	dir := t.TempDir()
	for _, suffix := range []string{"0", "1"} {
		if err := os.MkdirAll(filepath.Join(dir, "ez", "audits", "abcdef01"+strings.Repeat(suffix, 24)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ResolvePrefix(dir, "abcdef01"); err == nil || !strings.Contains(err.Error(), "Ambiguous") {
		t.Fatal(err)
	}
	if _, err := ResolvePrefix(dir, "abcdef012"); err == nil {
		t.Fatal("missing ID accepted")
	}
	if id, err := ResolvePrefix(dir, "abcdef010"); err != nil || len(id) != 32 {
		t.Fatal(id, err)
	}
}

func TestMachineListUsesCompactFields(t *testing.T) {
	g, j := fixture(t)
	j.AddConflict(j.NewConflict("private.txt", "stop", "head", 1))
	if err := j.Save(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := ListJSON(context.Background(), g, nil, &out); err != nil {
		t.Fatal(err)
	}
	var data struct {
		Version int      `json:"schema_version"`
		Runs    []fields `json:"runs"`
	}
	if err := json.Unmarshal(out.Bytes(), &data); err != nil || data.Version != 1 || len(data.Runs) != 1 || data.Runs[0]["conflict_count"] != float64(1) || data.Runs[0]["has_journal"] != true || strings.Contains(out.String(), "private.txt") {
		t.Fatal(out.String(), err)
	}
}
