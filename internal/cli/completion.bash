# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

_git_ez ()
{
	local start=$((__git_cmd_idx + 1)) candidates
	candidates=$(command git-ez __complete "${words[@]:start:cword-start}" "$cur")
	if [ -n "$candidates" ]; then
		__gitcomp_nl "$candidates"
	elif [ "${BASH_VERSINFO[0]}" -ge 4 ]; then
		compopt +o default +o bashdefault 2>/dev/null
	else
		# Bash 3 cannot change the active Git completion options.
		# An empty match suppresses the fallback without inserting text.
		COMPREPLY=('')
	fi
}

if declare -F __git_complete >/dev/null; then
	__git_complete git-ez _git_ez
fi
