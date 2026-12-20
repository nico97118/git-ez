// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/testutil"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func consult(ctx context.Context, g git.Client, action string, id, path *string, verbose bool, warnings io.Writer) (string, error) {
	var out strings.Builder
	e := ConsultTo(ctx, g, action, id, path, verbose, warnings, &out, &out)
	return out.String(), e
}

func promotedJournal(gitdir string, view fields, secrets ...string) (*journal.Journal, error) {
	j, err := journal.Scratch(gitdir, view, secrets...)
	if err != nil {
		return nil, err
	}
	if err = j.Promote(); err != nil {
		return nil, errors.Join(err, j.Close())
	}
	return j, nil
}

func fixture(t *testing.T) (git.Client, *journal.Journal) {
	t.Helper()
	g := testutil.Repo(t)
	common, e := g.CommonDir(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	j, e := promotedJournal(common, map[string]any{"created_at": "2000-01-01T00:00:00Z", "operation": "merge", "branch": "main", "reviews": []any{}}, "synthetic-secret")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { j.Close() })
	return g, j
}
func TestSchemaV4OfflineConsultation(t *testing.T) {
	path, e := filepath.Abs("testdata/schema-v4")
	if e != nil {
		t.Fatal(e)
	}
	for _, verbose := range []bool{false, true} {
		text, e := consult(context.Background(), git.Client{}, "show", nil, &path, verbose, io.Discard)
		if e != nil || !strings.Contains(text, "0.95") || !strings.Contains(text, "+combined") {
			t.Fatal(text, e)
		}
		if strings.Contains(text, "synthetic-reference-secret") {
			t.Fatal("reference credential escaped writer")
		}
		if verbose && (!strings.Contains(text, "fixture-message") || !strings.Contains(text, "git diff")) {
			t.Fatal("session events missing")
		}
	}
	g, j := fixture(t)
	text, e := consult(context.Background(), g, "list", nil, nil, false, io.Discard)
	if e != nil || !strings.Contains(text, filepath.Base(j.Directory)) {
		t.Fatal(text, e)
	}
	prefix := filepath.Base(j.Directory)[:8]
	text, e = consult(context.Background(), g, "show", &prefix, nil, false, io.Discard)
	if e != nil || !strings.Contains(text, "Unfinished record") {
		t.Fatal(text, e)
	}
	other, e := promotedJournal(filepath.Dir(filepath.Dir(j.Directory)), map[string]any{"operation": "merge", "branch": "main"})
	if e != nil {
		t.Fatal(e)
	}
	other.Close()
	// Explicit copied-path inspection does not require basename/id agreement.
	copy := t.TempDir()
	raw, e := os.ReadFile(filepath.Join(j.Directory, "run.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(copy, "run.json"), raw, 0400); e != nil {
		t.Fatal(e)
	}
	if _, e = consult(context.Background(), git.Client{}, "show", nil, &copy, false, io.Discard); e != nil {
		t.Fatal(e)
	}
}
func TestListWarnsAboutUnreadableReport(t *testing.T) {
	g, j := fixture(t) // A journal can be visible before its report is published.
	gitdir, err := g.GitDir(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	damaged, old := journal.ID(), journal.ID()
	for id, version := range map[string]int{damaged: journal.ExecutionReportVersion, old: 1} {
		report := journal.ExecutionReport{
			SchemaVersion: version,
			Summary:       journal.Summary{SchemaVersion: 1, ExecutionID: id}, // missing outcome
		}
		if err := journal.PublishExecutionReport(gitdir, report); err != nil {
			t.Fatal(err)
		}
	}
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			var warnings, out strings.Builder
			if format == "json" {
				if err := ListJSON(t.Context(), g, &warnings, &out); err != nil || !json.Valid([]byte(out.String())) {
					t.Fatal(err, out.String())
				}
			} else if err := ConsultTo(t.Context(), g, "list", nil, nil, false, &warnings, &out, &out); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(warnings.String(), damaged) || strings.Count(warnings.String(), "\n") != 1 {
				t.Fatalf("expected one warning for %s, got %q", damaged, warnings.String())
			}
			if !strings.Contains(out.String(), filepath.Base(j.Directory)) || strings.Contains(out.String(), damaged) || strings.Contains(out.String(), old) {
				t.Fatal(out.String())
			}
		})
	}
}

