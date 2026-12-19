// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package termstyle provides a shared palette for human-facing CLI text.
package termstyle

import (
	"fmt"
	"io"
	"os"
)

// For enables color on the destination terminal unless NO_COLOR is set.
func For(out io.Writer) Color {
	return Color(Capable(out) && os.Getenv("NO_COLOR") == "")
}

// IsTTY reports whether the stream is attached to a terminal.
func IsTTY(stream any) bool {
	file, ok := stream.(*os.File)
	return ok && terminal(file)
}

// Capable reports whether out supports terminal control sequences.
func Capable(out io.Writer) bool {
	term := os.Getenv("TERM")
	return term != "" && term != "dumb" && IsTTY(out)
}

// Color controls styling for human-facing output.
type Color bool

type Style string

const (
	Accent  Style = "\x1b[1;36m"
	Heading Style = "\x1b[1m"
	Warning Style = "\x1b[33m"
	Success Style = "\x1b[32m"
	Failure Style = "\x1b[31m"
	Reset         = "\x1b[0m"
)

// Text styles text that is already safe for terminal output.
func (c Color) Text(style Style, text string) string {
	if !c || style == "" {
		return text
	}
	return string(style) + text + Reset
}

// Count formats a count with a regular English plural.
func Count(n int, singular string) string {
	word := singular
	if n != 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}
