// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCompletionCandidates(t *testing.T) {
	for _, tc := range []struct {
		words []string
		want  []string
	}{
		{[]string{"re"}, []string{"rebase", "revert", "resolve"}},
		{[]string{"audit", "--format", "json", "sh"}, []string{"show"}},
		{[]string{"se"}, []string{"setup"}},
		{[]string{"setup", "--g"}, []string{"--global"}},
		{[]string{"probe", "--off"}, []string{"--offline"}},
		{[]string{"stash", "p"}, []string{"pop"}},
		{[]string{"stash", "pop", "--r"}, []string{"--run-id-file"}},
		{[]string{"stash", "pop", "--con"}, nil},
		{[]string{"audit", "--rep"}, nil},
		{[]string{"audit", "conf"}, []string{"conflicts"}},
		{[]string{"audit", "aabbccdd", "conflicts", "1", "--v"}, []string{"--view"}},
		{[]string{"audit", "in"}, []string{"inspect"}},
		{[]string{"audit", "inspect", "--p"}, []string{"--path"}},
		{[]string{"audit", "export", "-o"}, []string{"-o"}},
		{[]string{"audit", "list", "--format"}, []string{"--format"}},
		{[]string{"audit", "list", "--u"}, []string{"--ui"}},
		{[]string{"merge", "--check", "--a"}, nil},
		{[]string{"merge", "--check=./"}, nil},
		{[]string{"merge", "--check", "echo --help && true", "--ass"}, []string{"--assume-yes"}},
		{[]string{"merge", "--ch", "check", "-y"}, []string{"-y"}},
		{[]string{"merge", "--", "--ass"}, nil},
		{[]string{"merge", "--continue", "--ch"}, nil},
		{[]string{"cherry-pick", "--continue", "--ch"}, nil},
		{[]string{"revert", "--continue", "--ch"}, nil},
		{[]string{"rebase", "--continue", "--ch"}, []string{"--check"}},
		{[]string{"merge", "--check=true", "--con"}, nil},
		{[]string{"rebase", "--check=true", "--con"}, []string{"--continue"}},
		{[]string{"merge", "--continue", "--gpg"}, nil},
		{[]string{"merge", "--continue", "--run"}, []string{"--run-id-file"}},
		{[]string{"merge", "--continue", "--rec"}, []string{"--record-conflict"}},
		{[]string{"rebase", "-qSkey", "--fo"}, []string{"--force-rebase", "--fork-point"}},
		{[]string{"completion", "z"}, []string{"zsh"}},
		{[]string{"completion", "f"}, []string{"fish"}},
	} {
		if got := completionCandidates(tc.words); !slices.Equal(got, tc.want) {
			t.Errorf("completion for %q = %q, want %q", tc.words, got, tc.want)
		}
	}
}

func TestCompletionDoesNotDispatch(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"completion", "bash"}, "_git_ez", 0},
		{[]string{"completion", "zsh"}, "compdef _git-ez git-ez", 0},
		{[]string{"completion", "fish"}, "complete -c git-ez", 0},
		{[]string{"completion", "--help"}, "{bash,fish,zsh}", 0},
		{[]string{"completion", "tcsh"}, "completion requires one of: bash, fish, zsh", 2},
		{[]string{"__complete", "merge", "--ch"}, "--check\n", 0},
	} {
		var out, diagnostics bytes.Buffer
		code := RunCLI(context.Background(), tc.args, "test", Streams{Out: &out, Err: &diagnostics}, nil)
		if code != tc.code || !strings.Contains(out.String()+diagnostics.String(), tc.want) {
			t.Errorf("%q: code %d, stdout %q, stderr %q", tc.args, code, &out, &diagnostics)
		}
	}
}

