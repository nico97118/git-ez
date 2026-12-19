// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package review presents one global captured proposal. It never stages files.
package review

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/termstyle"
	"github.com/nico97118/git-ez-go/internal/validation"
)

type Input struct {
	reader *bufio.Reader
	tty    bool
}

func NewInput(r io.Reader) *Input {
	if r == nil {
		r = strings.NewReader("")
	}
	return &Input{reader: bufio.NewReader(r), tty: termstyle.IsTTY(r)}
}

// Line has at most one pending read. Generic caller-owned readers cannot be
// forcibly closed; cancellation releases the engine without owning that reader.
func (i *Input) Line(ctx context.Context) (string, error) {
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		text, e := i.reader.ReadString('\n')
		if e == io.EOF && text != "" {
			e = nil
		}
		done <- result{text, e}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-done:
		return strings.TrimSpace(r.text), r.err
	}
}

// prompt keeps answers inline when a terminal echoes them. Otherwise the prompt
// ends on its own line so the next progress message starts cleanly.
func (i *Input) prompt(ctx context.Context, out io.Writer, label string) (string, error) {
	suffix := "\n"
	if i.tty && termstyle.IsTTY(out) {
		suffix = " "
	}
	if _, err := io.WriteString(out, label+suffix); err != nil {
		return "", err
	}
	return i.Line(ctx)
}

