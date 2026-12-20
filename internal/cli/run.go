// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/manual"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

type Streams struct {
	In       io.Reader
	Out, Err io.Writer
}

// Handler is the application boundary. It returns native Git status unchanged
// where applicable. Domain errors use failure.ExitCode. No AI framework appears
// in this contract; the Phase 3 engine will implement integration dispatch.
type Handler interface {
	Execute(context.Context, Request, Streams) (int, error)
}

func RunCLI(ctx context.Context, args []string, version string, streams Streams, handler Handler) int {
	if len(args) != 0 && args[0] == "__complete" {
		return writeCompletion(streams.Out, completionCandidates(args[1:]))
	}
	r, e := Parse(args)
	if e != nil {
		return diagnostic(streams.Err, e)
	}
	if r.Action == Version {
		if _, e = fmt.Fprintln(streams.Out, "git-ez "+version); e != nil {
			return 2
		}
		return 0
	}
	if r.Action == Help {
		if _, e = io.WriteString(streams.Out, helpText(r, termstyle.For(streams.Out))); e != nil {
			return 2
		}
		return 0
	}
	if r.Command == "completion" {
		if _, e = io.WriteString(streams.Out, completionScript(*r.Target)); e != nil {
			return 2
		}
		return 0
	}
	if r.Command == "man" {
		// The manual page is embedded; printing it needs no repository,
		// configuration, provider or handler.
		if _, e = streams.Out.Write(manual.Page()); e != nil {
			return 2
		}
		return 0
	}
	if e = ctx.Err(); e != nil {
		return diagnostic(streams.Err, e)
	}
	if handler == nil {
		return diagnostic(streams.Err, failure.New(failure.Precondition, "This foundation build has no integration, probe or audit service yet; see the Phase 2 milestone report"))
	}
	code, e := handler.Execute(ctx, r, streams)
	if e != nil {
		diagnostic(streams.Err, e)
		// Python reports an interrupted assisted noninteractive integration as
		// a failed run; interactive and foreground native interruption use 130.
		return ExecutionExitCode(r, code, e)
	}
	return code
}

// ExecutionExitCode gives the exit status for a dispatched request.
func ExecutionExitCode(r Request, code int, err error) int {
	return failure.ExecutionExitCode(r.Command, r.Continue, r.Interactive, code, err)
}

type hintedError struct {
	error
	hint func(io.Writer)
}

func (e hintedError) Unwrap() error { return e.error }

// WithHint keeps follow-up instructions after the primary diagnostic without
// changing the original error's message, classification or exit status.
func WithHint(err error, hint func(io.Writer)) error {
	return &hintedError{err, hint}
}