func TestShellCompletionHooksForwardOnlyGitEzWords(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "parent", "linked tree")
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	const runID = "abcdef0123456789abcdef0123456789"
	if err := os.WriteFile(filepath.Join(target, "run-id"), []byte(runID+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "git-ez")
	if err := os.WriteFile(path, []byte(`#!/bin/sh
if [ "$#" -eq 3 ] && [ "$1" = __complete ] && [ "$2" = audit ] && [ "$3" = abcdef01 ]; then
    exec cat run-id
fi
[ "$#" -eq 6 ] && [ "$1" = __complete ] && [ "$2" = merge ] &&
[ "$3" = main ] && [ "$4" = --check ] && [ "$5" = "echo --help" ] &&
[ "$6" = --ass ] && printf '%s\n' --assume-yes
`), 0700); err != nil {
		t.Fatal(err)
	}
	const fishGit = `
if not set -q fish_complete_path[1]
    set -g fish_complete_path $__fish_data_dir/completions
end
`
	for _, tc := range []struct {
		name, shell, setup, invoke, want string
	}{
		{"bash", "bash", `
__git_complete() { :; }
__gitcomp_nl() { printf '%s\n' "$1"; }
words=(git ez merge main --check "echo --help" --ass ignored)
cur=--ass cword=6 __git_cmd_idx=1
`, "_git_ez", "--assume-yes"},
		{"zsh", "zsh", `
compdef() { :; }
compadd() { printf '%s\n' "$2"; }
words=(ez merge main --check '"echo --help"' --ass ignored)
CURRENT=6 PREFIX=--ass
`, "_git-ez", "--assume-yes"},
		{"fish", "fish", "", `complete -C 'git-ez merge main --check "echo --help" --ass'`, "--assume-yes"},
		{"fish-git", "fish", fishGit, `complete -C 'git ez merge main --check "echo --help" --ass'`, "--assume-yes"},
		{"zsh-git-contrib", "zsh", `
compdef() { :; }
compadd() { printf '%s\n' "$2"; }
words=(git ez merge main --check '"echo --help"' --ass ignored)
cword=6 __git_cmd_idx=1 CURRENT=6 PREFIX=--ass
`, "_git_ez", "--assume-yes"},
		{"bash-worktree", "bash", `
__git_dequote() { dequoted_word=$1; }
__gitcomp_nl() { printf '%s\n' "$1"; }
__git_C_args=(-C parent -C "linked tree")
words=(git "${__git_C_args[@]}" ez audit abcdef01)
cur=abcdef01 cword=7 __git_cmd_idx=5
`, "_git_ez", runID},
		{"zsh-worktree", "zsh", `
compdef() { :; }
compadd() { printf '%s\n' "$2"; }
typeset -A opt_args
opt_args[-C]='parent/linked\\ tree'
opt_args[--no-pager]=''
words=(ez audit abcdef01)
CURRENT=3 PREFIX=abcdef01
`, "_git-ez", runID},
		{"fish-worktree", "fish", fishGit, `complete -C 'git -C parent -C "linked tree" ez audit abcdef01'`, runID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell, err := exec.LookPath(tc.shell)
			if err != nil {
				t.Skipf("%s is unavailable", tc.shell)
			}
			args := []string{"-c", tc.setup + completionScript(tc.shell) + "\n" + tc.invoke}
			if tc.shell == "fish" {
				version, err := exec.Command(shell, "--version").Output()
				if err != nil {
					t.Fatal(err)
				}
				var major, minor, patch int
				_, _ = fmt.Sscanf(string(version), "fish, version %d.%d.%d", &major, &minor, &patch)
				if major < 4 || major == 4 && minor == 0 && patch < 2 {
					t.Skipf("the Git completion requires Fish 4.0.2 or newer, found %s", strings.TrimSpace(string(version)))
				}
				args = append([]string{"--no-config"}, args...)
			}
			cmd := exec.Command(shell, args...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"XDG_CONFIG_HOME="+dir,
				"XDG_DATA_HOME="+dir,
				"GIT_CONFIG_GLOBAL="+os.DevNull,
				"GIT_CONFIG_NOSYSTEM=1",
			)
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != tc.want+"\n" {
				t.Fatalf("completion output %q, error %v", out, err)
			}
		})
	}
}
