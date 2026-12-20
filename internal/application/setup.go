// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"

	"github.com/nico97118/git-ez-go/internal/agent"
	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

const routerEndpoint = "https://openrouter.ai/api/v1/chat/completions"

func runSetup(ctx context.Context, g git.Client, q cli.Request, streams cli.Streams) (int, error) {
	scope := "--local"
	if q.Global {
		scope = "--global"
	} else if _, err := g.GitDir(ctx); err != nil {
		return 2, failure.New(failure.Precondition, "Run git ez setup in a Git repository or use git ez setup --global for user defaults.")
	}
	before, err := config.ReadSetup(ctx, g, q.Global)
	if err != nil {
		return 2, err
	}
	out := streams.Err
	color := termstyle.For(out)
	fmt.Fprintln(out, color.Text(termstyle.Heading, "Model setup · git config "+scope))
	if q.Global {
		fmt.Fprintln(out, "Editing user defaults. Repository settings can override them.")
	} else {
		fmt.Fprintln(out, "Editing this repository. Defaults include inherited Git settings.")
	}
	form := setupForm{Form: review.NewForm(q.UI, streams.In, out), out: out, before: before}
	keyHere := false
	if before.APIKey != nil && *before.APIKey != "" {
		r, err := g.Run(ctx, "config", scope, "--name-only", "--get-regexp", `^ez\.apikey$`)
		if err != nil || r.ExitCode > 1 {
			return 2, failure.New(failure.Configuration, "Cannot check the scope of ez.apiKey.")
		}
		keyHere = r.ExitCode == 0
		if keyHere {
			fmt.Fprintln(out, "A key is stored in this Git config. Switching methods will clear it here.")
		} else {
			fmt.Fprintln(out, "An inherited Git key is active. Changes here leave its source untouched.")
		}
	}
	next := before
	if err := form.provider(ctx, &next); err != nil {
		return setupStopped(err)
	}
	for {
		if err := next.Validate(); err != nil {
			return 2, err
		}
		origin, err := agent.CheckProviderSettings(next)
		if err != nil {
			return 2, err
		}
		changes, err := setupChanges(before, next)
		if err != nil {
			return 2, err
		}
		save, err := setupPreview(out, scope, before, next, origin, changes, keyHere)
		if err != nil {
			return 2, err
		}
		title, initial := "Save these settings?", "q"
		if len(changes) == 0 {
			title, initial, save = "No changes needed.", "s", "Continue"
		}
		action, err := form.Choose(ctx, title, initial, review.Option{Key: "s", Label: save}, review.Option{Key: "e", Label: "Edit"}, review.Option{Key: "q", Label: "Cancel"})
		if err != nil || action == "q" {
			return setupStopped(err)
		}
		if action == "e" {
			if err := form.edit(ctx, &next); err != nil {
				return setupStopped(err)
			}
			continue
		}
		if len(changes) != 0 {
			if err := saveSetup(ctx, g, q.Global, before, next, changes); err != nil {
				return 2, err
			}
			fmt.Fprintln(out, color.Text(termstyle.Success, "Settings saved to git config "+scope+"."))
		}
		break
	}
	return finishSetup(ctx, form, next, q.Global, streams)
}

func finishSetup(ctx context.Context, form setupForm, next config.Config, global bool, streams cli.Streams) (int, error) {
	out := streams.Err
	setupCommand := "git ez setup"
	if global {
		setupCommand += " --global"
		fmt.Fprintln(out, "Run 'git ez probe --offline' in a repository to check its effective settings.")
	}
	if (isRouter(next) || isOpenAI(next)) && next.ResolvedAPIKey(nil) == "" {
		fmt.Fprintln(out, "Authentication is not ready. This service requires a key.")
		if envName.MatchString(next.APIKeyEnv) {
			fmt.Fprintf(out, "Set %s in your environment, then run 'git ez probe'. Charges may apply.\n", setupLabel(next.APIKeyEnv, form.before.ResolvedAPIKey(nil)))
		} else {
			fmt.Fprintf(out, "Run '%s' and choose Edit > Authentication.\n", setupCommand)
		}
		return 0, nil
	}
	choice, err := form.Choose(ctx, "Run a live probe with these settings? Charges may apply.", "n", review.Option{Key: "n", Label: "No"}, review.Option{Key: "y", Label: "Yes"})
	if err != nil && !errors.Is(err, io.EOF) {
		return failure.ExitCode(err), err
	}
	if err != nil || choice != "y" {
		fmt.Fprintln(out, "No provider contacted. Run 'git ez probe' when ready to test tool calling. Charges may apply.")
		return 0, nil
	}
	code, err := liveProbe(ctx, next, "text", streams)
	if code != 0 {
		fmt.Fprintf(out, "Settings kept. Run 'git ez probe' to retry or '%s' to edit them.\n", setupCommand)
	}
	return code, err
}

