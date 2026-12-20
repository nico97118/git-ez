// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"context"
	"fmt"
	"maps"
	"strconv"

	"github.com/nico97118/git-ez-go/internal/agent"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/review"
)

// Show declared limits alongside any differing values actually sent to Ollama.
// Only display known values, never arbitrary strings from the options JSON.
func ollamaSummary(c config.Config, settings agent.OllamaSettings) string {
	limit := func(n int, actual *int) string {
		if actual == nil {
			return fmt.Sprintf("%d (Ollama default)", n)
		}
		if *actual != n {
			return fmt.Sprintf("%d (Ollama uses %d)", n, *actual)
		}
		return strconv.Itoa(n)
	}
	reasoning := "Model default"
	switch settings.Reasoning {
	case true:
		reasoning = "On"
	case false:
		reasoning = "Off"
	case "low", "medium", "high":
		reasoning = settings.Reasoning.(string)
	case nil:
	default:
		reasoning = "Custom"
	}
	return fmt.Sprintf("Context window: %s\nMax output tokens: %s\nReasoning: %s",
		limit(c.ModelContextTokens, settings.Context), limit(c.ModelMaxOutputTokens, settings.Output), reasoning)
}

func (f setupForm) editOllama(ctx context.Context, c *config.Config) error {
	settings, err := agent.InspectOllama(*c)
	if err != nil {
		return err
	}
	// Keep the original snapshot intact for cancellation and change detection.
	opts := maps.Clone(c.RequestOptions)
	nested, _ := opts["options"].(map[string]any)
	if nested != nil {
		nested = maps.Clone(nested)
		opts["options"] = nested
	}
	remove := func(key string) {
		delete(opts, key)
		delete(nested, key)
	}
	for _, field := range []struct {
		label, key string
		value      *int
	}{
		{"Context window", "num_ctx", &c.ModelContextTokens},
		{"Max output tokens", "num_predict", &c.ModelMaxOutputTokens},
	} {
		label := fmt.Sprintf("%s [%d]", field.label, *field.value)
		_, top := opts[field.key]
		if _, inner := nested[field.key]; top || inner {
			label += " (Enter keeps " + field.key + ", typing a limit removes its override)"
		}
		lower, upper := config.MinContextTokens, config.MaxContextTokens
		if field.key == "num_predict" {
			lower, upper = 1, min(config.MaxOutputTokens, c.ModelContextTokens-1)
		}
		for {
			answer, err := f.Field(ctx, label)
			if err != nil {
				return err
			}
			n := *field.value
			if answer != "" {
				n, err = strconv.Atoi(answer)
			}
			if err != nil || n < lower || n > upper {
				fmt.Fprintf(f.out, "%s must be a whole number between %d and %d.\n", field.label, lower, upper)
				continue
			}
			if answer != "" {
				*field.value = n
				remove(field.key)
			}
			break
		}
	}

	initial := "d"
	choices := []review.Option{{Key: "d", Label: "Model default"}, {Key: "y", Label: "On"}, {Key: "n", Label: "Off"}}
	switch settings.Reasoning {
	case true:
		initial = "y"
	case false:
		initial = "n"
	case nil:
	default:
		initial = "k"
		choices = append(choices, review.Option{Key: "k", Label: "Keep custom value"})
	}
	action, err := f.Choose(ctx, "Reasoning", initial, choices...)
	if err != nil {
		return err
	}
	if action != initial {
		remove("think")
		remove("reasoning")
		if action != "d" {
			opts["reasoning"] = action == "y"
		}
	}
	c.RequestOptions = opts
	return nil
}