// SafeText retains line breaks while escaping terminal controls and format marks.
func SafeText(s string) string {
	var out strings.Builder
	for _, r := range s {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			fmt.Fprintf(&out, "\\u%04x", r)
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// LineChanges counts additions and deletions in the captured diff.
type LineChanges struct {
	Added, Deleted uint64
}

// ProposalFile describes a file in the captured proposal. Changes is nil
// when line counts are unavailable.
type ProposalFile struct {
	Artifact, Diff  string
	Editable        bool
	ConflictContext bool
	Path            string
	Changes         *LineChanges
}

type Proposal struct {
	StageOnly         bool
	Inspect           func(context.Context, io.Writer, int) error // -1 selects all files
	Edit              func(context.Context, io.Writer, int) (bool, error)
	InspectConflict   func(context.Context, io.Writer, int) error
	EditedFile        int // file index to focus after publishing a user revision
	Revision          int
	UserEdited        bool
	Files             []ProposalFile
	Summary           string
	Heading           string
	Diagnostic        string
	ValidationCommand string
	Check             *validation.Result
	InspectCheck      func(context.Context, io.Writer) (inline bool, err error)
	Model             string
	Confidence        float64
	MinConfidence     float64
	Color             termstyle.Color
}

func (p Proposal) acceptLabel() string {
	verb := "Accept"
	if p.StageOnly {
		verb = "Stage"
	}
	var label string
	switch len(p.Files) {
	case 1:
		label = verb + " 1 file"
	case 2:
		label = verb + " both files"
	default:
		label = fmt.Sprintf("%s all %d files", verb, len(p.Files))
	}
	if p.Check.Failed() {
		label += " despite failed check"
	}
	return label
}

func (p Proposal) scope() string {
	conflicts := 0
	for _, file := range p.Files {
		if file.ConflictContext {
			conflicts++
		}
	}
	if conflicts == len(p.Files) {
		return termstyle.Count(conflicts, "conflicted file")
	}
	return termstyle.Count(len(p.Files), "file") + " · " + termstyle.Count(conflicts, "conflict") +
		", " + termstyle.Count(len(p.Files)-conflicts, "supporting change")
}

func (i *Input) choose(ctx context.Context, out io.Writer, label, menu string, _ []choice, _ string) (string, error) {
	if menu != "" {
		if _, err := io.WriteString(out, menu); err != nil {
			return "", err
		}
	}
	return i.prompt(ctx, out, label)
}

const endOfLogs = "End of check logs. Scroll up to read them."

func (i *Input) pauseAfterLogs(ctx context.Context, out io.Writer) error {
	if !i.tty || !termstyle.IsTTY(out) {
		return nil
	}
	_, err := i.prompt(ctx, out, "\n"+endOfLogs+" Press Enter to return to review.")
	return err
}

const invalidChoice = "Choose one of the displayed actions."

func Prompt(ctx context.Context, in promptInput, out io.Writer, p Proposal) (action, feedback string, err error) {
	if out == nil {
		out = io.Discard
	}
	if err = writeProposalSummary(out, p); err != nil {
		return
	}
	if _, err = fmt.Fprintln(out, "\n"+p.Color.Text(termstyle.Heading, p.scope())); err != nil {
		return
	}
	for _, file := range p.Files {
		if _, err = fmt.Fprintln(out, "  "+formatProposalFile(file, p.Color)); err != nil {
			return
		}
	}

	var inspection []string
	if p.Inspect != nil {
		inspection = append(inspection, "[v] View diff")
	}
	if p.InspectConflict != nil {
		inspection = append(inspection, "[c] View conflict")
	}
	if p.InspectCheck != nil {
		inspection = append(inspection, "[l] Check logs")
	}
	actions := "[a] " + p.acceptLabel() + "  [r] Revise  [q] Stop"
	menu := "\n" + actions + "\n"
	if len(inspection) > 0 {
		menu = "\n" + p.Color.Text(termstyle.Accent, strings.Join(inspection, "  ")) + menu
	}
	repeatMenu := "\n" + p.reminder() + "\n" + menu
	for {
		var answer string
		answer, err = in.choose(ctx, out, "Choice:", menu, nil, "q")
		if err != nil {
			return
		}
		menu = repeatMenu
		switch strings.ToLower(answer) {
		case "a", "accept":
			return string(ProposalAccept), "", nil
		case "v", "view diff":
			err = p.inspect(ctx, in, out, inspectDiff, -1)
		case "c", "view conflict":
			err = p.inspect(ctx, in, out, inspectConflict, -1)
		case "l", "check logs":
			err = p.inspect(ctx, in, out, inspectCheck, -1)
		case "q", "quit", "s", "stop":
			return string(ProposalStop), "", nil
		case "r", "revise", "retry", "reject":
			feedback, err = in.prompt(ctx, out, "Revision feedback:")
			if err != nil {
				return
			}
			if feedback != "" {
				return string(ProposalRevise), feedback, nil
			}
			_, err = fmt.Fprintln(out, "Enter feedback to request a revision.")
		default:
			_, err = fmt.Fprintln(out, invalidChoice)
		}
		if err != nil {
			return
		}
	}
}

// Both menus allow another choice after a display failure, unless the
// evidence is compromised, cleanup is uncertain or the user cancelled.
func (p Proposal) inspect(ctx context.Context, in promptInput, out io.Writer, view ProposalDecision, index int) error {
	var err error
	switch {
	case view == inspectDiff && p.Inspect != nil:
		err = p.Inspect(ctx, out, index)
	case view == inspectConflict && p.InspectConflict != nil:
		err = p.InspectConflict(ctx, out, index)
	case view == inspectCheck && p.InspectCheck != nil:
		var inline bool
		inline, err = p.InspectCheck(ctx, out)
		if err == nil && inline {
			return in.pauseAfterLogs(ctx, out)
		}
	default:
		_, err = fmt.Fprintln(out, invalidChoice)
		return err
	}
	if err == nil {
		return nil
	}
	if ctx.Err() != nil || errors.Is(err, context.Canceled) ||
		failure.IsKind(err, failure.Cleanup) || failure.IsKind(err, failure.Audit) {
		return err
	}
	_, writeErr := fmt.Fprintf(out, "Cannot display %s: %s\n", view, SafeText(err.Error()))
	return writeErr
}

// Both interfaces present the check independently of the model's claims.
func writeProposalSummary(out io.Writer, p Proposal) error {
	heading := p.Heading
	if p.UserEdited {
		heading = fmt.Sprintf("Review revision %d", p.Revision)
		if p.EditedFile >= 0 && p.EditedFile < len(p.Files) {
			heading += " · " + SafeText(strings.ReplaceAll(p.Files[p.EditedFile].Path, "\n", "\\n"))
		}
	}
	if _, err := fmt.Fprintf(out, "\n%s\n\n%s\n", p.Color.Text(termstyle.Accent, heading), p.checkStatus(true)); err != nil {
		return err
	}
	if preview := p.checkPreview(); preview != "" {
		if _, err := fmt.Fprintln(out, DiagnosticPreview(preview)); err != nil {
			return err
		}
	}
	if !p.UserEdited || p.lowConfidence() {
		if _, err := fmt.Fprintln(out, p.modelConfidence()); err != nil {
			return err
		}
	}
	if !p.UserEdited && p.Summary != "" {
		if _, err := fmt.Fprintf(out, "\n%s\n%s\n", p.Color.Text(termstyle.Heading, "Model summary"), SafeText(p.Summary)); err != nil {
			return err
		}
	}
	if p.StageOnly {
		_, err := fmt.Fprintln(out, p.Color.Text(termstyle.Warning, "Stage only · Git will not continue automatically."))
		return err
	}
	return nil
}

// Keep the decision visible even when the pager printed a long diff inline.
func (p Proposal) reminder() string {
	line := p.scope() + " · " + p.checkStatus(false)
	if p.lowConfidence() {
		line += "\n" + p.modelConfidence()
	}
	return line
}

func (p Proposal) modelConfidence() string {
	lowConfidence := p.lowConfidence()
	model := SafeText(strings.ReplaceAll(p.Model, "\n", "\\n"))
	line := fmt.Sprintf("Model: %s · Reported confidence: %s", model, confidencePercent(p.Confidence))
	if p.UserEdited {
		line = "Before edits · " + line
	}
	if lowConfidence {
		line += " · below " + confidencePercent(p.MinConfidence) + " auto threshold"
		line = p.Color.Text(termstyle.Warning, line)
	}
	return line
}

func (p Proposal) lowConfidence() bool {
	return p.Confidence < p.MinConfidence
}

func confidencePercent(score float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", score*100), "0"), ".") + "%"
}

func formatProposalFile(file ProposalFile, color termstyle.Color) string {
	line := SafeText(strings.ReplaceAll(file.Path, "\n", "\\n"))
	if file.Changes != nil {
		added := color.Text(termstyle.Success, fmt.Sprintf("+%d", file.Changes.Added))
		deleted := color.Text(termstyle.Failure, fmt.Sprintf("-%d", file.Changes.Deleted))
		line += "  " + added + " " + deleted
	}
	if file.ConflictContext {
		return line + "  conflict"
	}
	return line + "  supporting"
}

func (p Proposal) checkStatus(showCommand bool) string {
	status := "Check: not requested"
	switch {
	case p.Check.Failed():
		switch p.Check.Status {
		case validation.TimedOut:
			status = "Check timed out"
		case validation.Interrupted:
			status = "Check interrupted"
		case validation.NotStarted:
			status = "Check could not start"
		default:
			status = "Check failed"
			if code := p.Check.ReturnCode; code != nil && *code >= 0 {
				status += fmt.Sprintf(" (exit %d)", *code)
			}
		}
		status = p.Color.Text(termstyle.Failure, status)
	case p.Check != nil && p.Check.Status == validation.Passed:
		status = p.Color.Text(termstyle.Success, "Check passed")
		if showCommand && p.ValidationCommand != "" {
			status += " · " + SafeText(p.ValidationCommand)
		}
	}
	return status
}

// DiagnosticPreview bounds both the lines and length of terminal excerpts.
func DiagnosticPreview(output string) string {
	lines := strings.SplitN(strings.TrimSpace(output), "\n", 4)
	for i, line := range lines[:min(3, len(lines))] {
		safe := []rune(SafeText(line))
		if len(safe) > 96 {
			safe = append(safe[:95], '…')
		}
		lines[i] = "  " + string(safe)
	}
	if len(lines) == 4 {
		lines[3] = "  …"
	}
	return strings.Join(lines, "\n")
}

// WriteSafe streams UTF-8 terminal text without retaining whole artifacts.
func WriteSafe(out io.Writer, in io.Reader) error {
	return writeSafe(out, in, false)
}

// WriteDiff styles patch lines while escaping all control sequences in the artifact.
func WriteDiff(out io.Writer, in io.Reader, c termstyle.Color) error {
	return writeSafe(out, in, bool(c))
}

func writeSafe(out io.Writer, in io.Reader, diff bool) error {
	reader := bufio.NewReader(in)
	writer := bufio.NewWriter(out)
	first, styled := true, false
	for {
		r, _, e := reader.ReadRune()
		if diff && (e == io.EOF || r == '\n') && styled {
			if _, err := writer.WriteString(termstyle.Reset); err != nil {
				return err
			}
			styled = false
		}
		if e == io.EOF {
			return writer.Flush()
		}
		if e != nil {
			return e
		}
		if diff && first {
			var style termstyle.Style
			switch r {
			case '+':
				style = termstyle.Success
			case '-':
				style = termstyle.Failure
			case '@':
				style = termstyle.Heading
			}
			if style != "" {
				if _, e = writer.WriteString(string(style)); e != nil {
					return e
				}
				styled = true
			}
		}
		first = r == '\n'
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			if _, e = fmt.Fprintf(writer, "\\u%04x", r); e != nil {
				return e
			}
		} else {
			if _, e = writer.WriteRune(r); e != nil {
				return e
			}
		}
	}
}
