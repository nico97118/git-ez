// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package application_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/journal"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/testutil"
	"github.com/xeipuuv/gojsonschema"
)

func TestExecutionReportHandoffAcrossLinkedWorktrees(t *testing.T) {
	// Concurrent invocations need independent process working directories.
	if os.Getenv("GIT_EZ_TEST_HANDOFF") == "1" {
		os.Exit(cli.RunCLI(t.Context(), flag.Args(), "test", cli.Streams{Out: os.Stdout, Err: os.Stderr}, application.Application{Version: "test"}))
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Repo(t)
	testutil.Commit(t, g, "base", "base", "base")
	testutil.Must(t, g, "checkout", "-b", "feature")
	target := testutil.Commit(t, g, "new", "new", "new")
	testutil.Must(t, g, "checkout", "main")
	testutil.Must(t, g, "config", "ez.model", "fixture")
	linked := filepath.Join(t.TempDir(), "linked")
	testutil.Must(t, g, "worktree", "add", "-b", "linked", linked)

	app := application.Application{Version: "test"}
	type invocation struct {
		code        int
		id          string
		diagnostics string
		readErr     error
	}
	run := func(dir, file string, check bool) invocation {
		args := []string{"-test.run=^TestExecutionReportHandoffAcrossLinkedWorktrees$", "--", "merge", "feature", "--run-id-file", file}
		if check {
			args = append(args, "--check", "false")
		}
		cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_EZ_TEST_HANDOFF=1")
		output, err := cmd.CombinedOutput()
		if err != nil && cmd.ProcessState == nil {
			return invocation{code: -1, readErr: err}
		}
		data, err := os.ReadFile(file)
		return invocation{cmd.ProcessState.ExitCode(), strings.TrimSpace(string(data)), string(output), err}
	}
	first := filepath.Join(t.TempDir(), "first")
	second := filepath.Join(t.TempDir(), "second")
	linkedRun := make(chan invocation, 1)
	go func() { linkedRun <- run(linked, second, true) }()
	a, b := run(g.Dir, first, false), <-linkedRun
	if a.readErr != nil || b.readErr != nil || a.code != 0 || b.code != 0 ||
		a.id == b.id || !journal.IsExecutionID(a.id) || !journal.IsExecutionID(b.id) {
		t.Fatalf("main: %+v\nlinked: %+v", a, b)
	}
	for _, tc := range []struct {
		dir, selector, id string
		code              int
	}{
		{g.Dir, a.id, a.id, a.code},
		{linked, b.id, b.id, b.code},
		{g.Dir, "", a.id, a.code},
		{linked, "--latest", b.id, b.code},
	} {
		t.Chdir(tc.dir)
		report := readExecutionReport(t, app, tc.selector)
		usage := report.Summary.LLM.Usage["total_tokens"]
		if report.SchemaVersion != 2 || report.Summary.ExecutionID != tc.id || report.Summary.Outcome.ExitCode != tc.code ||
			!report.Summary.Outcome.IntegrationCompleted || report.AuditPath != nil ||
			report.ResultOID == nil || *report.ResultOID != target ||
			report.Summary.Validation.Executions != 0 || report.UnmergedPaths == nil || *report.UnmergedPaths != 0 ||
			usage.Status != "complete" || usage.Value == nil || *usage.Value != 0 {
			t.Fatalf("%s: %+v", tc.selector, report)
		}
	}
	var out, diagnostics bytes.Buffer
	streams := cli.Streams{Out: &out, Err: &diagnostics}
	t.Chdir(linked)
	if code := cli.RunCLI(context.Background(), []string{"audit", a.id, "show", "--format=json"}, "test", streams, app); code == 0 {
		t.Fatal("foreign report was accessible", out.String())
	}
	out.Reset()
	diagnostics.Reset()
	if code := cli.RunCLI(context.Background(), []string{"audit", "list"}, "test", streams, app); code != 0 ||
		!strings.Contains(out.String(), b.id) || strings.Contains(out.String(), a.id) {
		t.Fatal(code, out.String(), diagnostics.String())
	}
	out.Reset()
	diagnostics.Reset()
	moved := filepath.Join(t.TempDir(), "moved")
	t.Chdir(g.Dir)
	testutil.Must(t, g, "worktree", "move", linked, moved)
	t.Chdir(moved)
	if code := cli.RunCLI(context.Background(), []string{"audit"}, "test", streams, app); code != 0 || !strings.Contains(out.String(), b.id) {
		t.Fatal(code, out.String(), diagnostics.String())
	}
	// Reusing a path must neither replace its ID nor start another integration.
	reused := run(g.Dir, first, false)
	if reused.code == 0 || reused.id != a.id || reused.readErr != nil {
		t.Fatalf("%+v", reused)
	}
	gitdir := testutil.Must(t, g, "rev-parse", "--absolute-git-dir")
	entries, err := os.ReadDir(journal.AuditDir(gitdir, a.id))
	if err != nil || len(entries) != 1 || entries[0].Name() != journal.ExecutionReportName || !entries[0].Type().IsRegular() {
		t.Fatal(entries, err)
	}
	out.Reset()
	diagnostics.Reset()
	t.Chdir(g.Dir)
	if code := cli.RunCLI(context.Background(), []string{"audit", a.id, "inspect"}, "test", streams, app); code == 0 ||
		!strings.Contains(diagnostics.String(), "No assistance journal was recorded") {
		t.Fatal(code, out.String(), diagnostics.String())
	}
	archived := roundTripAuditArchive(t, app, a.id, false)
	if archived.AuditPath != nil || archived.Summary.Outcome.ExitCode != a.code {
		t.Fatalf("%+v", archived)
	}
}

func TestSignaledNativeContinuationReport(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	g := testutil.Conflicted(t)
	t.Chdir(g.Dir)

	// Signal only the foreground Git child. Keep git-ez and its context alive.
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	const wrapper = `#!/bin/sh
if [ "$1" = merge ] && [ "$2" = --continue ]; then
	kill -TERM "$$"
fi
exec "$GIT_EZ_TEST_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_EZ_TEST_GIT", realGit)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	app := application.Application{Version: "test"}
	var out, diag bytes.Buffer
	want := -int(syscall.SIGTERM)
	args := []string{"merge", "--continue", "--run-id-file", "id"}
	if code := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diag}, app); code != want {
		t.Fatalf("native status %d, want %d: %s", code, want, diag.String())
	}
	raw, err := os.ReadFile("id")
	if err != nil {
		t.Fatal(err, diag.String())
	}
	id := strings.TrimSpace(string(raw))
	local := readExecutionReport(t, app, "--latest")
	archived := roundTripAuditArchive(t, app, id, false)
	for _, report := range []journal.ExecutionReport{local, archived} {
		s := report.Summary
		if s.ExecutionID != id || !s.Operation.Continuation || s.Outcome.Status != "failed" ||
			s.Outcome.ExitCode != want || s.Outcome.IntegrationCompleted {
			t.Fatal(s.ExecutionID, s.Outcome)
		}
	}
}

func TestAuditPrefixSkipsUnsupportedReports(t *testing.T) {
	g := testutil.Repo(t)
	t.Chdir(g.Dir)
	gitdir := testutil.Must(t, g, "rev-parse", "--absolute-git-dir")
	const prefix = "abcdef01"
	current := prefix + strings.Repeat("0", 24)
	old := prefix + strings.Repeat("1", 24)
	for id, version := range map[string]int{current: journal.ExecutionReportVersion, old: 1} {
		report := journal.ExecutionReport{SchemaVersion: version, Summary: journal.Summary{SchemaVersion: 1, ExecutionID: id, Outcome: journal.OutcomeSummary{Status: "success"}}}
		if err := journal.PublishExecutionReport(gitdir, report); err != nil {
			t.Fatal(err)
		}
	}

	app := application.Application{Version: "test"}
	var out, diagnostics bytes.Buffer
	streams := cli.Streams{Out: &out, Err: &diagnostics}
	if code := cli.RunCLI(t.Context(), []string{"__complete", "audit", prefix}, "test", streams, app); code != 0 || out.String() != current+"\n" {
		t.Error(code, out.String(), diagnostics.String())
	}
	if got := readExecutionReport(t, app, prefix).Summary.ExecutionID; got != current {
		t.Fatalf("prefix selected %s, want %s", got, current)
	}
}

func TestExecutionReportLinksAssistedAudit(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--abort")
	testutil.Must(t, g, "config", "ez.model", "fixture")
	linked := filepath.Join(t.TempDir(), "team's assisted worktree")
	testutil.Must(t, g, "worktree", "add", "-b", "assisted", linked)
	gitdir := testutil.Must(t, g, "-C", linked, "rev-parse", "--absolute-git-dir")
	text := "combined\n"
	fake := &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Preserve both intentions", Confidence: .95}}
	app := application.Application{Version: "test", Resolver: fake}
	file := filepath.Join(t.TempDir(), "run-id")
	var out, diagnostics bytes.Buffer
	t.Chdir(linked)
	code := cli.RunCLI(context.Background(), []string{"merge", "feature", "-y", "--run-id-file", file}, "test", cli.Streams{Out: &out, Err: &diagnostics}, app)
	raw, err := os.ReadFile(file)
	if code != 0 || err != nil {
		t.Fatal(code, err, diagnostics.String())
	}
	id := strings.TrimSpace(string(raw))
	report := readExecutionReport(t, app, id)
	if report.AuditPath == nil || *report.AuditPath != filepath.Join(gitdir, "ez", "audits", id, "evidence.audit") ||
		report.Summary.Conflicts.Encountered != 1 || report.Summary.Conflicts.ResolvedByLLM != 1 ||
		!strings.Contains(diagnostics.String(), "View audit: git -C "+shellQuote(report.Worktree)+" ez audit "+id+" show\n") {
		t.Fatalf("%+v\n%s", report, diagnostics.String())
	}
	if _, err := os.Stat(*report.AuditPath); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args     []string
		detailed bool
	}{
		{[]string{id, "show"}, false},
		{[]string{id[:8], "show"}, false},
		{[]string{"show", "--path", filepath.Dir(*report.AuditPath)}, false},
		{[]string{"inspect"}, true},
		{[]string{id[:8], "inspect"}, true},
	} {
		out.Reset()
		diagnostics.Reset()
		args := append([]string{"audit"}, tc.args...)
		code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diagnostics}, app)
		if code != 0 || !strings.Contains(out.String(), id) ||
			strings.Contains(out.String(), "Preserve both intentions") != tc.detailed ||
			strings.Contains(out.String(), "Audit ID:") == tc.detailed {
			t.Fatal(args, code, out.String(), diagnostics.String())
		}
	}
	archived := roundTripAuditArchive(t, app, id, true)
	if archived.AuditPath == nil || *archived.AuditPath != "run.json" || archived.Summary.Conflicts.ResolvedByLLM != 1 {
		t.Fatalf("%+v", archived)
	}
	// The detailed manifest also embeds metrics, but is not a final report.
	flat := filepath.Join(filepath.Dir(*report.AuditPath), journal.ExecutionReportName)
	if err := os.Remove(flat); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	diagnostics.Reset()
	code = cli.RunCLI(context.Background(), []string{"audit", id, "show", "--format=json"}, "test", cli.Streams{Out: &out, Err: &diagnostics}, app)
	if code == 0 || out.Len() != 0 || !strings.Contains(diagnostics.String(), "No finalized execution report") {
		t.Fatal(code, out.String(), diagnostics.String())
	}
}

func readExecutionReport(t *testing.T, app application.Application, selector string) journal.ExecutionReport {
	t.Helper()
	var out, diagnostics bytes.Buffer
	args := []string{"audit", "show", "--format=json"}
	if selector != "" {
		if selector == "--latest" {
			args = append(args, selector)
		} else {
			args = append([]string{"audit", selector}, args[1:]...)
		}
	}
	if code := cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diagnostics}, app); code != 0 {
		t.Fatal(code, diagnostics.String())
	}
	var report journal.ExecutionReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err, out.String())
	}
	return report
}

func roundTripAuditArchive(t *testing.T, app application.Application, id string, detailed bool) journal.ExecutionReport {
	t.Helper()
	outside := t.TempDir()
	path := filepath.Join(outside, "export.audit")
	var out, diagnostics bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		diagnostics.Reset()
		return cli.RunCLI(context.Background(), args, "test", cli.Streams{Out: &out, Err: &diagnostics}, app)
	}
	args := []string{"audit", id, "export", "--output", path}
	if code := run(args...); code != 0 || strings.TrimSpace(out.String()) != path {
		t.Fatal(code, out.String(), diagnostics.String())
	}
	if code := run(args...); code == 0 {
		t.Fatal("export replaced an existing archive")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(outside); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	}()
	if code := run("audit", "show", "--path", path, "--format=json"); code != 0 {
		t.Fatal(code, diagnostics.String())
	}
	var report journal.ExecutionReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Summary.ExecutionID != id {
		t.Fatal(err, out.String())
	}
	if code := run("audit", "conflicts", "--path", path, "--format=json"); code != 0 || !json.Valid(out.Bytes()) || bytes.Contains(out.Bytes(), []byte{27}) {
		t.Fatal(code, out.String(), diagnostics.String())
	}
	if code := run("audit", "conflicts", "--ui=plain", "--path", path); code != 0 || !strings.Contains(out.String(), id) {
		t.Fatal(code, out.String(), diagnostics.String())
	}
	list := out.String()
	for _, mode := range []string{"auto", "rich"} {
		if code := run("audit", "conflicts", "--ui="+mode, "--path", path); code != 0 || out.String() != list || diagnostics.Len() != 0 {
			t.Fatal(mode, code, out.String(), diagnostics.String())
		}
	}
	if code := run("audit", "conflicts", "--ui=rich", "--format=json", "--path", path); code != 0 || !json.Valid(out.Bytes()) {
		t.Fatal(code, out.String())
	}
	if detailed {
		if code := run("audit", "conflicts", "1", "--path", path, "--format=json"); code != 0 {
			t.Fatal(code, diagnostics.String())
		}
		var view struct {
			Detail struct {
				Patch   string           `json:"patch_text"`
				Reviews []map[string]any `json:"reviews"`
			} `json:"detail"`
		}
		if err := json.Unmarshal(out.Bytes(), &view); err != nil || !strings.Contains(view.Detail.Patch, "-<<<<<<<") || !strings.Contains(view.Detail.Patch, "+combined") || len(view.Detail.Reviews) != 1 {
			t.Fatal(err, out.String())
		}
		if code := run("audit", "conflicts", "1", "--path", path); code != 0 || !strings.Contains(out.String(), view.Detail.Patch) {
			t.Fatal(code, out.String())
		}
		if code := run("audit", "conflicts", "99", "--path", path); code == 0 {
			t.Fatal("unknown conflict")
		}
		if code := run("audit", "inspect", "--path", path); code != 0 ||
			!strings.Contains(out.String(), "Preserve both intentions") {
			t.Fatal(code, out.String(), diagnostics.String())
		}
	}
	return report
}

// Resolve local schema references before tests change to a temporary repository.
func schemaDirectory(t *testing.T) string {
	t.Helper()
	schemas, err := filepath.Abs("../../docs")
	if err != nil {
		t.Fatal(err)
	}
	return schemas
}

func publishedSchema(t *testing.T, schemas, name string) *gojsonschema.Schema {
	t.Helper()
	// The published contracts use the draft 7 subset supported by
	// the existing validator. Resolve the summary reference locally.
	loader := gojsonschema.NewSchemaLoader()
	loader.AutoDetect = false
	loader.Draft = gojsonschema.Draft7
	file := url.URL{Scheme: "file", Path: filepath.Join(schemas, name+".schema.json")}
	schema, err := loader.Compile(gojsonschema.NewReferenceLoader(file.String()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func checkPublishedJSON(t *testing.T, schemas, name string, raw []byte) {
	t.Helper()
	if !json.Valid(raw) {
		t.Fatal("expected exactly one JSON document on stdout")
	}
	schema := publishedSchema(t, schemas, name)
	result, err := schema.Validate(gojsonschema.NewBytesLoader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Valid() {
		t.Fatal(result.Errors())
	}
}

func TestLiveProbeSchemaRequiresDistinctChecks(t *testing.T) {
	schema := publishedSchema(t, schemaDirectory(t), "probe-live-v1")
	const success = `{
		"schema_version":1, "provider":"ollama", "model":"fixture", "base_url":"http://localhost",
		"status":"compatible", "model_calls":3, "checks":[
			{"name":"chat","ok":true},
			{"name":"tool_call","ok":true,"response":{}},
			{"name":"tool_result_roundtrip","ok":true}
		]
	}`
	if result, err := schema.Validate(gojsonschema.NewStringLoader(success)); err != nil || !result.Valid() {
		t.Fatal("rejected a complete compatibility report", err)
	}
	for _, tc := range []struct{ missing, duplicate string }{
		{"chat", "tool_call"},
		{"tool_call", "chat"},
		{"tool_result_roundtrip", "chat"},
	} {
		raw := strings.Replace(success, tc.missing, tc.duplicate, 1)
		result, err := schema.Validate(gojsonschema.NewStringLoader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if result.Valid() {
			t.Errorf("accepted compatibility without %s", tc.missing)
		}
	}
}

func TestCLIJSONMatchesPublishedSchemas(t *testing.T) {
	schemas := schemaDirectory(t)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "config", "ez.model", "fixture")
	t.Chdir(g.Dir)
	text := "combined\n"
	app := application.Application{Version: "test", Resolver: &testutil.FakeResolver{
		Edits:    map[string]*string{"file.txt": &text},
		Decision: resolver.Decision{Rationale: "Combine both intentions", Confidence: .95},
	}}
	run := func(t *testing.T, args ...string) []byte {
		t.Helper()
		var out, diag bytes.Buffer
		if code := cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diag}, app); code != 0 {
			t.Fatal(args, code, diag.String())
		}
		return out.Bytes()
	}
	run(t, "resolve", "-y")
	for _, tc := range []struct {
		schema string
		args   []string
	}{
		{"probe-offline-v1", []string{"probe", "--offline"}},
		{"audit/run-list-v1", []string{"audit", "list"}},
		{"audit/execution-report-v2", []string{"audit", "show"}},
		{"audit/conflict-view-v2", []string{"audit", "conflicts"}},
		{"audit/conflict-view-v2", []string{"audit", "conflicts", "1"}},
	} {
		t.Run(strings.Join(tc.args, "-"), func(t *testing.T) {
			raw := run(t, append(tc.args, "--format=json")...)
			checkPublishedJSON(t, schemas, tc.schema, raw)
		})
	}
}

func TestResolveSuccessMatchesJournal(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "config", "ez.model", "fixture")
	text := "combined\n"
	app := application.Application{Version: "test", Resolver: &testutil.FakeResolver{Edits: map[string]*string{"file.txt": &text}, Decision: resolver.Decision{Rationale: "Combine both intentions", Confidence: .95}}}
	var out, diagnostics bytes.Buffer
	t.Chdir(g.Dir)
	code := cli.RunCLI(context.Background(), []string{"resolve", "-y"}, "test", cli.Streams{Out: &out, Err: &diagnostics}, app)
	if code != 0 {
		t.Fatal(code, diagnostics.String())
	}
	report := readExecutionReport(t, app, "--latest")
	if report.AuditPath == nil {
		t.Fatal("missing journal")
	}
	archive, err := zip.OpenReader(*report.AuditPath)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	raw, err := fs.ReadFile(&archive.Reader, "run.json")
	if err != nil {
		t.Fatal(err)
	}
	var run struct {
		Summary journal.Summary `json:"execution_summary"`
	}
	if err := json.Unmarshal(raw, &run); err != nil {
		t.Fatal(err)
	}
	result := report.Summary.Outcome
	if run.Summary.Outcome != result {
		t.Fatalf("journal %+v, report %+v", run.Summary.Outcome, result)
	}
	if result.Status != "success" || result.IntegrationCompleted || result.Failure != nil {
		t.Fatalf("outcome %+v, failure %+v", result, result.Failure)
	}
}

func TestReviewQuitPreservesProposalCheckInExport(t *testing.T) {
	schemas := schemaDirectory(t)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, check := range []string{"true", "false"} {
		t.Run(check, func(t *testing.T) {
			g := testutil.Conflicted(t)
			testutil.Must(t, g, "merge", "--abort")
			testutil.Must(t, g, "config", "ez.model", "fixture")
			testutil.Must(t, g, "config", "ez.validationAttempts", "1")
			text := "combined\n"
			app := application.Application{Version: "test", Resolver: &testutil.FakeResolver{
				Edits:    map[string]*string{"file.txt": &text},
				Decision: resolver.Decision{Rationale: "Combine both intentions", Confidence: .95},
			}}
			var out, diagnostics bytes.Buffer
			streams := cli.Streams{In: strings.NewReader("q\n"), Out: &out, Err: &diagnostics}
			t.Chdir(g.Dir)
			args := []string{"merge", "feature", "--ui=plain", "--check", check, "--record-conflict"}
			if code := cli.RunCLI(context.Background(), args, "test", streams, app); code == 0 {
				t.Fatal("expected interrupted review")
			}
			if !strings.Contains(diagnostics.String(), gitAt(g.Dir)+" ez merge --continue --record-conflict") {
				t.Fatal(diagnostics.String())
			}
			report := readExecutionReport(t, app, "--latest")
			raw, err := os.ReadFile(*report.AuditPath)
			var run struct {
				FinishedAt time.Time       `json:"finished_at"`
				Summary    journal.Summary `json:"execution_summary"`
			}
			if err != nil || json.Unmarshal(raw, &run) != nil || !run.FinishedAt.Equal(report.Summary.Timing.FinishedAt) || run.Summary.Timing != report.Summary.Timing || run.Summary.ExecutionID != report.Summary.ExecutionID {
				t.Fatal("different execution snapshots", err, run.Summary.Timing, report.Summary.Timing)
			}
			archive := filepath.Join(t.TempDir(), "quit.audit")
			args = []string{"audit", report.Summary.ExecutionID, "export", "--output", archive}
			if code := cli.RunCLI(context.Background(), args, "test", streams, app); code != 0 {
				t.Fatal(code, diagnostics.String())
			}
			for _, args := range [][]string{
				{"audit", report.Summary.ExecutionID, "conflicts", "1", "--format=json"},
				{"audit", "conflicts", "1", "--format=json", "--path", archive},
			} {
				out.Reset()
				if code := cli.RunCLI(context.Background(), args, "test", streams, app); code != 0 {
					t.Fatal(code, diagnostics.String())
				}
				checkPublishedJSON(t, schemas, "audit/conflict-view-v2", out.Bytes())
				type validation struct{ Status string }
				var response struct {
					Version int `json:"schema_version"`
					Detail  struct {
						Reviews []struct{ Validation validation }
					}
				}
				want := "passed"
				if check == "false" {
					want = "failed"
				}
				if err := json.Unmarshal(out.Bytes(), &response); err != nil || bytes.Contains(out.Bytes(), []byte(`"final_validation"`)) || response.Version != 2 || len(response.Detail.Reviews) != 1 || response.Detail.Reviews[0].Validation.Status != want {
					t.Fatal(err, out.String())
				}
			}
			counts := report.Summary.Validation
			if report.Summary.Outcome.Status != "interrupted" || counts.Executions != 1 ||
				(check == "true" && counts.Passed != 1) || (check == "false" && counts.Failed != 1) {
				t.Fatalf("report %+v, diagnostics %s", report, diagnostics.String())
			}
		})
	}
}

func TestCLIReportHandoffOnConfigurationFailure(t *testing.T) {
	schemas := schemaDirectory(t)
	g := setupRepo(t)
	var out, diag bytes.Buffer
	run := func(want int, args ...string) {
		t.Helper()
		out.Reset()
		diag.Reset()
		streams := cli.Streams{Out: &out, Err: &diag}
		if code := cli.RunCLI(t.Context(), args, "test", streams, application.Application{Version: "test"}); code != want {
			t.Fatalf("%v: exit %d, want %d: %s", args, code, want, diag.String())
		}
	}
	// Usage errors precede dispatch. Invalid settings can still have a report.
	run(2, "merge", "--run-id-file", "id")
	if _, err := os.Stat("id"); !os.IsNotExist(err) || out.Len() != 0 || diag.Len() == 0 {
		t.Fatal("usage error published an ID or used the wrong stream", err)
	}
	run(0, "audit", "list", "--format=json")
	checkPublishedJSON(t, schemas, "audit/run-list-v1", out.Bytes())
	var list struct{ Runs []struct{ ID string } }
	if json.Unmarshal(out.Bytes(), &list) != nil || len(list.Runs) != 0 || diag.Len() != 0 {
		t.Fatal(out.String(), diag.String())
	}
	run(2, "merge", "topic", "--run-id-file", "id")
	raw, err := os.ReadFile("id")
	id := strings.TrimSpace(string(raw))
	if err != nil || !journal.IsExecutionID(id) || out.Len() != 0 || diag.Len() == 0 {
		t.Fatal("missing configuration failure handoff", err, diag.String())
	}
	run(0, "audit", id, "export", "--output", "failed.audit")
	for _, args := range [][]string{{"audit", id, "show"}, {"audit", "show", "--path", "failed.audit"}} {
		run(0, append(args, "--format=json")...)
		checkPublishedJSON(t, schemas, "audit/execution-report-v2", out.Bytes())
		var report journal.ExecutionReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil || diag.Len() != 0 ||
			report.Summary.ExecutionID != id || report.Summary.Outcome.Status != "failed" ||
			report.Summary.Outcome.ExitCode != 2 || report.Summary.Outcome.IntegrationCompleted {
			t.Fatal(args, err, diag.String())
		}
	}
	// A damaged journal must not contaminate the JSON output for healthy runs.
	testutil.Write(t, g, ".git/ez/audits/"+journal.ID()+"/run.json", "{")
	run(0, "audit", "list", "--format=json")
	checkPublishedJSON(t, schemas, "audit/run-list-v1", out.Bytes())
	if json.Unmarshal(out.Bytes(), &list) != nil || len(list.Runs) != 1 || list.Runs[0].ID != id || diag.Len() == 0 {
		t.Fatal(out.String(), diag.String())
	}
}

func TestAuditRejectsIncompleteOutcomes(t *testing.T) {
	g := setupRepo(t)
	testutil.Must(t, g, "config", "ez.model", "fixture")
	var out, diag bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		diag.Reset()
		return cli.RunCLI(t.Context(), args, "test", cli.Streams{Out: &out, Err: &diag}, application.Application{})
	}
	if code := run("merge", "missing", "--run-id-file", "id"); code != 2 {
		t.Fatal(code, diag.String())
	}
	raw, err := os.ReadFile("id")
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(string(raw))
	path := filepath.Join(".git", "ez", "audits", id, "report.json")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{
		"exit_code", "null exit", "zero exit", "status", "integration_completed", "failure", "outcome",
		"empty failure", "category", "code", "stage", "retryable", "wrong status", "wrong category", "extension",
	} {
		t.Run(field, func(t *testing.T) {
			var report map[string]any
			if err := json.Unmarshal(original, &report); err != nil {
				t.Fatal(err)
			}
			summary := report["execution_summary"].(map[string]any)
			outcome := summary["outcome"].(map[string]any)
			switch field {
			case "null exit":
				outcome["exit_code"] = nil
			case "zero exit":
				outcome["exit_code"] = 0
			case "outcome":
				delete(summary, field)
			case "empty failure":
				outcome["failure"] = map[string]any{}
			case "category", "code", "stage", "retryable":
				delete(outcome["failure"].(map[string]any), field)
			case "wrong status":
				outcome["status"] = "arbitration_required"
			case "wrong category":
				outcome["failure"].(map[string]any)["category"] = "interruption"
			case "extension":
				outcome["future"] = true
			default:
				delete(outcome, field)
			}
			raw, err := json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			writeReportArchive(t, "case.audit", raw)
			for _, args := range [][]string{{"audit", id, "show"}, {"audit", "show", "--path", "case.audit"}} {
				code := run(append(args, "--format=json")...)
				if field == "extension" {
					var result journal.ExecutionReport
					if code != 0 || json.Unmarshal(out.Bytes(), &result) != nil || result.Summary.Outcome.ExitCode != 2 {
						t.Fatal(args, code, diag.String())
					}
				} else if code != 2 || out.Len() != 0 || !strings.Contains(diag.String(), "outcome") {
					t.Fatal(args, code, diag.String())
				}
			}
		})
	}
}

func writeReportArchive(t *testing.T, path string, raw []byte) {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, err := z.Create("report.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}
