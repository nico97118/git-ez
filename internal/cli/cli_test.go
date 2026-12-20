// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/manual"
	"github.com/nico97118/git-ez-go/internal/options"
)

func TestCheckAcceptsOneShellCommand(t *testing.T) {
	const command = `printf '%s' "--help" && go test ./...`
	for _, op := range []string{"rebase", "merge", "cherry-pick"} {
		for _, option := range [][]string{{"--check", command}, {"--check=" + command}, {"--ch", command}} {
			args := append([]string{op, "main"}, option...)
			r, err := Parse(append(args, "-y", "--quiet"))
			if err != nil || r.Check != command || r.Action != Run || r.Interactive || !r.Quiet {
				t.Fatalf("Parse(%q): %+v, %v", args, r, err)
			}
		}
	}
}

func TestCheckOptionContext(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--check", "echo", "merge", "main"}, "--check is only supported"},
		{[]string{"merge", "--file", "--check", "feature"}, "--file requires a value"},
		{[]string{"merge", "main", "--c", "tool"}, "Ambiguous option --c"},
		{[]string{"merge", "main", "--check="}, "--check requires a non-empty shell command"},
		{[]string{"merge", "main", "--check", ""}, "--check requires a non-empty shell command"},
		{[]string{"merge", "main", "--check", "go", "test"}, "Unsupported arguments: test"},
	} {
		if _, err := Parse(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Parse(%q) error = %v, want %q", tc.args, err, tc.want)
		}
	}
	r, err := Parse([]string{"merge", "--run-id-file=--check", "-m--check", "main", "--check=tool --help", "--verbose"})
	if err != nil || r.RunIDFile != "--check" || r.Commit.Message == nil || *r.Commit.Message != "--check" ||
		r.Check != "tool --help" || !r.Verbose || r.Action != Run {
		t.Fatalf("option values changed: %+v, %v", r, err)
	}
	r, err = Parse([]string{"merge", "--", "--check"})
	if err != nil || r.Target == nil || *r.Target != "--check" || r.Check != "" {
		t.Fatalf("literal target changed: %+v, %v", r, err)
	}
}

func TestAssumeYesAlias(t *testing.T) {
	for _, args := range [][]string{
		{"rebase", "--continue"}, {"merge", "--continue"}, {"cherry-pick", "--continue"},
		{"revert", "--continue"}, {"resolve"}, {"stash", "pop"},
	} {
		op := strings.Join(args, " ")
		defaultRequest, err := Parse(args)
		if err != nil || !defaultRequest.Interactive || defaultRequest.UI != options.UIAuto {
			t.Fatalf("%s default: %+v, %v", op, defaultRequest, err)
		}
		for _, flag := range []string{"-i", "--interactive"} {
			if _, err := Parse(append(args, flag)); err == nil {
				t.Errorf("%s unexpectedly accepts %s", op, flag)
			}
		}
		long, err := Parse(append(args, "--assume-yes", "--quiet"))
		if err != nil || long.Interactive {
			t.Fatalf("%s --assume-yes: %+v, %v", op, long, err)
		}
		short, err := Parse(append(args, "-yq"))
		if err != nil || !reflect.DeepEqual(short, long) {
			t.Fatalf("%s -yq: %+v, %v", op, short, err)
		}
		if !strings.Contains(helpText(defaultRequest, false), "--assume-yes, -y") {
			t.Errorf("%s help omits interactive alias", op)
		}
	}
}

