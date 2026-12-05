# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

_git-ez () {
	emulate -L zsh
	local -i start=2 end=$CURRENT index
	local candidates
	local -a prefix matches
	# Zsh's native Git completion shifts "ez" to the first word.
	# Git's contrib shim keeps "git" and supplies the subcommand index.
	if [[ $words[1] == git ]]; then
		start=$((__git_cmd_idx + 2))
		end=$((cword + 1))
	fi
	for (( index=start; index<end; index++ )); do
		prefix+=("${(Q)words[index]}")
	done
	candidates=$(command git-ez __complete "${prefix[@]}" "${(Q)PREFIX}")
	if [[ -n $candidates ]]; then
		matches=("${(@f)candidates}")
		compadd -- "${matches[@]}"
	fi
	return 0
}

# Git's contrib Zsh completion dispatches through the Bash hook.
_git_ez () {
	_git-ez
	_ret=0
}

compdef _git-ez git-ez
