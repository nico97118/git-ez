// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"embed"
	"strings"
)

//go:embed prompt.txt
var resolutionPrompt string

//go:embed analysis_prompt.txt
var analysisPrompt string

//go:embed prompt.txt
var promptFS embed.FS

const gitContextSlot = "{{git_context}}"

const resolutionGitContext = `For cherry-pick, ours is the current branch, theirs is the selected commit,
and base is its parent (or the empty tree for a root commit).
For revert, ours is the current branch, base is the commit being reverted,
and theirs is its parent (or the empty tree). Apply the inverse change while
preserving later work.
For stash-pop, ours is the current worktree's indexed version, theirs is the
stashed worktree version, and base is the commit on which the stash was created.
For merge, ours is the current branch and theirs is the target being merged.
For rebase, ours is the pinned rebase base plus commits replayed so far.
The upstream target selects commits and need not be contained in the result with
--onto or --keep-base. Use rebase_base_sha when supplied.
Theirs is ONLY the source commit currently being replayed.`

const analysisGitContext = `For a merge or cherry-pick, ours is the current
branch and theirs is the incoming change. For a rebase, ours is the base plus
commits replayed so far, and theirs is the commit currently being replayed.
For revert, base is the reverted commit and theirs is its parent (or the empty
tree). For stash-pop, theirs is the stashed worktree version and base is the
stash's original HEAD. Ours is the current index for both operations.`

func promptInstructions(analyzing bool) string {
	if analyzing {
		return strings.Replace(strings.TrimSuffix(analysisPrompt, "\n"), gitContextSlot, analysisGitContext, 1)
	}
	return strings.Replace(resolutionPrompt, gitContextSlot, resolutionGitContext, 1)
}
