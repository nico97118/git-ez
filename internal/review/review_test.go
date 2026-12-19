// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package review

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/resolver"
	"github.com/nico97118/git-ez-go/internal/termstyle"
	"github.com/nico97118/git-ez-go/internal/validation"
)

func TestInspectionErrorsInPlainReview(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		stop bool
	}{
		{"pager failure", errors.New("pager failed"), false},
		{"uncertain cleanup", failure.New(failure.Cleanup, "pager still running"), true},
		{"invalid evidence", failure.New(failure.Audit, "proposal evidence changed"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, keys := range []string{"v\na\n", "c\na\n", "l\na\n"} {
				var output strings.Builder
				show := func(context.Context, io.Writer, int) error { return tc.err }
				action, _, err := Prompt(context.Background(), NewInput(strings.NewReader(keys)), &output, Proposal{
					Inspect: show, InspectConflict: show,
					InspectCheck: func(context.Context, io.Writer) (bool, error) { return false, tc.err },
				})
				if tc.stop {
					if action != "" || !errors.Is(err, tc.err) {
						t.Fatalf("got action %q, error %v", action, err)
					}
				} else if action != string(ProposalAccept) || err != nil || !strings.Contains(output.String(), tc.err.Error()) {
					t.Fatalf("got action %q, error %v, output %q", action, err, output.String())
				}
			}
		})
	}
}

func TestExplicitChoicesIncludingApprovalAfterFailedCheck(t *testing.T) {
	for _, tc := range []struct {
		name, input, action, feedback string
		failed                        bool
	}{
		{"accept", "accept\n", "accept", "", false}, {"quit", "s\n", "stop", "", false}, {"invalid-feedback", "\ninvalid\nr\n\nr\nkeep both\n", "revise", "keep both", false}, {"failed-accept", "a\n", "accept", "", true}, {"failed-retry", "retry\nfix tests\n", "revise", "fix tests", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			var check *validation.Result
			if tc.failed {
				check = &validation.Result{Status: validation.Failed, StderrPreview: "failed check"}
			}
			a, f, e := Prompt(context.Background(), NewInput(strings.NewReader(tc.input)), &out, Proposal{Files: []ProposalFile{{Path: "file\x1b[2J\rforged"}}, Check: check, Confidence: .9})
			if e != nil || a != tc.action || f != tc.feedback {
				t.Fatal(a, f, e)
			}
			if strings.ContainsAny(out.String(), "\x1b\r") {
				t.Fatal("terminal controls displayed")
			}
			if tc.failed && (!strings.Contains(out.String(), "Check failed\n  failed check") ||
				!strings.Contains(out.String(), "[a] Accept 1 file despite failed check")) {
				t.Fatal("failed check review omitted the warning or explicit approval", out.String())
			}
		})
	}
}
func TestEOFAndCancellation(t *testing.T) {
	if _, _, e := Prompt(context.Background(), NewInput(strings.NewReader("")), io.Discard, Proposal{}); e == nil {
		t.Fatal("EOF accepted")
	}
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, _, e := Prompt(ctx, NewInput(reader), io.Discard, Proposal{}); e != context.DeadlineExceeded {
		t.Fatal(e)
	}
}

func TestStreamingDisplayEscapesControlsAcrossUTF8Boundaries(t *testing.T) {
	source := strings.Repeat("é日\x1b\r\u202e\n", 10000)
	var out bytes.Buffer
	if err := WriteSafe(&out, strings.NewReader(source)); err != nil {
		t.Fatal(err)
	}
	if out.String() != SafeText(source) {
		t.Fatal("streaming display differs from safe text")
	}
}

func TestColoredDiffEscapesArtifactControlsAndResetsLines(t *testing.T) {
	const patch = "@@ -1 +1 @@\n-previous\n+new\x1b[0m\n context\n+last"
	const plain = "@@ -1 +1 @@\n-previous\n+new\\u001b[0m\n context\n+last"
	for _, tc := range []struct {
		color termstyle.Color
		want  string
	}{
		{false, plain},
		{true, "\x1b[1m@@ -1 +1 @@\x1b[0m\n\x1b[31m-previous\x1b[0m\n\x1b[32m+new\\u001b[0m\x1b[0m\n context\n\x1b[32m+last\x1b[0m"},
	} {
		var output strings.Builder
		if err := WriteDiff(&output, strings.NewReader(patch), tc.color); err != nil {
			t.Fatal(err)
		}
		if output.String() != tc.want {
			t.Fatalf("color %t: got %q, want %q", tc.color, output.String(), tc.want)
		}
	}
}

