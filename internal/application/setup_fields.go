// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/nico97118/git-ez-go/internal/agent"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/review"
)

const ollamaEndpoint = "http://localhost:11434/api/chat"

type setupForm struct {
	review.Form
	out    io.Writer
	before config.Config
}

func (f setupForm) edit(ctx context.Context, c *config.Config) error {
	choices := []review.Option{
		{Key: "p", Label: "Provider"}, {Key: "m", Label: "Model"}, {Key: "s", Label: "Server"}, {Key: "a", Label: "Authentication"},
	}
	if c.Provider == "ollama" {
		choices = append(choices, review.Option{Key: "o", Label: "Advanced Ollama settings"})
	}
	if len(c.RequestOptions) > 0 {
		choices = append(choices, review.Option{Key: "r", Label: "Reset all request options to {} in this scope"})
	}
	choices = append(choices, review.Option{Key: "b", Label: "Back to review"})
	action, err := f.Choose(ctx, "What would you like to change?", "m", choices...)
	if err != nil {
		return err
	}
	switch action {
	case "p":
		return f.provider(ctx, c)
	case "m":
		return f.model(ctx, c)
	case "s":
		return f.server(ctx, c)
	case "a":
		return f.authentication(ctx, c, "")
	case "o":
		return f.editOllama(ctx, c)
	case "r":
		c.RequestOptions = map[string]any{}
	}
	return nil
}

func (f setupForm) provider(ctx context.Context, c *config.Config) error {
	var current string
	switch c.Provider {
	case "ollama":
		current = "1"
	case "openai":
		current = "2"
		if isRouter(*c) {
			current = "3"
		}
	}
	initial := current
	if current == "" {
		fmt.Fprintln(f.out, "The configured provider is unknown. Choose a replacement.")
		initial = "2"
	} else if c.Model == "" && isOpenAI(*c) && c.APIKey == nil {
		initial = "1"
	}
	for {
		choice, err := f.Choose(ctx, "Provider", initial, review.Option{Key: "1", Label: "Ollama"}, review.Option{Key: "2", Label: "OpenAI-compatible"}, review.Option{Key: "3", Label: "OpenRouter"})
		if err != nil {
			return err
		}
		next := *c
		if choice != current {
			next.Model = ""
			switch choice {
			case "1":
				next.Provider, next.Endpoint = "ollama", ollamaEndpoint
			case "2":
				next.Provider, next.Endpoint = "openai", config.Defaults().Endpoint
			case "3":
				next.Provider, next.Endpoint = "openai", routerEndpoint
			}
			if c.Provider == "ollama" {
				// Discard Ollama-only draft edits when switching providers.
				next.ModelContextTokens, next.ModelMaxOutputTokens = f.before.ModelContextTokens, f.before.ModelMaxOutputTokens
				next.RequestOptions = f.before.RequestOptions
			}
		}
		proceed, err := f.requestOptions(ctx, &next, choice != current)
		if err != nil {
			return err
		}
		if !proceed {
			continue
		}
		if err := f.model(ctx, &next); err != nil {
			return err
		}
		if choice != current {
			next.APIKey, next.APIKeyEnv = nil, defaultVariable(next)
			// Never reuse a previous credential just because its variable matches a preset.
			if next.APIKeyEnv == c.APIKeyEnv && c.ResolvedAPIKey(nil) != "" {
				if err := f.authentication(ctx, &next, c.APIKeyEnv); err != nil {
					return err
				}
			}
		}
		if _, err := agent.ProviderOrigin(next); err != nil || !config.EndpointAllowed(next.Endpoint, next.AllowInsecureHTTP) {
			fmt.Fprintln(f.out, "The configured server URL is invalid. Enter a replacement.")
			if err := f.server(ctx, &next); err != nil {
				return err
			}
		}
		if next.APIKey != nil && strings.TrimSpace(*next.APIKey) == "" {
			fmt.Fprintln(f.out, "The configured API key is empty. Choose an authentication method.")
			next.APIKey = nil
			if err := f.authentication(ctx, &next, next.APIKeyEnv); err != nil {
				return err
			}
		}
		if next.Provider == "ollama" && (next.ModelContextTokens < config.MinContextTokens || next.ModelContextTokens > config.MaxContextTokens ||
			next.ModelMaxOutputTokens < 1 || next.ModelMaxOutputTokens > config.MaxOutputTokens || next.ModelMaxOutputTokens >= next.ModelContextTokens) {
			fmt.Fprintln(f.out, "Check the configured token limits for this model.")
			if err := f.editOllama(ctx, &next); err != nil {
				return err
			}
		}
		*c = next
		return nil
	}
}

// Keep compatible options silently on the same provider. Switching providers
// requires a decision, and an incompatible object must never be the default.
func (f setupForm) requestOptions(ctx context.Context, c *config.Config, switching bool) (bool, error) {
	if len(c.RequestOptions) == 0 {
		return true, nil
	}
	err := c.ValidateRequestOptions()
	if err == nil && c.Provider == "ollama" {
		_, err = agent.InspectOllama(*c)
	}
	if err == nil && !switching {
		return true, nil
	}
	title := "Existing request options may be provider-specific."
	first := review.Option{Key: "k", Label: "Keep existing options"}
	if err != nil {
		title = "Existing ez.requestOptions are incompatible with this provider."
		first = review.Option{Key: "b", Label: "Back to provider selection"}
	}
	action, err := f.Choose(ctx, title, first.Key, first,
		review.Option{Key: "r", Label: "Reset to {} in this scope"}, review.Option{Key: "q", Label: "Cancel"})
	if err != nil {
		return false, err
	}
	switch action {
	case "q":
		return false, context.Canceled
	case "b":
		return false, nil
	case "r":
		c.RequestOptions = map[string]any{}
	}
	return true, nil
}

