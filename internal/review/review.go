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
	Inherited       bool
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
	InspectCheck      func(context.Context, io.Writer) error
	Model             string
	Confidence        float64
	MinConfidence     float64
	Color             termstyle.Color
}

func (p Proposal) checkPreview() string {
	if !p.Check.Failed() {
		return ""
	}
	preview := strings.TrimSpace(strings.TrimSpace(p.Check.StderrPreview) + "\n" + strings.TrimSpace(p.Check.StdoutPreview))
	if code := p.Check.ReturnCode; preview == "" && (code == nil || *code < 0) {
		preview, _, _ = strings.Cut(p.Diagnostic, "\n")
	}
	return preview
}

func (p Proposal) acceptLabel() string {
	label := "Accept proposal"
	if p.StageOnly {
		label = "Accept and stage"
	}
	if p.Check.Failed() {
		label += " despite failed check"
	}
	return label
}

func (i *Input) choose(ctx context.Context, out io.Writer, label, menu string, _ []choice, _ string) (string, error) {
	if menu != "" {
		if _, err := io.WriteString(out, menu); err != nil {
			return "", err
		}
	}
	return i.prompt(ctx, out, label)
}

func formatMenu(color termstyle.Color, menu string) string {
	return "\n" + color.Text(termstyle.Heading, "How should git-ez proceed?") + "\n" + menu + "\n"
}

func Prompt(ctx context.Context, in promptInput, out io.Writer, p Proposal) (action, feedback string, err error) {
	if out == nil {
		out = io.Discard
	}
	display := func(text string) error { _, e := fmt.Fprintln(out, SafeText(text)); return e }
	if _, err = fmt.Fprintln(out, "\n"+p.Color.Text(termstyle.Heading, p.Heading)); err != nil {
		return
	}
	if err = writeModelConfidence(out, p, ""); err != nil {
		return
	}
	if err = writePlainValidation(out, p); err != nil {
		return
	}
	if p.Summary != "" {
		if err = display("\n" + p.Summary); err != nil {
			return
		}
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
	actions := "[a] " + p.acceptLabel() + "  [r] Revise  [q] Stop"
	menu := plainProposalMenu(inspection, actions)
	if p.InspectCheck != nil {
		inspection = append(inspection, "[l] Check logs")
	}
	repeatMenu := plainProposalMenu(inspection, actions)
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
			if p.Inspect != nil {
				if err = reportInspectionError(ctx, out, "proposal diff", p.Inspect(ctx, out, -1)); err != nil {
					return
				}
				continue
			}
		case "c", "view conflict":
			if p.InspectConflict != nil {
				if err = reportInspectionError(ctx, out, "Git conflict context", p.InspectConflict(ctx, out, -1)); err != nil {
					return
				}
				continue
			}
		case "l", "check logs":
			if p.InspectCheck != nil {
				if err = reportInspectionError(ctx, out, "check logs", p.InspectCheck(ctx, out)); err != nil {
					return
				}
				continue
			}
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
			if err = display("Enter feedback to request a revision."); err != nil {
				return
			}
			continue
		}
		if err = display("Choose one of the displayed actions."); err != nil {
			return
		}
	}
}

func plainProposalMenu(inspection []string, actions string) string {
	if len(inspection) > 0 {
		return "\n" + strings.Join(inspection, "  ") + "\n" + actions + "\n"
	}
	return "\n" + actions + "\n"
}

// reportInspectionError allows another menu choice after a display failure.
func reportInspectionError(ctx context.Context, out io.Writer, view string, err error) error {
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

func writeProposalSummary(out io.Writer, p Proposal) error {
	var err error
	if p.UserEdited {
		heading := fmt.Sprintf("Review revision %d", p.Revision)
		if p.EditedFile >= 0 && p.EditedFile < len(p.Files) {
			heading += " · " + SafeText(strings.ReplaceAll(p.Files[p.EditedFile].Path, "\n", "\\n"))
		}
		_, err = fmt.Fprintln(out, "\n"+p.Color.Text(termstyle.Heading, heading))
	} else {
		_, err = fmt.Fprintf(out, "\n%s\n\n%s\n%s\n",
			p.Color.Text(termstyle.Heading, p.Heading), p.Color.Text(termstyle.Heading, "Model summary"),
			SafeText(p.Summary))
	}

	if err != nil {
		return err
	}
	return writeModelConfidence(out, p, "\n")
}

func writeModelConfidence(out io.Writer, p Proposal, prefix string) error {
	lowConfidence := p.lowConfidence()
	if p.UserEdited && !lowConfidence {
		return nil
	}
	model := SafeText(strings.ReplaceAll(p.Model, "\n", "\\n"))
	line := fmt.Sprintf("Model: %s · Reported confidence: %s", model, confidencePercent(p.Confidence))
	if p.UserEdited {
		line = "Before edits · " + line
	}
	if lowConfidence {
		line += " · below " + confidencePercent(p.MinConfidence) + " auto threshold"
		line = p.Color.Text(termstyle.Warning, line)
	}
	_, err := fmt.Fprintln(out, prefix+line)
	return err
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
	if file.Inherited {
		line += "  " + color.Text(termstyle.Warning, "[unchanged from rejected proposal]")
	}
	return line
}

func writeValidation(out io.Writer, p Proposal) error {
	status := "User check: not requested"
	switch {
	case p.Check.Failed():
		status = p.Color.Text(termstyle.Warning, "User check failed.")
	case p.ValidationCommand != "":
		status = p.Color.Text(termstyle.Success, "User check passed")
	}
	if _, err := fmt.Fprintln(out, "\n"+status); err != nil {
		return err
	}
	if p.ValidationCommand != "" && (!p.Check.Failed() || p.InspectCheck == nil) {
		if _, err := fmt.Fprintln(out, "  Command: "+SafeText(p.ValidationCommand)); err != nil {
			return err
		}
	}
	if p.Check.Failed() && p.Diagnostic != "" {
		_, err := fmt.Fprintln(out, DiagnosticPreview(p.Diagnostic))
		return err
	}
	return nil
}

func writePlainValidation(out io.Writer, p Proposal) error {
	status := "Check: not requested"
	suffix := ""
	switch {
	case p.Check.Failed():
		switch p.Check.Status {
		case validation.TimedOut:
			status = "Check timed out"
		case validation.NotStarted:
			status = "Check could not start"
		default:
			status = "Check failed"
			if code := p.Check.ReturnCode; code != nil && *code >= 0 {
				status += fmt.Sprintf(" (exit %d)", *code)
			}
		}
		status = p.Color.Text(termstyle.Warning, status)
		if p.InspectCheck != nil {
			suffix = " · [l] Check logs"
		}
	case p.ValidationCommand != "":
		status = p.Color.Text(termstyle.Success, "Check passed")
		suffix = " · " + SafeText(p.ValidationCommand)
	}
	if _, err := fmt.Fprintln(out, "\n"+status+suffix); err != nil {
		return err
	}
	if preview := p.checkPreview(); preview != "" {
		_, err := fmt.Fprintln(out, DiagnosticPreview(preview))
		return err
	}
	return nil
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
