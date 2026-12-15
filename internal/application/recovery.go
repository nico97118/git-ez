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
	if q.Command == "cherry-pick" || q.Command == "revert" {
		sequencer, err := g.HasMarker(ctx, "sequencer")
		if err != nil {
			return
		}
		if sequencer {
			fmt.Fprintf(out, "A Git sequence is still in progress. Inspect it and use native Git in the repository:\n  git %s --continue\nTo abort the sequence:\n  git %s --abort\n", q.Command, q.Command)
			return
		}
	}
	if q.Command == "merge" && q.RecordConflict {
		if _, found, err := g.AutoMergeTree(ctx); err != nil || !found {
			fmt.Fprintln(out, "Cannot resume --record-conflict without the native AUTO_MERGE tree. Native git merge --continue will omit the separate conflict commit.")
			return
		}
	}
	args := append([]string{"git", "ez"}, q.ContinuationArgs()...)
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
	for i, arg := range args {
		for _, secret := range secrets {
			if secret != "" {
				arg = strings.ReplaceAll(arg, secret, "<redacted>")
			}
		}
		args[i] = arg
	}
	fmt.Fprintf(out, "%s is still in progress. Review the current changes and stage any remaining resolutions, then resume with:\n  %s\nOr use native Git in the repository:\n  git %s --continue\nTo abort the operation:\n  git %s --abort\n", q.Command, review.SafeText(terminal.Command(args)), q.Command, q.Command)
}
