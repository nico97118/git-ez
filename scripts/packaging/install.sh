#!/bin/sh
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only
set -eu
umask 077
LC_ALL=C
export LC_ALL
fail() { printf 'git-ez installer: %s\n' "$*" >&2; exit 1; }
prefix=${HOME:-}/.local
while [ "$#" -gt 0 ]; do
    case $1 in
        --help) printf '%s\n' 'Usage: ./install.sh [--prefix DIRECTORY]' 'Offline installation; default: $HOME/.local. Requires Git 2.38+.'; exit 0 ;;
        --prefix) [ "$#" -ge 2 ] && [ -n "$2" ] || fail 'Missing prefix.'; prefix=$2; shift 2 ;;
        *) fail "Unknown argument: $1" ;;
    esac
done
[ "$prefix" != /.local ] || fail 'HOME is required; use --prefix.'
prepared=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
tag='@VERSION@'
target='@TARGET@'
for utility in git awk uname mktemp cp chmod mv mkdir grep dirname rm; do
    command -v "$utility" >/dev/null 2>&1 || fail "Required utility not found: $utility"
done
    git_version=$(git --version) || fail 'Cannot execute Git.'
    printf '%s\n' "$git_version" | awk '
        $1=="git" && $2=="version" {split($3,v,"."); if(v[1]+0>2 || (v[1]+0==2 && v[2]+0>=38)) ok=1}
        END {exit !ok}' || fail 'Git 2.38 or newer is required. Install or upgrade Git yourself, then retry.'
    case $(uname -s) in Linux) system=linux ;; FreeBSD) system=freebsd ;; Darwin) system=darwin ;; *) fail 'Unsupported operating system; supported: Linux, FreeBSD, macOS.' ;; esac
    case $(uname -m) in x86_64|amd64) architecture=amd64 ;; aarch64|arm64) architecture=arm64 ;; *) fail 'Unsupported architecture; supported: amd64 and arm64.' ;; esac
    if command -v sha256sum >/dev/null 2>&1; then
        checksum() { sha256sum "$1" | awk '{print $1}'; }
    elif command -v shasum >/dev/null 2>&1; then
        checksum() { shasum -a 256 "$1" | awk '{print $1}'; }
    elif command -v sha256 >/dev/null 2>&1; then
        checksum() { sha256 -q "$1"; }
    else fail 'A SHA-256 utility is required: sha256sum, shasum or sha256.'; fi

[ "$system/$architecture" = "$target" ] || fail "Archive target $target does not match $system/$architecture."
[ ! -L "$prepared/docs" ] && [ ! -L "$prepared/docs/man" ] || fail 'Symlink in archive documentation path.'
for file in git-ez docs/man/git-ez.1 LICENSE NOTICE source.txt build.json sbom.cdx.json dependencies.json docs/installation.md; do
    [ -f "$prepared/$file" ] && [ ! -L "$prepared/$file" ] && [ -s "$prepared/$file" ] || fail "Missing or invalid file: $file"
done
[ "$(checksum "$prepared/build.json")" = '@BUILD_SHA256@' ] || fail 'Build metadata checksum mismatch.'
[ "$(checksum "$prepared/git-ez")" = '@BINARY_SHA256@' ] || fail 'Binary checksum mismatch.'
[ "$(checksum "$prepared/docs/man/git-ez.1")" = '@MANUAL_SHA256@' ] || fail 'Manual checksum mismatch.'
[ -x "$prepared/git-ez" ] && [ "$("$prepared/git-ez" --version)" = "git-ez $tag" ] || fail 'Executable version mismatch or incompatible host.'
staged_binary= staged_manual=
cleanup() {
    [ -z "$staged_binary" ] || rm -f "$staged_binary"
    [ -z "$staged_manual" ] || rm -f "$staged_manual"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
check_directory_path() {
    checked=$1
    while [ "$checked" != / ] && [ "$checked" != . ]; do
        [ ! -L "$checked" ] || fail "Symlink in destination path: $checked"
        if [ -e "$checked" ]; then [ -d "$checked" ] || fail "Not a directory: $checked"; fi
        checked=$(dirname -- "$checked")
    done
}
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
check_directory_path "$prefix/bin"
check_directory_path "$prefix/share/man/man1"
destination=$prefix/bin/git-ez
if [ -e "$destination" ] || [ -L "$destination" ]; then
    [ -f "$destination" ] && [ -x "$destination" ] && [ ! -L "$destination" ] || fail "Refusing to replace non-regular executable: $destination. Inspect it and install manually."
    existing=$("$destination" --version 2>/dev/null) || fail 'Existing executable cannot identify itself; inspect it and install manually.'
    case $existing in 'git-ez '*) ;; *) fail 'Refusing to overwrite an unrelated executable; inspect it and install manually.' ;; esac