func TestSupportedSyntaxAndPresence(t *testing.T) {
	for _, op := range []string{"rebase", "merge", "cherry-pick"} {
		t.Run(op, func(t *testing.T) {
			r, e := Parse([]string{op, "-Skey", "main", "--signoff", "--no-signoff", "--rerere-autoupdate", "--no-rerere-autoupdate"})
			if e != nil {
				t.Fatal(e)
			}
			if *r.Target != "main" || r.Commit.Signing.Key != "key" || r.Commit.Signoff != options.Disabled || r.RerereAutoupdate != options.Disabled {
				t.Fatalf("bad options %+v", r)
			}
			plain, e := Parse([]string{op, "main"})
			if e != nil || plain.Commit.Signoff != options.Unspecified || plain.RerereAutoupdate != options.Unspecified {
				t.Fatal("omitted policy lost")
			}
		})
	}
	for _, flag := range []string{"--force-rebase", "-f", "--no-ff"} {
		r, e := Parse([]string{"rebase", "main", flag, "--ff"})
		if e != nil || r.Rebase.ForceRebase != options.Disabled {
			t.Fatalf("last policy did not win: %+v %v", r, e)
		}
	}
	r, e := Parse([]string{"merge", "--ff-only", "main", "--no-ff", "--ff", "--log", "--cleanup=scissors", "-mfirst", "-m", "second"})
	if e != nil {
		t.Fatal(e)
	}
	if r.MergeFF != "ff" || r.Commit.Log.Int64() != 20 || *r.Commit.Message != "first\n\nsecond" {
		t.Fatalf("merge fields %+v %v", r, e)
	}
}
func TestUnsupportedArgumentsAndContinuationRestrictions(t *testing.T) {
	cases := [][]string{{}, {"show"}, {"probe", "--output", "file"}, {"merge", "main", "--onto", "base"}, {"merge", "main", "--autosquash"}, {"rebase", "main", "--ff-only"}, {"cherry-pick", "main", "-x"}, {"cherry-pick", "one", "two"}, {"cherry-pick", "main", "--mainline", "1"}, {"merge", "main", "--empty=keep"}, {"rebase", "main", "--empty=invalid"}, {"merge", "main", "-m", "m", "-F", "file"}, {"audit", "show", "--check", "command"}, {"probe", "--check=command"}, {"merge", "--continue", "main"}, {"rebase", "--continue", "--no-fork-point"}, {"merge", "--continue", "--no-gpg-sign"}, {"cherry-pick", "--continue", "--no-signoff"}, {"rebase", "--continue", "--no-keep-base"}, {"merge", "--continue", "--no-rerere-autoupdate"}}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			if _, e := Parse(args); e == nil {
				t.Fatal("unsupported request accepted")
			}
		})
	}
	for _, op := range []string{"merge", "cherry-pick", "revert"} {
		for _, args := range [][]string{{op, "--continue", "--check", "false"}, {op, "--check=false", "--continue"}} {
			if _, err := Parse(args); err == nil || !strings.Contains(err.Error(), "only supported for rebase") {
				t.Fatal(args, err)
			}
		}
	}
}

func TestResolveSyntax(t *testing.T) {
	r, err := Parse([]string{"resolve", "--quiet", "--verbose"})
	if err != nil || r.Command != "resolve" || !r.Interactive || r.Quiet || !r.Verbose || r.Target != nil {
		t.Fatal(r, err)
	}
	for _, args := range [][]string{{"main"}, {"--", "main"}, {"--continue"}, {"--onto", "base"}} {
		if _, err := Parse(append([]string{"resolve"}, args...)); err == nil {
			t.Fatalf("unexpectedly accepted %q", args)
		}
	}
	var out, diagnostics bytes.Buffer
	code := RunCLI(context.Background(), []string{"resolve", "--help"}, "test", Streams{Out: &out, Err: &diagnostics}, nil)
	if code != 0 || !strings.Contains(out.String(), "Resolve and stage existing conflicts") || diagnostics.Len() != 0 {
		t.Fatal(code, out.String(), diagnostics.String())
	}
}

func TestManualListsCLIOptions(t *testing.T) {
	flags := regexp.MustCompile(`--[a-z][a-z0-9-]*|-[a-zA-Z]\b`).FindAllString(string(manual.Page()), -1)
	check := func(command, subcommand string) {
		for _, flag := range specs(command, subcommand) {
			if !slices.Contains(flags, "--"+flag.name) {
				t.Errorf("manual omits --%s for %s %s", flag.name, command, subcommand)
			}
			if flag.short != "" && !slices.Contains(flags, "-"+flag.short) {
				t.Errorf("manual omits -%s for --%s", flag.short, flag.name)
			}
		}
	}
	check("", "")
	for _, command := range commands {
		check(command, "")
	}
	check("stash-pop", "")
	for _, subcommand := range auditCommands {
		check("audit", subcommand)
	}
}

