// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/nico97118/git-ez-go/internal/agent"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/review"
	"github.com/nico97118/git-ez-go/internal/termstyle"
)

// probeText presents only recorded outcomes. Responses, tool payloads and
// implementation error types remain available in the explicitly requested JSON.
func probeText(raw []byte, color termstyle.Color, advice string) (string, error) {
	var report struct {
		Provider, Model, Status string
		Checks                  []struct {
			Name string
			OK   bool
		}
		Error *struct {
			Message    string
			StatusCode *int `json:"status_code"`
		}
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return "", err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%s %s\n%s %s\n\n", color.Text(termstyle.Heading, "Provider:"), review.SafeText(report.Provider), color.Text(termstyle.Heading, "Model:"), review.SafeText(report.Model))
	checks := map[string]bool{}
	for _, check := range report.Checks {
		checks[check.Name] = check.OK
	}
	for _, check := range []struct{ name, label, advice string }{
		{"chat", "Chat response", "The model did not return the expected chat reply. Check ez.model and ez.requestOptions."},
		{"tool_call", "Native tool calling", "The expected tool call was missing or invalid. Check that the model and endpoint support native tool calls."},
		{"tool_result_roundtrip", "Response after tool execution", "The model did not return the expected tool result. Check that the endpoint preserves tool calls and their results."},
	} {
		status := "NOT RUN"
		var style termstyle.Style
		if ok, present := checks[check.name]; present {
			status = "FAIL"
			style = termstyle.Failure
			if ok {
				status = "OK"
				style = termstyle.Success
			} else if advice == "" {
				advice = check.advice
			}
		}
		fmt.Fprintf(&out, "[%s] %s\n", color.Text(style, status), check.label)
	}
	if report.Status == "compatible" {
		out.WriteString("\nProvider protocol is compatible.\n")
	} else {
		out.WriteString("\nProvider protocol compatibility could not be confirmed.\n")
		if advice != "" {
			fmt.Fprintln(&out, advice)
		} else if report.Error != nil && report.Error.Message != "" {
			fmt.Fprintf(&out, "Reason: %s\n", review.SafeText(report.Error.Message))
		}
		if report.Error != nil && report.Error.StatusCode != nil {
			fmt.Fprintf(&out, "HTTP status: %d\n", *report.Error.StatusCode)
		}
	}
	out.WriteString("Conflict-resolution quality was not tested.")
	return out.String(), nil
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Keep the offline report separate from the live protocol results. Only
// include the server origin, as a configured URL path may contain a token.
func offlineProbe(c config.Config, format string, out io.Writer) (int, error) {
	origin, err := agent.CheckProviderSettings(c)
	if err != nil {
		return 2, err
	}
	model := c.Model
	key := c.ResolvedAPIKey(nil)
	source, detail := credentialDescription(c, key)
	if key != "" {
		model = strings.ReplaceAll(model, key, "<redacted>")
		origin = strings.ReplaceAll(origin, key, "<redacted>")
	}
	if format == "json" {
		err = json.NewEncoder(out).Encode(map[string]any{
			"schema_version": 1, "mode": "offline", "provider": c.Provider,
			"model": model, "origin": origin, "credential_source": source,
		})
	} else {
		color := termstyle.For(out)
		_, err = fmt.Fprintf(out, "%s\nProvider: %s\nModel: %s\nServer: %s\nCredential: %s\n\nNo provider contacted. Run git ez probe to test tool calling. Charges may apply.\n",
			color.Text(termstyle.Heading, "Offline configuration"), c.Provider,
			review.SafeText(strings.ReplaceAll(model, "\n", `\n`)), review.SafeText(origin), detail)
	}
	if err != nil {
		return 2, failure.Wrap(failure.Precondition, "Cannot write offline configuration report", err)
	}
	return 0, nil
}

func credentialDescription(c config.Config, key string) (string, string) {
	source, detail := "none", "None found. Check ez.apiKeyEnv if the server requires a key."
	if c.APIKey != nil {
		source, detail = "git", "ez.apiKey overrides ez.apiKeyEnv. Check inherited Git settings before switching providers."
	} else if c.APIKeyEnv == "" {
		detail = "No authentication"
	} else if key != "" {
		source, detail = "environment", "Environment variable selected by ez.apiKeyEnv"
		if envName.MatchString(c.APIKeyEnv) && !strings.Contains(c.APIKeyEnv, key) {
			detail = "Environment variable " + c.APIKeyEnv
		}
	} else if envName.MatchString(c.APIKeyEnv) {
		detail = "None found. " + c.APIKeyEnv + " is unset or empty."
	}
	return source, detail
}