fi
[ ! -e "$prefix/share/man/man1/git-ez.1" ] || { [ -f "$prefix/share/man/man1/git-ez.1" ] && grep -Eq '^\.TH[[:space:]]+(GIT-EZ|"GIT-EZ")([[:space:]]|$)' "$prefix/share/man/man1/git-ez.1"; } || fail 'Unrecognized manual destination.'
[ ! -d "$prefix/share/man/man1/git-ez.1" ] && [ ! -L "$prefix/share/man/man1/git-ez.1" ] || fail 'Manual destination must not be a directory or symlink; inspect it and install manually.'
(umask 022; mkdir -p "$prefix/bin" "$prefix/share/man/man1") || fail 'Cannot create installation directories. Choose a writable --prefix; sudo is never automatic.'
staged_binary=$(mktemp "$prefix/bin/.git-ez.XXXXXXXX") || fail 'Cannot prepare executable replacement.'
staged_manual=$(mktemp "$prefix/share/man/man1/.git-ez.XXXXXXXX") || fail 'Cannot prepare manual replacement.'
cp "$prepared/git-ez" "$staged_binary" && chmod 755 "$staged_binary" || fail 'Cannot prepare executable replacement.'
cp "$prepared/docs/man/git-ez.1" "$staged_manual" && chmod 644 "$staged_manual" || fail 'Cannot prepare manual replacement.'
[ "$("$staged_binary" --version)" = "git-ez $tag" ] || fail 'Prepared executable cannot run.'
# Each rename stays on its destination filesystem. Publish the binary last.
mv -f "$staged_manual" "$prefix/share/man/man1/git-ez.1" || fail 'Cannot install manual; existing executable preserved.'
staged_manual=
mv -f "$staged_binary" "$destination" || fail 'Cannot replace executable.'
staged_binary=
[ "$("$destination" --version)" = "git-ez $tag" ] || fail 'Installed executable verification failed.'
printf 'Installed git-ez %s: %s\nManual: %s/share/man/man1/git-ez.1\n' "$tag" "$destination" "$prefix"
case :${PATH:-}: in *:"$prefix/bin":*) ;; *) printf 'Add %s/bin to PATH, then run: git ez --version\n' "$prefix" ;; esac
# Manual discovery is reported, never configured: the installer changes no
# PATH, MANPATH or startup file. The check runs man's own resolution with
# -w, so it reflects the platform rules (PATH-derived or configured search
# paths) instead of parsing ambiguous tool output. Without man, or when the
# installed page is not found, keep the explicit hint.
manual_location=
if command -v man >/dev/null 2>&1; then
    manual_location=$(man -w git-ez 2>/dev/null) || manual_location=
fi
case $manual_location in
    "$prefix/share/man/man1/git-ez.1")
        printf 'Manual is on the man search path; use: man git-ez\n'
        ;;
    *)
        printf 'The man search path does not cover %s/share/man. Use: MANPATH="%s/share/man:" man git-ez\n' "$prefix" "$prefix"
        printf 'Or read the manual without an installed copy: git ez man | man -l -\n'
        ;;
esac