func setupPreview(out io.Writer, scope string, before, next config.Config, origin string, changes []setupChange, keyHere bool) (string, error) {
	key, old := next.ResolvedAPIKey(nil), before.ResolvedAPIKey(nil)
	_, credential := credentialDescription(next, key)
	switch {
	case next.APIKey != nil:
		credential = "Git config (plain text)"
	case envName.MatchString(next.APIKeyEnv) && key == "":
		credential = next.APIKeyEnv + " is unset or empty."
	}
	save := "Save"
	var names []string
	for _, change := range changes {
		switch change.name {
		case "ez.apiKeyEnv":
			// Present both Git keys as the single choice the user made.
			continue
		case "ez.apiKey":
			names = append(names, "authentication")
			switch {
			case keyHere && next.APIKey != nil:
				save = "Save and replace the stored key"
			case keyHere:
				save = "Save and clear the stored key"
			case before.APIKey != nil:
				credential += " (overrides the inherited key)"
			}
		case "ez.requestOptions":
			if len(next.RequestOptions) == 0 {
				names = append(names, "clear request options in this scope")
			} else {
				names = append(names, "ez.requestOptions (save full JSON in this scope)")
			}
		default:
			names = append(names, change.name)
		}
	}
	provider := next.Provider
	if isRouter(next) {
		provider = "OpenRouter (OpenAI-compatible)"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "\n%s\nProvider: %s\nModel: %s\nServer: %s\nAuthentication: %s\n",
		termstyle.For(out).Text(termstyle.Heading, "Review · git config "+scope), provider,
		setupLabel(next.Model, key, old), setupLabel(origin, key, old), setupLabel(credential, old))
	if next.Provider == "ollama" {
		settings, err := agent.InspectOllama(next)
		if err != nil {
			return "", err
		}
		fmt.Fprintln(&text, ollamaSummary(next, settings))
	}
	if len(next.RequestOptions) > 0 {
		fmt.Fprintln(&text, "Custom request options are active.")
	}
	if len(names) != 0 {
		fmt.Fprintln(&text, "Update:", strings.Join(names, ", "))
	}
	_, err := io.WriteString(out, text.String())
	return save, err
}

func setupStopped(err error) (int, error) {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
		return 130, failure.Wrap(failure.Precondition, "Setup cancelled. No settings written.", context.Canceled)
	}
	return 2, err
}

func setupLabel(value string, keys ...string) string {
	for _, key := range keys {
		if key != "" {
			value = strings.ReplaceAll(value, key, "<redacted>")
		}
	}
	return review.SafeText(strings.ReplaceAll(value, "\n", `\n`))
}

type setupChange struct{ name, value string }

func setupChanges(before, after config.Config) ([]setupChange, error) {
	var changes []setupChange
	newServer := after.Endpoint != before.Endpoint || after.Provider != before.Provider
	writeAuth := !reflect.DeepEqual(before.APIKey, after.APIKey) || after.APIKeyEnv != before.APIKeyEnv ||
		(after.APIKey == nil && (before.Model == "" || newServer))
	// Save credentials with their destination. A later change of global
	// defaults must not redirect a repository's token to another server.
	pinServer := writeAuth && (after.APIKey != nil || after.APIKeyEnv != "")
	if pinServer || after.Provider != before.Provider || before.Model == "" {
		changes = append(changes, setupChange{"ez.provider", after.Provider})
	}
	if after.Model != before.Model {
		changes = append(changes, setupChange{"ez.model", after.Model})
	}
	if pinServer || after.Endpoint != before.Endpoint {
		changes = append(changes, setupChange{"ez.endpoint", after.Endpoint})
	}
	if writeAuth {
		key := ""
		if after.APIKey != nil {
			key = *after.APIKey
		}
		changes = append(changes, setupChange{"ez.apiKeyEnv", after.APIKeyEnv}, setupChange{"ez.apiKey", key})
	}
	if before.ModelContextTokens != after.ModelContextTokens {
		changes = append(changes, setupChange{"ez.modelContextTokens", strconv.Itoa(after.ModelContextTokens)})
	}
	if before.ModelMaxOutputTokens != after.ModelMaxOutputTokens {
		changes = append(changes, setupChange{"ez.modelMaxOutputTokens", strconv.Itoa(after.ModelMaxOutputTokens)})
	}
	if !reflect.DeepEqual(before.RequestOptions, after.RequestOptions) {
		raw, err := json.Marshal(after.RequestOptions)
		if err != nil {
			return nil, failure.New(failure.Configuration, "Cannot encode ez.requestOptions.")
		}
		changes = append(changes, setupChange{"ez.requestOptions", string(raw)})
	}
	return changes, nil
}