func TestUnreadableMissingAndUnsafeEvidenceIsExplicit(t *testing.T) {
	g, j := fixture(t)
	j.View["reviews"] = []any{map[string]any{"attempt": 1, "status": "failed", "decision": "stop", "application": "not_staged", "artifacts": "proposal-0001"}}
	if e := j.Save(); e != nil {
		t.Fatal(e)
	}
	text, e := consult(context.Background(), g, "show", nil, nil, false, io.Discard)
	if e != nil || !strings.Contains(text, "Capture unavailable") || !strings.Contains(text, "File capture unavailable") {
		t.Fatal(text, e)
	}
	outside := t.TempDir()
	if e = os.WriteFile(filepath.Join(outside, "private"), []byte("must-not-be-read"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(outside, filepath.Join(j.Directory, "proposal-0001")); e != nil {
		t.Fatal(e)
	}
	text, e = consult(context.Background(), g, "show", nil, nil, true, io.Discard)
	if e != nil || strings.Contains(text, "must-not-be-read") || !strings.Contains(text, "Unsafe evidence link") {
		t.Fatal(text, e)
	}
	bad := filepath.Join(filepath.Dir(j.Directory), "corrupt")
	if e = os.Mkdir(bad, 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(bad, "run.json"), []byte("{broken"), 0600); e != nil {
		t.Fatal(e)
	}
	var warnings strings.Builder
	if _, e = consult(context.Background(), g, "list", nil, nil, false, &warnings); e != nil || !strings.Contains(warnings.String(), "unreadable journal") {
		t.Fatal(warnings.String(), e)
	}
	if _, e = consult(context.Background(), g, "show", nil, &bad, false, io.Discard); e == nil {
		t.Fatal("corrupt manifest accepted")
	}
	root, e := openRoot(j.Directory)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	for _, name := range []string{"../private", "/private", "proposal-0001/private"} {
		if _, e = read(root, name, 1024); e == nil {
			t.Fatal("unsafe artifact read", name)
		}
	}
}
func TestDiscoveryPrefixAmbiguityAndRecordedDate(t *testing.T) {
	g, j := fixture(t)
	prefix := filepath.Base(j.Directory)[:8]
	other := filepath.Join(filepath.Dir(j.Directory), prefix+"older")
	if e := os.Mkdir(other, 0700); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(j.Directory, "run.json"))
	if e != nil {
		t.Fatal(e)
	}
	var d map[string]any
	if e = json.Unmarshal(raw, &d); e != nil {
		t.Fatal(e)
	}
	d["id"] = filepath.Base(other)
	d["created_at"] = "2000-01-01T00:00:00Z"
	raw, _ = json.Marshal(d)
	if e = os.WriteFile(filepath.Join(other, "run.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = consult(context.Background(), g, "show", &prefix, nil, false, io.Discard); e == nil || !strings.Contains(e.Error(), "Ambiguous") {
		t.Fatal(e)
	}
	text, e := consult(context.Background(), g, "show", nil, nil, false, io.Discard)
	if e != nil || !strings.Contains(text, "Run: "+filepath.Base(j.Directory)) {
		t.Fatal(text, e)
	}
}

func TestReferencedMissingOrEscapingFileIsDiagnosedWithoutReadingOutside(t *testing.T) {
	g, j := fixture(t)
	child, e := j.Child("proposal-0001")
	if e != nil {
		t.Fatal(e)
	}
	defer child.Close()
	if e = child.Write("worktree.diff", []byte("proposal diff")); e != nil {
		t.Fatal(e)
	}
	if e = child.JSON("files.json", []any{map[string]any{"path": "file.txt", "state": "file", "artifact": "../outside/private"}, map[string]any{"path": "missing.txt", "state": "file", "artifact": "absent.txt"}}); e != nil {
		t.Fatal(e)
	}
	j.View["reviews"] = []any{map[string]any{"attempt": 1, "status": "failed", "artifacts": "proposal-0001"}}
	if e = j.Save(); e != nil {
		t.Fatal(e)
	}
	text, e := consult(context.Background(), g, "show", nil, nil, false, io.Discard)
	if e != nil || strings.Count(text, "File artifact unavailable or unsafe") != 2 {
		t.Fatal(text, e)
	}
}

// The reader streams artifacts larger than the former 64 MiB ceiling without
// building a report string or requiring model credentials.
func TestLargeArtifactConsultationStreamsWithoutAdmissionCeiling(t *testing.T) {
	g, j := fixture(t)
	capture, err := j.Capture("large.stdout")
	if err != nil {
		t.Fatal(err)
	}
	block := strings.Repeat("x", 64<<10)
	for range 1025 {
		if _, err = io.WriteString(capture, block); err != nil {
			t.Fatal(err)
		}
	}
	if err = capture.Close(); err != nil {
		t.Fatal(err)
	}
	out := &countWriter{}
	path := j.Directory
	if err = ConsultTo(context.Background(), g, "show", nil, &path, true, io.Discard, out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if out.bytes < capture.Bytes {
		t.Fatal("incomplete verbose output", out.bytes, capture.Bytes)
	}
}

type countWriter struct{ bytes int64 }

func (w *countWriter) Write(b []byte) (int, error) { w.bytes += int64(len(b)); return len(b), nil }

func TestMalformedAttemptAndSessionCollectionsAreNotTreatedAsAbsent(t *testing.T) {
	for _, key := range []string{"reviews", "sessions"} {
		for _, value := range []any{nil, "corrupt", map[string]any{}} {
			g, j := fixture(t)
			j.View[key] = value
			if err := j.Save(); err != nil {
				t.Fatal(err)
			}
			path := j.Directory
			if _, err := consult(context.Background(), g, "show", nil, &path, false, io.Discard); err == nil || !strings.Contains(err.Error(), key) {
				t.Fatal("corrupt collection treated as absent", key, err)
			}
		}
	}
}
func TestMalformedFileCollectionIsExplicit(t *testing.T) {
	for _, raw := range []string{`null`, `"corrupt"`, `{"files":"corrupt"}`} {
		g, j := fixture(t)
		child, err := j.Child("proposal-0001")
		if err != nil {
			t.Fatal(err)
		}
		if err = child.Write("files.json", []byte(raw)); err != nil {
			t.Fatal(err)
		}
		child.Close()
		j.View["reviews"] = []any{map[string]any{"attempt": 1, "status": "failed", "artifacts": "proposal-0001"}}
		if err = j.Save(); err != nil {
			t.Fatal(err)
		}
		text, err := consult(context.Background(), g, "show", nil, nil, false, io.Discard)
		if err != nil || !strings.Contains(text, "Malformed file capture") {
			t.Fatal(text, err)
		}
	}
}

func TestRequireCurrentLayout(t *testing.T) {
	_, j := fixture(t)
	for _, layout := range []any{nil, "jsonl-v1", "other"} {
		if layout == nil {
			delete(j.View, "layout")
		} else {
			j.View["layout"] = layout
		}
		if err := j.Save(); err != nil {
			t.Fatal(err)
		}
		if _, err := decodeRun(j.Directory); err == nil || !strings.Contains(err.Error(), "Unsupported audit layout") {
			t.Fatalf("layout %v: %v", layout, err)
		}
	}
}

func TestUnidentifiedToolEventsStayIncomplete(t *testing.T) {
	_, j := fixture(t)
	child, err := j.Child("agent-example")
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close()
	raw := `{"event":"tool_started","sequence":1,"data":{"name":"read"}}
{"event":"tool_result","sequence":2,"data":{"name":"read","failed":false}}
`
	if err := child.Write("events.jsonl", []byte(raw)); err != nil {
		t.Fatal(err)
	}
	root, err := openRoot(j.Directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	actions, err := timeline(root, fields{"artifacts": "agent-example"}, "file.txt")
	if err == nil || len(actions) != 0 {
		t.Fatal(actions, err)
	}
}
