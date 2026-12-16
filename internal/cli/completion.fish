# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

function __git_ez_complete --no-scope-shadowing
    # Fish delegates to "git-ez" after stripping Git's global options.
    # Reuse its option specs, retaining every -C instead of just the last.
    set -l invocation git-ez
    if test "$subcommand" = ez; and set -q _flag_C
        argparse -s C=+ (string match -v 'C=*' (__fish_git_global_optspecs)) -- $cmd
        or return
        set invocation git
        for dir in $_flag_C
            set -a invocation -C "$dir"
        end
        set -a invocation ez
    end
    set -l words (commandline -xpc)
    set -l prefix (commandline -ct)
    command $invocation __complete $words[2..-1] "$prefix" 2>/dev/null
end

complete -c git-ez -f -a '(__git_ez_complete)'
