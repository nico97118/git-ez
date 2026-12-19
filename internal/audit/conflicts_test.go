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

func TestReviewHistoryVerifiesDiagnosticsAndScopesFeedback(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.Mkdir("proposal-0001", 0700); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"instruction":"try again: ","message":"` + strings.Repeat("x", 20000) + `"}`)
	item := fields{"stop_id": "one", "id": "first", "artifacts": "proposal-0001", "diagnostic_sha256": fmt.Sprintf("%x", sha256.Sum256(raw))}
	read := func(h reviewHistory, stop string) fields {
		return h.messages(evidenceGroup{item: fields{"stop_id": stop, "feedback_from_review_id": "first"}})
	}
	for _, valid := range []bool{true, false} {
		if !valid {
			raw[len(raw)-3] = 'y'
		}
		if err := root.WriteFile("proposal-0001/validation.json", raw, 0600); err != nil {
			t.Fatal(err)
		}
		h := reviewHistory{}
		current := h.messages(group(root, item, "proposals.jsonl"))
		next := read(h, "one")
		if valid {
			if current["validation_diagnostic"] != strings.Repeat("x", 20000) || next["feedback"] != "try again: "+strings.Repeat("x", 20000) {
				t.Fatal("missing verified diagnostic")
			}
		} else if current["diagnostic_unavailable"] != true || next["feedback"] != nil || next["feedback_incomplete"] != true {
			t.Fatal("damaged diagnostic was trusted")
		}
		if read(h, "other")["feedback"] != nil {
			t.Fatal("feedback leaked between stops")
		}
	}
	h := reviewHistory{preview: true}
	long := strings.Repeat("x", 16383) + "é"
	if small := h.retry(long, fields{"diagnostics_incomplete": true}); small["feedback"] != long[:16383] || small["feedback_truncated"] != true || small["feedback_incomplete"] != true {
		t.Fatal("invalid diagnostic preview")
	}
	h.messages(evidenceGroup{item: fields{"id": "first", "stop_id": "one", "user_feedback": long}})
	if got := read(h, "one"); got["feedback"] != long {
		t.Fatal(got)
	}
}

func TestConflictViewIsolatesStopsAndWithholdsDamagedData(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "conflicts"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "conflicts", "conflict-0002.diff"), []byte("altered patch"), 0600); err != nil {
		t.Fatal(err)
	}
	// Neither renderer should attribute unverified scores to a human edit
	// or include the other stop.
	manifest := `{"layout":"jsonl-v2","schema_version":4,"id":"example","created_at":"2026-01-01","operation":"rebase","branch":"main","status":"succeeded","integrated":true,
 "conflicts":[{"id":"a","stop_id":"first","number":1,"path":"same"},{"id":"b","stop_id":"second","number":2,"path":"same","evidence":{"file":"conflicts/conflict-0002.diff","sha256":"wrong"}}],
 "reviews":[{"id":"r1","stop_id":"first","conflict_ids":["a"],"user_feedback":"unrelated"},
 {"id":"r2","stop_id":"second","conflict_ids":["b"],"origin":"user_edit","edited_path":"extra.txt","decision_sha256":"invalid",
 "validation":{"status":"failed","returncode":7},"diagnostic_sha256":"missing"}]}`
	if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	for _, machine := range []bool{false, true} {
		var out bytes.Buffer
		if err := Conflicts(context.Background(), git.Client{}, nil, &dir, "b", "", machine, &out, &out); err != nil {
			t.Fatal(err)
		}
		for _, token := range []string{"altered patch", "unrelated", "stale", "0.95"} {
			if strings.Contains(out.String(), token) {
				t.Fatal(out.String())
			}
		}
		if !strings.Contains(out.String(), "extra.txt") || !strings.Contains(out.String(), "validation_diagnostic_unavailable") {
			t.Fatal(out.String())
		}
		if machine {
			var view conflictView
			if err := json.Unmarshal(out.Bytes(), &view); err != nil || len(view.Diagnostics) == 0 || view.Detail.Patch != nil || len(view.Detail.Reviews) != 1 || view.Detail.Reviews[0]["assessment_status"] != "not_evaluated" {
				t.Fatal(out.String(), err)
			}
			check := object(view.Detail.Reviews[0]["validation"])
			if check["diagnostics_incomplete"] != true || check["status"] != "failed" || check["returncode"] != float64(7) {
				t.Fatal("missing diagnostic changed the check result", check)
			}
		} else if !strings.Contains(out.String(), "unavailable") {
			t.Fatal(out.String())
		}
	}
}

func TestConflictPatchesUseSafeReviewColors(t *testing.T) {
	patch := "@@ -1 +1 @@\n-old\n+new\x1b[2J"
	view := conflictView{
		Conflicts: []fields{{"evidence": fields{"kind": "resolution"}}},
		Detail: &detail{
			Patch: &patch, Selected: &patch, Integration: &patch,
			Reviews: []fields{{"attempt": 1, "patch_text": patch}},
		},
	}
	var plain, colored bytes.Buffer
	if err := view.render(&plain, false); err != nil {
		t.Fatal(err)
	}
	if err := view.render(&colored, true); err != nil {
		t.Fatal(err)
	}
	const safe = "@@ -1 +1 @@\n-old\n+new\\u001b[2J\n"
	const styled = "\x1b[1m@@ -1 +1 @@\x1b[0m\n\x1b[31m-old\x1b[0m\n\x1b[32m+new\\u001b[2J\x1b[0m\n"
	if strings.Contains(plain.String(), "\x1b") || strings.Count(plain.String(), safe) != 4 {
		t.Fatalf("plain patches: %q", plain.String())
	}
	if strings.Count(colored.String(), styled) != 4 || !strings.Contains(colored.String(), "\x1b[1mSelected proposal\x1b[0m") {
		t.Fatalf("colored patches: %q", colored.String())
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
			if err = Conflicts(context.Background(), git.Client{}, nil, &j.Directory, "abc", "", machine, &out, &out); err != nil {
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
	if _, err := ResolvePrefix(t.Context(), dir, "abcdef01"); err == nil || !strings.Contains(err.Error(), "Ambiguous") {
		t.Fatal(err)
	}
	if _, err := ResolvePrefix(t.Context(), dir, "abcdef012"); err == nil {
		t.Fatal("missing ID accepted")
	}
	if id, err := ResolvePrefix(t.Context(), dir, "abcdef010"); err != nil || len(id) != 32 {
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

func TestLinkedDecisionRejectsTampering(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.Mkdir("proposal-0001", 0700); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"confidence":0.91}`)
	linked := fields{"artifacts": "proposal-0001", "decision_sha256": fmt.Sprintf("%x", sha256.Sum256(raw))}
	for _, valid := range []bool{true, false} {
		if !valid {
			raw = []byte(`{"confidence":1}`)
		}
		if err := root.WriteFile("proposal-0001/decision.json", raw, 0600); err != nil {
			t.Fatal(err)
		}
		d, err := group(root, linked, "proposals.jsonl").decision()
		if valid && (err != nil || fmt.Sprint(d["confidence"]) != "0.91") || !valid && (err == nil || d != nil) {
			t.Fatal(valid, d, err)
		}
	}
}