func TestManCommand(t *testing.T) {
	var out, diagnostics bytes.Buffer
	code := RunCLI(context.Background(), []string{"man"}, "test", Streams{Out: &out, Err: &diagnostics}, nil)
	if code != 0 || out.String() != string(manual.Page()) || !strings.Contains(out.String(), ".TH GIT-EZ 1") || diagnostics.Len() != 0 {
		t.Fatalf("man: %d %q %q", code, out.String()[:min(len(out.String()), 40)], diagnostics.String())
	}
	for _, args := range [][]string{{"man", "extra"}, {"man", "--verbose"}} {
		var errOut bytes.Buffer
		code := RunCLI(context.Background(), args, "test", Streams{Err: &errOut}, nil)
		if code == 0 || errOut.Len() == 0 {
			t.Fatalf("unexpectedly accepted %v: %d", args, code)
		}
	}
	var help bytes.Buffer
	code = RunCLI(context.Background(), []string{"man", "--help"}, "test", Streams{Out: &help, Err: &diagnostics}, nil)
	if code != 0 || !strings.Contains(help.String(), "Print the manual page") {
		t.Fatalf("man --help: %d %s", code, help.String())
	}
	var root bytes.Buffer
	code = RunCLI(context.Background(), []string{"--help"}, "test", Streams{Out: &root, Err: &diagnostics}, nil)
	if code != 0 || !strings.Contains(root.String(), "completion,man") {
		t.Fatalf("root --help: %d %s", code, root.String())
	}
	if !slices.Contains(completionCandidates([]string{"m"}), "man") {
		t.Fatal("completion does not offer man")
	}
}

func TestHelpVersionAndEmptyChecks(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"--version"}, {"rebase", "--help"}, {"audit", "--help"}, {"audit", "show", "--help"}, {"probe", "--help"}} {
		var out, err bytes.Buffer
		code := RunCLI(context.Background(), args, "test", Streams{Out: &out, Err: &err}, nil)
		if code != 0 || out.Len() == 0 || err.Len() != 0 {
			t.Fatalf("help/version %v: %d %s", args, code, err.String())
		}
	}
	for _, args := range [][]string{{"merge", "main", "--check"}, {"merge", "main", "--log=-1"}, {"merge", "main", "-F", "-"}, {"audit", "show", "run", "--path", "copy"}, {"audit", "show", "--path", "copy", "--format=json"}} {
		if _, e := Parse(args); e == nil {
			t.Fatalf("preflight should fail %v", args)
		}
	}
}
func TestMessagePinningAndTextPolicy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "message.txt")
	if e := os.WriteFile(path, []byte("title\r\n\r\ndetails\r"), 0600); e != nil {
		t.Fatal(e)
	}
	r, e := Parse([]string{"merge", "main", "-F", path})
	if e != nil {
		t.Fatal(e)
	}
	e = r.ReadMessageFile()
	if e != nil {
		t.Fatal(e)
	}
	_ = os.WriteFile(path, []byte("changed"), 0600)
	if *r.Commit.Message != "title\n\ndetails\n" {
		t.Fatal("message not pinned with universal newline semantics")
	}
	for _, content := range [][]byte{[]byte("title\x00body"), {0xff}} {
		_ = os.WriteFile(path, content, 0600)
		r, e := Parse([]string{"merge", "main", "-F", path})
		if e != nil {
			t.Fatal(e)
		}
		if e = r.ReadMessageFile(); e == nil {
			t.Fatal("invalid message accepted")
		}
	}
	if _, e = Parse([]string{"merge", "main", "-m", "title\x00body"}); e == nil {
		t.Fatal("NUL paragraph accepted")
	}
}

type recorder struct {
	called  int
	request Request
	code    int
	err     error
}

func (h *recorder) Execute(_ context.Context, r Request, _ Streams) (int, error) {
	h.called++
	h.request = r
	return h.code, h.err
}
func TestDispatchStatusAndPreparationBoundary(t *testing.T) {
	h := &recorder{code: 17}
	var out, err bytes.Buffer
	s := Streams{Out: &out, Err: &err}
	if code := RunCLI(context.Background(), []string{"merge", "--continue"}, "test", s, h); code != 17 || h.called != 1 {
		t.Fatalf("native status changed %d", code)
	}
	h.called = 0
	if code := RunCLI(context.Background(), []string{"merge", "main", "--check"}, "test", s, h); code != 2 || h.called != 0 {
		t.Fatal("invalid request dispatched")
	}
	for _, tc := range []struct {
		err  error
		code int
	}{{failure.New(failure.Execution, "stopped"), 1}, {failure.New(failure.Precondition, "bad checkout"), 2}, {context.Canceled, 130}, {errors.New("failure"), 2}} {
		h.err = tc.err
		if code := RunCLI(context.Background(), []string{"probe"}, "test", s, h); code != tc.code {
			t.Fatalf("status %d want %d", code, tc.code)
		}
	}
	// The milestone binary fails before touching a repository; no placeholder
	// command reports success while the engine/provider/audit services are absent.
	if code := RunCLI(context.Background(), []string{"merge", "main"}, "test", s, nil); code != 2 || !strings.Contains(err.String(), "foundation build") {
		t.Fatal("missing backend misrepresented")
	}
}

