// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/cli"
	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/testutil"
)

func TestGitPrefixRequiresAnUnalteredPath(t *testing.T) {
	for _, root := range []string{"/tmp/team's key'word", "/tmp/tab\tproject", "/tmp/line\nbreak", "/tmp/dir\u202e", `/tmp/two\\slashes`} {
		if got := gitPrefix(root, "key'word"); got != "" {
			t.Errorf("unsafe command for %q: %s", root, got)
		}
	}
	if got := gitPrefix("/tmp/team's worktree"); got != `git -C '/tmp/team'"'"'s worktree'` {
		t.Fatal(got)
	}
}

func TestNativeRecoveryHintRedactsCredentialsBeforeShellQuoting(t *testing.T) {
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--abort")
	if result, err := g.Run(t.Context(), "rebase", "feature"); err != nil || result.ExitCode == 0 {
		t.Fatal("expected a rebase conflict", result, err)
	}
	direct := "native'credential"
	environment := "environment'credential"
	configured := "selected'credential"
	testutil.Must(t, g, "config", "ez.apiKey", direct)
	testutil.Must(t, g, "config", "ez.apiKeyEnv", "QUALIFICATION_TOKEN")
	g.Env = testutil.SetEnv(g.Env, "QUALIFICATION_TOKEN", environment)
	for _, loaded := range []bool{false, true} {
		c := config.Defaults()
		if loaded {
			c.APIKey = &configured
		}
		q := cli.Request{Command: "rebase", Continue: true, Check: "validate path's --token \"" + direct + "\" --env \"" + environment + "\" --selected \"" + configured + "\""}
		var out bytes.Buffer
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		continuationHint(ctx, g, c, q, &out)
		text := out.String()
		if !strings.Contains(text, gitPrefix(g.Dir)+" ez rebase --continue --assume-yes '--check=validate path'\"'\"'s --token") || strings.Contains(text, direct) || strings.Contains(text, environment) || strings.Contains(text, "native'\"'\"'credential") || strings.Contains(text, "environment") {
			t.Fatal(text)
		}
		if loaded && strings.Contains(text, configured) {
			t.Fatal("selected secret escaped", text)
		}
		if strings.Count(text, "<redacted>") < 2 {
			t.Fatal(text)
		}
	}
}

func TestRecordConflictHintWithoutNativeTree(t *testing.T) {
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "update-ref", "-d", "AUTO_MERGE")
	var out bytes.Buffer
	continuationHint(context.Background(), g, config.Defaults(), cli.Request{Command: "merge", RecordConflict: true}, &out)
	if strings.Contains(out.String(), "ez merge --continue") || !strings.Contains(out.String(), "AUTO_MERGE") ||
		!strings.Contains(out.String(), gitPrefix(g.Dir)+" merge --continue") {
		t.Fatal(out.String())
	}
}

func TestRecoveryAvoidsAmbiguousSequencerCommands(t *testing.T) {
	g := testutil.Conflicted(t)
	testutil.Must(t, g, "merge", "--quit")
	testutil.Write(t, g, ".git/sequencer/todo", "revert deadbeef\n")
	var out bytes.Buffer
	hint := func(op string) string {
		out.Reset()
		continuationHint(t.Context(), g, config.Defaults(), cli.Request{Command: op, Continue: true}, &out)
		return out.String()
	}
	if text := hint("cherry-pick"); text != "" {
		t.Fatal(text)
	}
	testutil.Write(t, g, ".git/REVERT_HEAD", testutil.Must(t, g, "rev-parse", "feature")+"\n")
	if text := hint("cherry-pick"); text != "" {
		t.Fatal(text)
	}
	if text := hint("revert"); !strings.Contains(text, " revert --continue") || strings.Contains(text, " ez revert") {
		t.Fatal(text)
	}
	testutil.Write(t, g, ".git/CHERRY_PICK_HEAD", testutil.Must(t, g, "rev-parse", "HEAD")+"\n")
	if text := hint("revert"); text != "" {
		t.Fatal(text)
	}
}
