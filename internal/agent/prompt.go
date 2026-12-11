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

func promptInstructions(operation string, analyzing bool) string {
	template := resolutionPrompt
	if analyzing {
		template = strings.TrimSuffix(analysisPrompt, "\n")
	}
	return strings.Replace(template, gitContextSlot, gitContext(operation), 1)
}

func gitContext(operation string) string {
	switch operation {
	case "merge":
		return `Merge the incoming changes into the current branch. Ours is the current
branch, theirs is the merge target, and base is Git's merge base version for
the path. Preserve compatible changes from both sides.`
	case "rebase":
		return `Replay the current source commit on the accumulated rebased history. Ours
is the rebase base plus commits replayed so far, theirs is the source commit
at REBASE_HEAD, and base is its parent version for this replay. Preserve the
commit's intent on the new base. Use rebase_base_sha when provided.
The upstream target selects commits and need not be contained in the result
with --onto or --keep-base.`
	case "cherry-pick":
		return `Apply the selected commit's change to the current branch. Ours is the current
branch, theirs is the selected commit, and base is its parent version (absent
for a root commit). Preserve the branch's other changes.`
	case "revert":
		return `Apply the inverse of the selected commit while preserving later work. Ours
is the current branch, base is the commit being reverted, and theirs is its
parent version (absent for a root commit). Use base-to-theirs as the change
to apply.`
	case "stash-pop":
		return `Apply the stashed worktree changes to the current checkout. Ours is the
checkout's indexed version before the pop, theirs is the stashed worktree
version, and base is the stash's original HEAD. Preserve compatible changes
from both sides.`
	default:
		return `Resolve the existing index conflicts from their base, ours, and theirs
versions. Infer their roles from the available Git evidence.`
	}
}
