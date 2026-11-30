#!/bin/sh
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only
set -eu
LC_ALL=C
export LC_ALL
fail() { printf 'git-ez uninstaller: %s\n' "$*" >&2; exit 1; }
prefix=${HOME:-}/.local
while [ "$#" -gt 0 ]; do
    case $1 in
        --help) printf '%s\n' 'Usage: ./uninstall.sh [--prefix DIRECTORY]' 'Default: $HOME/.local. Preserves configuration, credentials and audits.'; exit 0 ;;
        --prefix) [ "$#" -ge 2 ] && [ -n "$2" ] || fail 'Missing prefix.'; prefix=$2; shift 2 ;;
        *) fail "Unknown argument: $1" ;;
    esac
done
[ "$prefix" != /.local ] || fail 'HOME is required; use --prefix.'
case $prefix in /*) ;; *) prefix=$(pwd)/$prefix ;; esac
# macOS system aliases are fixed OS paths, unlike user-controlled destination links.
case $prefix in /tmp|/tmp/*|/var|/var/*|/etc|/etc/*)
    system_alias=${prefix#/}
    system_alias=/${system_alias%%/*}
    if [ "$(uname -s)" = Darwin ] && [ -L "$system_alias" ]; then
        [ "$(CDPATH= cd -P "$system_alias" && pwd -P)" = "/private$system_alias" ] || fail "Unexpected system alias: $system_alias"
        prefix=/private$prefix
    fi ;;
esac
case /$prefix/ in */../*|*/./*|*///*) fail 'Prefix must be a normalized directory path.' ;; esac
for path in "$prefix/bin" "$prefix/share/man/man1"; do
    while [ "$path" != / ]; do
        [ ! -L "$path" ] || fail "Symlink in destination path: $path"
        [ ! -e "$path" ] || [ -d "$path" ] || fail "Not a directory: $path"
        path=$(dirname -- "$path")
    done
done
binary=$prefix/bin/git-ez
manual=$prefix/share/man/man1/git-ez.1
# Validate both before removing either. Identification is deliberately conservative;
# a version response/header is a convention, not proof of provenance.
if [ -e "$binary" ] || [ -L "$binary" ]; then
    [ -f "$binary" ] && [ -x "$binary" ] && [ ! -L "$binary" ] || fail 'Ambiguous executable destination.'
    version=$("$binary" --version) || fail 'Cannot identify executable.'
    case $version in 'git-ez '*) ;; *) fail 'Unrecognized executable.' ;; esac
fi
if [ -e "$manual" ] || [ -L "$manual" ]; then
    [ -f "$manual" ] && [ ! -L "$manual" ] && grep -Eq '^\.TH[[:space:]]+(GIT-EZ|"GIT-EZ")([[:space:]]|$)' "$manual" || fail 'Unrecognized manual.'
fi
rm -f "$binary" "$manual"
printf 'Removed git-ez files under %s (if present).\n' "$prefix"