func TestProposalFileColorsLineChanges(t *testing.T) {
	file := ProposalFile{Path: "shipping.txt", Changes: &LineChanges{Added: 24, Deleted: 24}}
	if got := formatProposalFile(file, true); got != "shipping.txt  \x1b[32m+24\x1b[0m \x1b[31m-24\x1b[0m  supporting" {
		t.Fatalf("unexpected file label: %q", got)
	}
	if got := formatProposalFile(file, false); got != "shipping.txt  +24 -24  supporting" {
		t.Fatalf("unexpected plain file label: %q", got)
	}
}

func TestUnavailableInspectionsKeepThePlainMenuOpen(t *testing.T) {
	var out bytes.Buffer
	action, _, err := Prompt(context.Background(), NewInput(strings.NewReader("v\nc\nl\nq\n")), &out, Proposal{})
	if err != nil || action != string(ProposalStop) || strings.Count(out.String(), "Choose one of the displayed actions.") != 3 {
		t.Fatal(action, err, out.String())
	}
}

func TestReviewKeepsWarningsAfterInspection(t *testing.T) {
	code := 2
	var out strings.Builder
	show := func(_ context.Context, w io.Writer, index int) error {
		if index != -1 {
			t.Fatalf("plain review requested a single file: %d", index)
		}
		_, err := io.WriteString(w, "end of pager\n")
		return err
	}
	p := Proposal{
		Heading: "Review", Summary: "Preserved the default.", Model: "fixture",
		Files:      []ProposalFile{{Path: "client.go", ConflictContext: true}, {Path: "config.go"}, {Path: "helper.go"}},
		Confidence: .64, MinConfidence: .8,
		Check:   &validation.Result{Status: validation.Failed, ReturnCode: &code, StderrPreview: "expected 30s"},
		Inspect: show, InspectConflict: show,
		InspectCheck: func(ctx context.Context, w io.Writer) (bool, error) { return true, show(ctx, w, -1) },
	}
	action, _, err := Prompt(context.Background(), NewInput(strings.NewReader("v\nc\nl\n\na\n")), &out, p)
	if err != nil || action != "accept" {
		t.Fatal(action, err)
	}
	parts := strings.Split(out.String(), "end of pager\n")
	if len(parts) != 4 || strings.Count(out.String(), p.Summary) != 1 || strings.Count(out.String(), "expected 30s") != 1 {
		t.Fatal(out.String())
	}
	for i, part := range parts {
		for _, required := range []string{"3 files · 1 conflict, 2 supporting changes", "Check failed (exit 2)", "64% · below 80% auto threshold", "[a] Accept all 3 files despite failed check", "[l] Check logs"} {
			if !strings.Contains(part, required) {
				t.Fatalf("view %d missing %q:\n%s", i, required, part)
			}
		}
	}
	first := parts[0]
	if !strings.Contains(first, "client.go  conflict\n  config.go  supporting") ||
		strings.Index(first, "Check failed") > strings.Index(first, "Model:") ||
		strings.Index(first, "Model:") > strings.Index(first, "Model summary") ||
		!strings.Contains(parts[3], invalidChoice) {
		t.Fatal(out.String())
	}
}

func TestRebaseArbitrationLabelsAreOperationSpecific(t *testing.T) {
	for _, op := range []string{"rebase", "merge"} {
		var out strings.Builder
		in := NewInput(strings.NewReader("q\n"))
		_, err := PromptArbitration(context.Background(), in, &out, op, resolver.ArbitrationRequest{
			OursIntent: "Keep 30s", TheirsIntent: "Use 10s", Question: "Which default?", Reason: "Only one can apply.",
		}, SafeText)
		if err != nil || strings.Contains(out.String(), "Ours (rebased history): Keep 30s") != (op == "rebase") ||
			strings.Contains(out.String(), "Theirs (commit being replayed): Use 10s") != (op == "rebase") ||
			!strings.Contains(out.String(), "Your answer guides the proposal") {
			t.Fatal(op, err, out.String())
		}
	}
}
