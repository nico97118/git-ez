// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package resolver_test

import (
	"context"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
	"strings"
	"testing"
)

func TestStrictDecision(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `{"rationale":"why"}`, `{"rationale":"","confidence":1}`, `{"rationale":"why","confidence":true}`, `{"rationale":"why","confidence":null}`, `{"rationale":"why","confidence":-1}`, `{"rationale":"why","confidence":1.1}`, `{"rationale":"why","confidence":1,"extra":0}`, `{"rationale":"why","confidence":1e999}`} {
		if _, e := resolver.ParseDecision([]byte(raw)); e == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	d, e := resolver.ParseDecision([]byte(`{"rationale":"Combined both intents","confidence":0.9}`))
	if e != nil || d.Confidence != .9 {
		t.Fatal(d, e)
	}
}
func TestDeterministicResolverNeverStagesOrContinues(t *testing.T) {
	g := testutil.Conflicted(t)
	head := testutil.Must(t, g, "rev-parse", "HEAD")
	index := testutil.Must(t, g, "ls-files", "--stage")
	text := "combined\n"
	f := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Combined intent", Confidence: .95}}
	d, e := f.Resolve(context.Background(), resolver.Stop{Operation: "merge", Worktree: g.Dir, Conflicts: []resolver.Conflict{{Path: "file.txt"}}})
	if e != nil || d.Validate() != nil || len(f.Calls) != 1 {
		t.Fatal(d, e)
	}
	if testutil.Must(t, g, "rev-parse", "HEAD") != head || testutil.Must(t, g, "ls-files", "--stage") != index {
		t.Fatal("resolver took lifecycle ownership")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = f.Resolve(ctx, resolver.Stop{}); e == nil || len(f.Calls) != 1 {
		t.Fatal("cancelled resolver executed")
	}
}

func TestConflictAssessments(t *testing.T) {
	raw := `{"confidence":1,"rationale":"overall","conflicts":[{"conflict_id":"a","strategy":"combine","confidence":0,"rationale":"local","risks":[]}]}`
	d, err := resolver.ParseDecision([]byte(raw))
	if err != nil || d.ValidateFor([]resolver.Conflict{{ID: "a"}}) != nil {
		t.Fatal(d, err)
	}
	for _, set := range [][]resolver.Conflict{{{ID: "b"}}, {{ID: "a"}, {ID: "b"}}} {
		if d.ValidateFor(set) == nil {
			t.Fatal(set)
		}
	}
	for _, bad := range []string{"", `"confidence":null,`, `"confidence":1,"confidence":0,`, `"confidence":0,"extra":1,`} {
		if _, err := resolver.ParseDecision([]byte(strings.Replace(raw, `"confidence":0,`, bad, 1))); err == nil {
			t.Fatal(bad)
		}
	}
}
