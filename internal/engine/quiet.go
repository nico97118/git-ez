// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

// quietArgs uses documented native flags, without suppressing streams or changing
// lifecycle commands. Git rejects --quiet combined with native --continue, and
// cherry-pick has no documented quiet option. Rebase remembers its initial mode.
func (q Request) quietArgs(args []string) []string {
	if !q.Quiet {
		return args
	}
	command := 0
	for command+1 < len(args) && args[command] == "-c" {
		command += 2
	}
	if command >= len(args) {
		return args
	}
	switch args[command] {
	case "merge", "rebase", "commit":
	default:
		return args
	}
	for _, arg := range args[command+1:] {
		switch arg {
		case "--continue", "--abort", "--skip", "--quit", "--quiet":
			return args
		}
	}
	result := append([]string{}, args[:command+1]...)
	result = append(result, "--quiet")
	return append(result, args[command+1:]...)
}