func TestMessageFilePreservesPhysicalParentSemantics(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"lexical", "physical/child"} {
		if err := os.MkdirAll(root+"/"+dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(root+"/physical/child", root+"/lexical/link"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ dir, text string }{{"lexical", "wrong"}, {"physical", "intended"}} {
		if err := os.WriteFile(root+"/"+item.dir+"/message", []byte(item.text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	for _, path := range []string{"lexical/link/../message", root + "/lexical/link/../message"} {
		r, err := Parse([]string{"merge", "main", "-F", path})
		if err != nil {
			t.Fatal(err)
		}
		err = r.ReadMessageFile()
		if err != nil || r.Commit.Message == nil || *r.Commit.Message != "intended" {
			t.Fatal(r, err)
		}
	}
}

func TestRecordConflictOption(t *testing.T) {
	for _, args := range [][]string{
		{"merge", "--record-conflict", "main"},
		{"merge", "--continue", "--record-conflict"},
	} {
		q, err := Parse(args)
		if err != nil || !q.RecordConflict {
			t.Errorf("Parse(%q) = %+v, %v", args, q, err)
		}
	}
	if _, err := Parse([]string{"rebase", "--record-conflict", "main"}); err == nil {
		t.Fatal("rebase accepted --record-conflict")
	}
}

func TestReportingFlagsAreLocalAndFollowCheck(t *testing.T) {
	for _, op := range []string{"merge", "rebase", "cherry-pick"} {
		for _, tail := range [][]string{{"main"}, {"--continue"}} {
			args := append([]string{op, "--quiet"}, tail...)
			check := ""
			if tail[0] != "--continue" || op == "rebase" {
				check = "tool --quiet --verbose"
				args = append(args, "--check", check)
			}
			q, err := Parse(append(args, "--verbose"))
			if err != nil || !q.Verbose || q.Quiet || q.Check != check {
				t.Fatal(q, err)
			}
			q, err = Parse(append([]string{op, "-vq"}, tail...))
			if err != nil || !q.Quiet || q.Verbose {
				t.Fatal(q, err)
			}
		}
	}
	q, err := Parse([]string{"audit", "show", "--verbose"})
	if err == nil || !strings.Contains(err.Error(), "audit inspect") {
		t.Fatal(q, err)
	}
	for _, cmd := range []string{"probe", "audit"} {
		if _, err := Parse([]string{cmd, "--quiet"}); err == nil {
			t.Fatal("reporting flag broadened command grammar", cmd)
		}
	}
}

func TestProbeFormatIsExplicitAndScoped(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		q, err := Parse([]string{"probe", "--format=" + format})
		if err != nil || q.Format != format || q.Offline {
			t.Fatal(q, err)
		}
		q, err = Parse([]string{"probe", "--offline", "--format=" + format})
		if err != nil || q.Format != format || !q.Offline {
			t.Fatal(q, err)
		}
	}
	for _, args := range [][]string{{"probe", "--offline=false"}, {"merge", "--offline", "main"}, {"audit", "--offline"}, {"probe", "--format=yaml"}, {"probe", "--format"}, {"merge", "main", "--format=json"}, {"audit", "list", "--format=yaml"}} {
		if _, err := Parse(args); err == nil {
			t.Fatal("invalid format accepted", args)
		}
	}
}

func TestRepositorySelectionBelongsToGit(t *testing.T) {
	for _, args := range [][]string{
		{"merge", "topic", "--repo", "checkout"}, {"rebase", "--continue", "--repo=checkout"},
		{"resolve", "--repo", "checkout"}, {"resolve", "--r", "checkout"},
		{"stash", "pop", "--repo=checkout"}, {"audit", "--repo", "checkout", "show"},
		{"audit", "list", "--repo=checkout"},
	} {
		if _, err := Parse(args); err == nil {
			t.Errorf("accepted obsolete option in %q", args)
		}
	}
}

func TestUIMode(t *testing.T) {
	for _, test := range []struct {
		args []string
		mode string
	}{
		{[]string{"rebase", "main"}, "auto"},
		{[]string{"merge", "--ui=rich", "topic"}, "rich"},
		{[]string{"rebase", "--continue", "--ui", "plain"}, "plain"},
		{[]string{"resolve", "--ui", "rich"}, "rich"},
		{[]string{"cherry-pick", "topic", "--ui=auto", "--assume-yes"}, "auto"},
	} {
		request, err := Parse(test.args)
		if err != nil || string(request.UI) != test.mode {
			t.Errorf("Parse(%q) = %q, %v; want %q", test.args, request.UI, err, test.mode)
		}
		if slices.Contains(test.args, "--assume-yes") && request.Interactive {
			t.Errorf("Parse(%q) enables interactive review with --assume-yes", test.args)
		}
	}
	for _, args := range [][]string{
		{"rebase", "main", "--ui=unknown"},
		{"merge", "topic", "--ui"},
		{"probe", "--ui=rich"},
	} {
		if _, err := Parse(args); err == nil {
			t.Errorf("Parse(%q) accepted an invalid UI option", args)
		}
	}
}

func TestAuditRunPrecedesCommand(t *testing.T) {
	for _, args := range []string{"abcdef01", "abcdef01 show", "abcdef01 inspect", "abcdef01 conflicts 2 --view diff", "abcdef01 export"} {
		q, err := Parse(strings.Fields("audit " + args))
		if err != nil || q.RunID == nil || *q.RunID != "abcdef01" || q.AuditCommand == "" {
			t.Fatal(args, q, err)
		}
	}
	for _, args := range []string{"show abcdef01", "abcdef0 show", "abcdef01 list", "abcdef01 conflicts --latest", "abcdef01 conflicts --path copy", "conflict --conflict 1", "conflicts --view diff", "conflicts 1 2"} {
		if _, err := Parse(strings.Fields("audit " + args)); err == nil {
			t.Fatal(args)
		}
	}
}

func TestContinuationArgsRoundTrip(t *testing.T) {
	for _, op := range []string{"merge", "rebase", "cherry-pick", "revert"} {
		start, err := Parse([]string{op, "topic", "--check=echo ok"})
		if err != nil {
			t.Fatal(err)
		}
		resume, err := Parse(start.ContinuationArgs())
		wantCheck := ""
		if op == "rebase" {
			wantCheck = start.Check
		}
		if err != nil || !resume.Continue || resume.Check != wantCheck {
			t.Fatal(op, resume, err)
		}
	}
	for _, mode := range []string{"plain", "rich"} {
		args := []string{"merge", "topic", "--record-conflict", "--verbose", "--check=echo ok", "--ui=" + mode, "--run-id-file", "new-id"}
		start, err := Parse(args)
		if err != nil {
			t.Fatal(err)
		}
		resume, err := Parse(start.ContinuationArgs())
		if err != nil || !resume.Continue || resume.Target != nil || resume.UI != start.UI || !resume.RecordConflict || !resume.Verbose || resume.Check != "" || !resume.Interactive || slices.Contains(start.ContinuationArgs(), "new-id") {
			t.Fatal(resume, err)
		}
	}
}

func TestSetupArguments(t *testing.T) {
	local, err := Parse([]string{"setup"})
	if err != nil || local.Global || local.UI != "auto" {
		t.Fatal(local, err)
	}
	global, err := Parse([]string{"setup", "--global", "--ui=plain"})
	if err != nil || !global.Global || global.UI != "plain" {
		t.Fatal(global, err)
	}
	for _, args := range [][]string{{"setup", "target"}, {"setup", "--g"}, {"setup", "--global=false"}, {"setup", "-y"}, {"setup", "--check", "true"}, {"probe", "--global"}} {
		if _, err := Parse(args); err == nil {
			t.Fatal("accepted", args)
		}
	}
	var out, diag bytes.Buffer
	if RunCLI(t.Context(), []string{"setup", "--help"}, "test", Streams{Out: &out, Err: &diag}, nil) != 0 ||
		!strings.Contains(out.String(), "--global") || !strings.Contains(out.String(), "Choose Edit") || !strings.Contains(out.String(), "ollama ls") || diag.Len() != 0 {
		t.Fatal(out.String(), diag.String())
	}
}

func TestOptionalValuesPreserveTheTarget(t *testing.T) {
	for _, tc := range []struct{ canonical, equivalent []string }{
		{[]string{"--log=20"}, []string{"--lo"}},
		{[]string{"--log=5"}, []string{"--lo=5"}},
		{[]string{"--gpg-sign"}, []string{"--gpg-s"}},
		{[]string{"-y", "-S"}, []string{"-yS"}},
		{[]string{"-y", "--gpg-sign=key"}, []string{"-ySkey"}},
	} {
		parse := func(flags []string) Request {
			t.Helper()
			args := append(append([]string{"merge"}, flags...), "topic")
			r, err := Parse(args)
			if err != nil || r.Target == nil || *r.Target != "topic" {
				t.Fatal(args, err)
			}
			return r
		}
		if !reflect.DeepEqual(parse(tc.canonical), parse(tc.equivalent)) {
			t.Errorf("%v and %v differ", tc.canonical, tc.equivalent)
		}
	}
}
