// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/engine"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/terminal"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

// A foreground --continue can fail without an engine error. Git owns the
// exit status and diagnostics. Only describe the index observed at exit.
func nativeStopHint(ctx context.Context, g git.Client, c config.Config, unmerged *int, report *terminal.Reporter) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	prefix := gitPrefix(g.Dir, recoverySecrets(ctx, g, c)...)
	if prefix == "" {
		report.Diagnostic("git-ez: Inspect Git status in the affected worktree before retrying.")
		return
	}
	switch {
	case unmerged == nil:
		report.Diagnostic("git-ez: Inspect the current state with %s status.", prefix)
	case *unmerged > 0:
		report.Diagnostic("git-ez: %s. Resolve and stage the conflicts before continuing.", termstyle.Count(*unmerged, "unmerged path"))
		report.Diagnostic("  For help with supported text conflicts, run %s ez resolve.", prefix)
	default:
		report.Diagnostic("git-ez: No unmerged paths. Check the Git error and review %s diff --cached before retrying.", prefix)
	}
}

// Recovery advice observes current native state; it never resumes Git or a model.
func continuationHint(ctx context.Context, g git.Client, c config.Config, q cli.Request, out io.Writer) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	operation, sequence := g.RecoveryOperation(ctx)
	if operation == "" || operation != q.Command {
		return
	}
	secrets := recoverySecrets(ctx, g, c)
	prefix := gitPrefix(g.Dir, secrets...)
	if prefix == "" {
		fmt.Fprintf(out, "%s is still in progress. Inspect the affected worktree before continuing or aborting there. Its path cannot be shown safely.\n", q.Command)
		return
	}
	if sequence {
		fmt.Fprintf(out, "A Git sequence is still in progress. Review and stage any remaining resolutions, then continue with native Git:\n  %s %s --continue\nTo abort the sequence:\n  %s %s --abort\n", prefix, operation, prefix, operation)
		return
	}
	if q.RecordConflict && !engine.CanRecordConflict(ctx, g) {
		fmt.Fprintf(out, "After resolving and staging, you can continue with an ordinary merge:\n  %s merge --continue\n", prefix)
		return
	}
	fmt.Fprintf(out, "%s is still in progress. Review the current changes and stage any remaining resolutions, then resume with:\n  %s ez %s\n", q.Command, prefix, hintCommand(q.ContinuationArgs(), secrets))
	fmt.Fprintf(out, "Or use native Git:\n  %s %s --continue\nTo abort the operation:\n  %s %s --abort\n", prefix, q.Command, prefix, q.Command)
}

// Return no command if displaying the root could change the directory
// selected by -C. Even single-quoted backslashes can change meaning in Fish.
func gitPrefix(root string, secrets ...string) string {
	if root == "" || strings.ContainsAny(root, "\n\\") || review.SafeText(root) != root {
		return ""
	}
	prefix := terminal.Command([]string{"git", "-C", root})
	for _, secret := range secrets {
		if secret != "" && (strings.Contains(root, secret) || strings.Contains(prefix, secret)) {
			return ""
		}
	}
	return prefix
}

func hintCommand(args, secrets []string) string {
	for i, arg := range args {
		for _, secret := range secrets {
			if secret != "" {
				arg = strings.ReplaceAll(arg, secret, "<redacted>")
			}
		}
		args[i] = arg
	}
	return review.SafeText(terminal.Command(args))
}

func recoverySecrets(ctx context.Context, g git.Client, c config.Config) []string {
	lookup := func(key string) (string, bool) {
		if g.Env == nil {
			return os.LookupEnv(key)
		}
		for _, entry := range g.Env {
			k, v, ok := strings.Cut(entry, "=")
			if ok && k == key {
				return v, true
			}
		}
		return "", false
	}
	secrets := []string{c.ResolvedAPIKey(lookup)}
	// Native continuation can be interrupted before full model config is loaded.
	key, _ := g.Text(ctx, "config", "--get", "ez.apiKey")
	secrets = append(secrets, key)
	keyEnv, _ := g.Text(ctx, "config", "--get", "ez.apiKeyEnv")
	if keyEnv == "" {
		provider, _ := g.Text(ctx, "config", "--get", "ez.provider")
		keyEnv = "OPENAI_API_KEY"
		if provider == "ollama" {
			keyEnv = "LOCAL_MODEL_API_KEY"
		}
	}
	if value, ok := lookup(keyEnv); ok {
		secrets = append(secrets, value)
	}
	return secrets
}
