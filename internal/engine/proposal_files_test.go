// SPDX-License-Identifier: GPL-3.0-only
package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/audit"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestVerifiedConflictDeletionIsExplicitInAudit(t *testing.T) {
	for _, mode := range []string{"automatic", "interactive"} {
		t.Run(mode, func(t *testing.T) {
			g, f := fixture(t)
			f.Edits["file.txt"] = nil
			e := newEngine(t, g, f)
			e.In = strings.NewReader("a\n")
			r := run(t, e, engine.Request{Operation: "merge", Target: "main", Interactive: mode == "interactive"})
			if testutil.Must(t, g, "ls-tree", "--name-only", "HEAD", "--", "file.txt") != "" {
				t.Fatal("conflict deletion missing from commit")
			}
			var out bytes.Buffer
			if err := audit.Conflicts(t.Context(), g, nil, &r.Directory, "1", "", true, &out, &out); err != nil {
				t.Fatal(err)
			}
			var detail map[string]any
			if err := json.Unmarshal(out.Bytes(), &detail); err != nil {
				t.Fatal(err)
			}
			for name, data := range map[string]map[string]any{"manifest": view(t, r), "conflicts": detail} {
				c := data["conflicts"].([]any)[0].(map[string]any)
				if c["index_verified"] != true || c["comparison"] != "same" {
					t.Fatal(name, c)
				}
				for _, key := range []string{"index_entry", "integrated_entry"} {
					if value, ok := c[key]; !ok || value != nil {
						t.Errorf("%s must record %s as null for a verified deletion", name, key)
					}
				}
			}
		})
	}
}

func TestProposalDeletesPreviouslyCleanFile(t *testing.T) {
	for _, mode := range []string{"automatic", "interactive"} {
		t.Run(mode, func(t *testing.T) {
			g, f := fixture(t)
			testutil.Commit(t, g, "extra", "text", "extra")
			f.Edits["extra"] = nil
			e := newEngine(t, g, f)
			e.In = strings.NewReader("a\n")
			run(t, e, engine.Request{Operation: "merge", Target: "main", Interactive: mode == "interactive"})
			if status := testutil.Must(t, g, "status", "--porcelain"); status != "" {
				t.Fatal(status)
			}
			if path := testutil.Must(t, g, "ls-tree", "--name-only", "HEAD", "--", "extra"); path != "" {
				t.Fatal("deletion missing from commit")
			}
		})
	}
}

func TestEngineChecksAddedSeparatorsAfterResolverReturns(t *testing.T) {
	for _, name := range []string{"headings", "residual separator"} {
		t.Run(name, func(t *testing.T) {
			g, f := fixture(t)
			const title = "Testing\n=======\n\n"
			testutil.Commit(t, g, "file.txt", title+"feature\n", "add heading")
			content := title + "Grouping\n========\n\ncombined\n"
			if name == "residual separator" {
				content += "=======\n"
			}
			f.Edits["file.txt"] = &content
			r, err := newEngine(t, g, f).Run(t.Context(), engine.Request{Operation: "merge", Target: "main"})
			if name == "headings" {
				if err != nil || !r.Integrated || testutil.Must(t, g, "show", "HEAD:file.txt") != strings.TrimSpace(content) {
					t.Fatalf("heading preservation: integrated=%t, err=%v", r.Integrated, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "file.txt (line 8: =======)") || r.Integrated || r.ResolverCalls != 1 || testutil.Must(t, g, "ls-files", "-u") == "" {
				t.Fatalf("expected unmerged index without retry: integrated=%t, calls=%d, err=%v", r.Integrated, r.ResolverCalls, err)
			}
		})
	}
}

func TestSupportingFileUsesCustomMarkers(t *testing.T) {
	g, f := fixture(t)
	testutil.Commit(t, g, ".gitattributes", "extra conflict-marker-size=3\n", "attr")
	testutil.Commit(t, g, "extra", "text", "extra")
	content := "<<< HEAD\na\n===\nb\n>>> main\n"
	f.Edits["extra"] = &content
	r, err := newEngine(t, g, f).Run(context.Background(), engine.Request{Operation: "merge", Target: "main"})
	if err == nil || !strings.Contains(err.Error(), "conflict markers") || r.Integrated {
		t.Fatalf("accepted extra file with custom conflict markers: %s", testutil.Must(t, g, "show", "HEAD:extra"))
	}
}
