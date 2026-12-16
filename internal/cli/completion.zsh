# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

_git_ez_matches () {
	emulate -L zsh
	local -i start=$1 end=$2 index
	shift 2
	local candidates
	local -a prefix matches
	for (( index=start; index<end; index++ )); do
		prefix+=("${(Q)words[index]}")
	done
	candidates=$(command "$@" __complete "${prefix[@]}" "${(Q)PREFIX}" 2>/dev/null)
	if [[ -n $candidates ]]; then
		matches=("${(@f)candidates}")
		compadd -- "${matches[@]}"
	fi
	return 0
}

# Zsh's native Git completion shifts "ez" to the first word and keeps
# Git's parsed options in opt_args. Let Git apply the directory change.
_git-ez () {
	if (( $+opt_args[-C] )); then
		# _arguments escapes colons and backslashes in opt_args.
		local dir=${opt_args[-C]//\\\\/\\}
		dir=${dir//\\:/:}
		_git_ez_matches 2 "$CURRENT" git -C "${(Q)dir}" ez
	else
		_git_ez_matches 2 "$CURRENT" git-ez
	fi
}

# Git's contrib shim keeps "git" and supplies the subcommand index.
_git_ez () {
	_git_ez_matches $((__git_cmd_idx + 2)) $((cword + 1)) git-ez
	_ret=0
}

compdef _git-ez git-ez
