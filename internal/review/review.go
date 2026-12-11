// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package review presents one global captured proposal. It never stages files.
package review

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/nico97118/git-ez-go/internal/termstyle"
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
	Editable        bool
	ConflictContext bool
	Path            string
	Changes         *LineChanges
}

type Proposal struct {
	StageOnly           bool
	Render              func(io.Writer) error
	Inspect             func(context.Context, io.Writer, int) error // -1 selects all files
	Edit                func(context.Context, io.Writer, int) (bool, error)
	InspectConflict     func(context.Context, io.Writer, int) error
	EditedFile          int // file index to focus after publishing a user revision
	UserEdited          bool
	Files               []ProposalFile
	Summary             string
	Heading             string
	Display, Diagnostic string
	Validation          string
	Confidence          float64
	ValidationFailed    bool
	Color               termstyle.Color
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
	if p.Render != nil {
		err = p.Render(out)
	} else {
		err = display(p.Display)
	}
	if err != nil {
		return
	}
	checkStyle := termstyle.Style("")
	switch p.Validation {
	case "User check: passed":
		checkStyle = termstyle.Success
	case "User check: failed":
		checkStyle = termstyle.Failure
	}
	if _, err = fmt.Fprintf(out, "\n%s\n  Proposal content and conflict-marker checks passed.\n  %s\n",
		p.Color.Text(termstyle.Heading, "Validation (git-ez):"), p.Color.Text(checkStyle, SafeText(p.Validation))); err != nil {
		return
	}
	if p.ValidationFailed {
		if _, err = fmt.Fprintln(out, SafeText(p.Diagnostic)); err != nil {
			return
		}
	} else {
		message := "Proposal ready for review; final integration verification remains required."
		if p.StageOnly {
			message = "Accept to stage the proposal and return control to you."
		}
		if err = display(message); err != nil {
			return
		}
	}

	menu := "[a] Accept proposal\n[r] Revise with feedback\n[q] Stop assistance"
	choices := []choice{{"a", "Accept proposal"}, {"r", "Revise with feedback"}, {"q", "Stop assistance"}}
	if p.ValidationFailed {
		choices = choices[1:]
		menu = p.Color.Text(termstyle.Failure, "Acceptance unavailable because the check failed.") +
			"\n[r] Revise with feedback\n[q] Stop assistance"
	}
	for {
		var answer string
		answer, err = in.choose(ctx, out, "Choice:", formatMenu(p.Color, menu), choices, "q")
		if err != nil {
			return
		}
		switch strings.ToLower(answer) {
		case "a", "accept":
			if !p.ValidationFailed {
				return string(ProposalAccept), "", nil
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

func formatProposalFile(file ProposalFile, color termstyle.Color) string {
	line := SafeText(strings.ReplaceAll(file.Path, "\n", "\\n"))
	if file.Changes != nil {
		added := color.Text(termstyle.Success, fmt.Sprintf("+%d", file.Changes.Added))
		deleted := color.Text(termstyle.Failure, fmt.Sprintf("-%d", file.Changes.Deleted))
		line += "  " + added + " " + deleted
	}
	return line
}

func writeRichValidation(out io.Writer, p Proposal) error {
	if p.ValidationFailed {
		if _, err := fmt.Fprintln(out, "\n"+p.Color.Text(termstyle.Failure, "User check failed. Acceptance is blocked.")); err != nil {
			return err
		}
		if p.Diagnostic != "" {
			_, err := fmt.Fprintln(out, SafeText(p.Diagnostic))
			return err
		}
		return nil
	}
	if p.Validation == "User check: passed" {
		_, err := fmt.Fprintln(out, "\n"+p.Color.Text(termstyle.Success, "User check passed"))
		return err
	}
	return nil
}

// WriteRationale renders the captured model explanation as terminal-safe text.
func WriteRationale(out io.Writer, color termstyle.Color, summary string) error {
	_, err := fmt.Fprintf(out, "\n%s\n(model-reported, not independently verified)\n\n%s\n",
		color.Text(termstyle.Heading, "Resolution summary and uncertainties:"), SafeText(summary))
	return err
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
