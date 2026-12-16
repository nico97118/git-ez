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
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/terminal"
)

// Recovery advice observes current native state; it never resumes Git or a model.
func continuationHint(ctx context.Context, g git.Client, c config.Config, q cli.Request, out io.Writer) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	active, err := g.IntegrationActive(ctx, q.Command)
	if err != nil || !active {
		return
	}
	secrets := recoverySecrets(ctx, g, c)
	prefix := gitPrefix(g.Dir, secrets...)
	if prefix == "" {
		fmt.Fprintf(out, "%s is still in progress. Inspect the affected worktree before continuing or aborting there. Its path cannot be shown safely.\n", q.Command)
		return
	}
	if q.Command == "cherry-pick" || q.Command == "revert" {
		sequencer, err := g.HasMarker(ctx, "sequencer")
		if err != nil {
			return
		}
		if sequencer {
			fmt.Fprintf(out, "A Git sequence is still in progress. To continue it:\n  %s %s --continue\nTo abort the sequence:\n  %s %s --abort\n", prefix, q.Command, prefix, q.Command)
			return
		}
	}
	if q.Command == "merge" && q.RecordConflict {
		if _, found, err := g.AutoMergeTree(ctx); err != nil || !found {
			fmt.Fprintf(out, "Cannot resume --record-conflict without the native AUTO_MERGE tree. To continue without the separate conflict commit:\n  %s merge --continue\n", prefix)
			return
		}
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
