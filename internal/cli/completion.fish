# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

function __git_ez_complete
    # Fish's Git completion delegates external "git ez" to "git-ez".
    set -l words (commandline -xpc)
    set -l prefix (commandline -ct)
    command git-ez __complete $words[2..-1] "$prefix"
end

complete -c git-ez -f -a '(__git_ez_complete)'