func (f setupForm) model(ctx context.Context, c *config.Config) error {
	label := "Model ID (tool calling required)"
	if c.Model != "" {
		label += " [" + setupLabel(c.Model, c.ResolvedAPIKey(nil)) + "]"
	}
	switch {
	case c.Provider == "ollama":
		fmt.Fprintln(f.out, "For local models, run 'ollama ls' to list installed IDs.")
	case isRouter(*c):
		fmt.Fprintln(f.out, "Use an OpenRouter model ID in provider/model format.")
	default:
		fmt.Fprintln(f.out, "Use the exact model ID accepted by your server.")
	}
	for {
		value, err := f.Field(ctx, label)
		if err != nil {
			return err
		}
		if value != "" {
			c.Model = value
		}
		if strings.TrimSpace(c.Model) != "" {
			return nil
		}
		fmt.Fprintln(f.out, "Enter a model ID to continue.")
	}
}

func (f setupForm) server(ctx context.Context, c *config.Config) error {
	label := "Endpoint URL"
	if origin, err := agent.ProviderOrigin(*c); err == nil && config.EndpointAllowed(c.Endpoint, c.AllowInsecureHTTP) {
		label += " [keep " + setupLabel(origin, c.ResolvedAPIKey(nil)) + " including its path]"
	}
	previous := *c
	for {
		value, err := f.Field(ctx, label)
		if err != nil {
			return err
		}
		if value == "" {
			value = previous.Endpoint
		}
		c.Endpoint = value
		if !config.EndpointAllowed(value, c.AllowInsecureHTTP) {
			fmt.Fprintln(f.out, "Enter an HTTPS server URL without credentials, query or fragment. Local HTTP is allowed.")
			continue
		}
		if _, err := agent.ProviderOrigin(*c); err != nil {
			fmt.Fprintln(f.out, err)
			continue
		}
		if value == previous.Endpoint {
			return nil
		}
		// A changed URL, even just the path, requires a fresh authentication choice.
		c.APIKey, c.APIKeyEnv = nil, defaultVariable(*c)
		return f.authentication(ctx, c, previous.APIKeyEnv)
	}
}

func isRouter(c config.Config) bool {
	return c.Provider == "openai" && agent.SameEndpoint(c.Endpoint, routerEndpoint, c.Provider)
}

func isOpenAI(c config.Config) bool {
	return c.Provider == "openai" && agent.SameEndpoint(c.Endpoint, config.Defaults().Endpoint, c.Provider)
}

func defaultVariable(c config.Config) string {
	switch {
	case isRouter(c):
		return "OPENROUTER_API_KEY"
	case isOpenAI(c):
		return "OPENAI_API_KEY"
	case c.Provider == "ollama" && agent.SameEndpoint(c.Endpoint, ollamaEndpoint, c.Provider):
		return "LOCAL_MODEL_API_KEY"
	default:
		return "MY_MODEL_TOKEN"
	}
}

func (f setupForm) authentication(ctx context.Context, c *config.Config, previousVariable string) error {
	initial := "e"
	if c.APIKey != nil {
		initial = "g"
	} else if c.APIKeyEnv == "" && previousVariable == "" {
		initial = "n"
	}
	method, err := f.Choose(ctx, "Authentication", initial,
		review.Option{Key: "e", Label: "Environment variable (recommended)"},
		review.Option{Key: "g", Label: "Store API key in Git config (plain text)"},
		review.Option{Key: "n", Label: "No authentication"})
	if err != nil {
		return err
	}
	switch method {
	case "n":
		c.APIKey, c.APIKeyEnv = nil, ""
	case "g":
		label := "API key (hidden input, saved in plain text)"
		if c.APIKey != nil {
			label += " [Enter to keep current key]"
		}
		for {
			key, err := f.Secret(ctx, label)
			if err != nil {
				return err
			}
			if key == "" && c.APIKey != nil {
				return nil
			}
			if key != "" && strings.IndexFunc(key, func(r rune) bool { return r < '!' || r > '~' }) < 0 {
				c.APIKey, c.APIKeyEnv = &key, ""
				return nil
			}
			fmt.Fprintln(f.out, "Enter a non-empty API key using printable ASCII without spaces.")
		}
	case "e":
		name := c.APIKeyEnv
		if name == "" {
			name = defaultVariable(*c)
		}
		if name == previousVariable || !envName.MatchString(name) {
			name = ""
		}
		label := "Token environment variable (name only, never paste a token)"
		if name != "" {
			label += " [" + setupLabel(name, c.ResolvedAPIKey(nil)) + "]"
		}
		for {
			answer, err := f.Field(ctx, label)
			if err != nil {
				return err
			}
			if answer == "" {
				answer = name
			}
			if envName.MatchString(answer) {
				c.APIKey, c.APIKeyEnv = nil, answer
				return nil
			}
			fmt.Fprintln(f.out, "Enter an environment variable name such as MY_MODEL_TOKEN.")
		}
	}
	return nil
}
