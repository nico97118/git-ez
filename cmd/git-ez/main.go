// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/nico97118/git-ez-go/internal/application"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/sequence"
)

func main() {
	// User diagnostics flow through the CLI reporter and local audit. Framework
	// console logs can contain unrestricted payloads and corrupt active prompts.
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if len(os.Args) > 1 && os.Args[1] == sequence.Helper {
		os.Exit(sequence.Main(os.Args[2:]))
	}
	buildVersion, err := currentVersion()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code := cli.RunCLI(ctx, os.Args[1:], buildVersion, cli.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}, application.Application{Version: buildVersion})
	stop()
	os.Exit(code)
}
