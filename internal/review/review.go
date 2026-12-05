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

type Proposal struct {
	StageOnly           bool
	Render              func(io.Writer) error
	Display, Diagnostic string
	Validation          string
	Confidence          float64
	ValidationFailed    bool
	Color               termstyle.Color
}

func writeMenu(out io.Writer, color termstyle.Color, menu string) error {
	_, err := fmt.Fprintf(out, "\n%s\n%s\n", color.Text(termstyle.Heading, "How should git-ez proceed?"), menu)
	return err
}

func Prompt(ctx context.Context, in *Input, out io.Writer, p Proposal) (action, feedback string, err error) {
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
	if p.ValidationFailed {
		menu = p.Color.Text(termstyle.Failure, "Acceptance unavailable because the check failed.") +
			"\n[r] Revise with feedback\n[q] Stop assistance"
	}
	for {
		if err = writeMenu(out, p.Color, menu); err != nil {
			return
		}
		var answer string
		answer, err = in.prompt(ctx, out, "Choice:")
		if err != nil {
			return
		}
		switch strings.ToLower(answer) {
		case "a", "accept":
			if !p.ValidationFailed {
				return "accept", "", nil
			}
		case "q", "quit", "s", "stop":
			return "stop", "", nil
		case "r", "revise", "retry", "reject":
			feedback, err = in.prompt(ctx, out, "Revision feedback:")
			if err != nil {
				return
			}
			if feedback != "" {
				return "revise", feedback, nil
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
