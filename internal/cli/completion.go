// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	_ "embed"
	"fmt"
	"io"
	"strings"
)

//go:embed completion.bash
var bashCompletion string

//go:embed completion.zsh
var zshCompletion string

//go:embed completion.fish
var fishCompletion string

var completionShells = []string{"bash", "fish", "zsh"}

func completionScript(shell string) string {
	switch shell {
	case "bash":
		return bashCompletion
	case "fish":
		return fishCompletion
	default:
		return zshCompletion
	}
}

// The last word is the prefix at the cursor. The preceding words are parsed
// with the same grammar as an invocation, without dispatching a command.
func completionCandidates(words []string) []string {
	if len(words) == 0 {
		return nil
	}
	prefix := words[len(words)-1]
	var optionsEnded bool
	r, err := parse(words[:len(words)-1], &optionsEnded)
	if err != nil || r.Action != Run {
		return nil
	}

	var candidates []string
	if strings.HasPrefix(prefix, "-") && !optionsEnded {
		for _, flag := range specs(r.Command, r.AuditCommand) {
			if r.Continue && !continuationOption(flag.name) {
				continue
			}
			candidates = append(candidates, "--"+flag.name)
			if flag.short != "" {
				candidates = append(candidates, "-"+flag.short)
			}
		}
	} else {
		switch {
		case r.Command == "":
			candidates = commands
		case r.Command == "stash":
			candidates = []string{"pop"}
		case r.Command == "audit" && r.AuditCommand == "":
			candidates = auditCommands
		case r.Command == "completion" && r.Target == nil:
			candidates = completionShells
		}
	}

	var matches []string
	for _, candidate := range candidates {
		if strings.HasPrefix(candidate, prefix) {
			matches = append(matches, candidate)
		}
	}
	return matches
}

func writeCompletion(out io.Writer, candidates []string) int {
	for _, candidate := range candidates {
		if _, err := fmt.Fprintln(out, candidate); err != nil {
			return 2
		}
	}
	return 0
}