func diagnostic(w io.Writer, e error) int {
	_, _ = fmt.Fprintln(w, termstyle.For(w).Text(termstyle.Failure, "git-ez:")+" "+safeText(e.Error()))
	if detail, ok := e.(*hintedError); ok {
		detail.hint(w)
	}
	return failure.ExitCode(e)
}
func safeText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if !unicode.IsPrint(r) || r == '`' {
			fmt.Fprintf(&b, "\\u%04x", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func helpText(r Request, color termstyle.Color) string {
	var b strings.Builder
	path := "git ez"
	if r.Command != "" {
		path = r.String()
	}
	if r.AuditCommand != "" {
		if r.AuditCommand != "list" {
			path += " [run-id]"
		}
		path += " " + r.AuditCommand
	}
	fmt.Fprintf(&b, "%s %s", color.Text(termstyle.Heading, "usage:"), path)
	switch r.Command {
	case "":
		fmt.Fprintf(&b, " {%s} ...\n\nLocal Git integration with traceable AI conflict resolution.\nUse git -C <directory> ez <command> to run in another worktree.\nRun git ez setup to configure a model in this repository.\n", strings.Join(commands, ","))
	case "audit":
		if r.AuditCommand == "" {
			b.WriteString(" [run-id] [show|inspect|conflicts|export] [arguments] [options]\n       git ez audit list [options]\n\nUse a full ID or a unique prefix of at least eight characters. Omit it for the latest finalized execution. Without arguments, browse audits on a terminal or show the latest summary.\n")
		} else if r.AuditCommand == "conflicts" {
			b.WriteString(" [NUMBER-OR-ID] [--ui=auto|plain|rich] [--view summary|diff|timeline] [--latest | --path directory-or-file.audit] [--format text|json]\n")
			b.WriteString("\nWithout a conflict number or ID, browse conflicts on a compatible terminal or print the list otherwise. Use --ui=plain to always print the list.\n")
		} else if r.AuditCommand == "show" {
			b.WriteString(" [--latest | --path directory-or-file.audit] [--format text|json]\n")
		} else if r.AuditCommand == "inspect" {
			b.WriteString(" [--latest | --path directory-or-file.audit]\n")
		} else if r.AuditCommand == "export" {
			b.WriteString(" [--latest] [--output file.audit]\n")
		} else {
			b.WriteString(" [--ui=auto|plain|rich] [--format text|json]\n")
		}
	case "completion":
		fmt.Fprintf(&b, " {%s}\n\nPrint a shell completion script.\n", strings.Join(completionShells, ","))
	case "man":
		b.WriteString("\nPrint the manual page to stdout in roff format. View it without an installed copy: git ez man | man -l -\n")
	case "stash":
		b.WriteString(" pop [options] [stash@{N}]\n")
	case "stash-pop":
		b.WriteString(" [options] [stash@{N}]\n\nApply a stash and review any conflict resolution. If Git hits a conflict, the stash entry is retained.\n")
	case "resolve":
		b.WriteString(" [options]\n\nResolve and stage existing conflicts. Resume the Git operation yourself.\n")
	case "setup":
		b.WriteString(` [--global] [--ui=auto|plain|rich]

Configure a model in this repository. Use --global to edit user defaults
instead, even outside a repository. Select a provider, type a model ID
and review the proposed defaults. For local Ollama models, run 'ollama ls'.
Choose Edit to change one setting. Only Save writes changes.
Authentication: environment variable (recommended), API key in Git config
(masked input, plain-text storage), or no authentication. Local choices
can override inherited keys without changing your global configuration.
Ollama uses git-ez token limits automatically. Advanced settings let you
adjust those limits and reasoning without editing JSON.
The offline check makes no requests. An optional live probe may incur charges.
`)
	case "probe":
		b.WriteString(" [--offline] [--format text|json]\n\nUse --offline to inspect model settings without contacting a provider.\nBy default, test tool calling with the configured model. This may incur charges.\nReports use stdout. Use --format=json for JSON. Diagnostics use stderr.\n")
		b.WriteString(`
Run git ez setup for guided configuration, or configure a fresh repository manually.
  Choose one provider and replace MODEL_ID with a model that supports tools.

  Local Ollama
    git config --local ez.provider ollama
    git config --local ez.model MODEL_ID

  OpenAI-compatible server
    git config --local ez.provider openai
    git config --local ez.model MODEL_ID
    git config --local ez.endpoint https://YOUR_SERVER/v1/chat/completions
    git config --local ez.apiKeyEnv MY_MODEL_TOKEN

  Prefer environment variables. A nonempty ez.apiKey takes precedence.
  Run git ez probe --offline and check the server and credential source first.
`)
	default:
		fmt.Fprintf(&b, " [options] <target> [--check SHELL-COMMAND]\n       %s --continue [--assume-yes] [--ui=auto|plain|rich] [--quiet] [--verbose] [--run-id-file PATH]", path)
		if r.continuationOption("check") {
			b.WriteString(" [--check SHELL-COMMAND]")
		}
		if r.Command == "merge" {
			b.WriteString(" [--record-conflict]")
		}
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "\n%s\n", color.Text(termstyle.Heading, "options:"))
	for _, flag := range specs(r.Command, r.AuditCommand) {
		if flag.name == "gpg-sign" {
			fmt.Fprintf(&b, "  --%s[=KEY], -%s[KEY]\n", flag.name, flag.short)
			continue
		}
		fmt.Fprintf(&b, "  --%s", flag.name)
		if flag.short != "" {
			fmt.Fprintf(&b, ", -%s", flag.short)
		}
		switch {
		case flag.name == "ui":
			b.WriteString("=auto|plain|rich")
		case flag.name == "check":
			b.WriteString(" SHELL-COMMAND")
		case flag.name == "log":
			b.WriteString("[=N]")
		case flag.arity == 1:
			b.WriteString(" VALUE")
		}
		b.WriteByte('\n')
	}
	if r.Command == "rebase" || r.Command == "merge" || r.Command == "cherry-pick" || r.Command == "revert" || r.Command == "stash-pop" || r.Command == "resolve" {
		b.WriteString("\nConflict proposals are reviewed by default. Use --assume-yes to apply eligible proposals automatically.\n--ui=auto uses rich menus on compatible terminals and text prompts otherwise. Use --ui=plain to force text prompts.\n")
		b.WriteString("\nPass --check a single command string, for example --check 'go test ./...'. It runs with sh -c on each proposal before staging, including with --assume-yes. No proposal means no check.\n")
		b.WriteString("--quiet also requests native quiet mode where supported; --verbose controls git-ez reporting.\n")
	}
	return b.String()
}
