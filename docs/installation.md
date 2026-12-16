# Installation and upgrades

Git-ez is experimental. Alpha releases are published at
<https://github.com/nico97118/git-ez/releases>. Look for standalone archives and native
DEB, RPM and FreeBSD pkg files in the release assets starting with
`v0.1.0-alpha.2`. Homebrew distribution is reserved for stable releases.

The new installer supports `--version` only for releases adopting this format.
It rejects the old `v0.1.0-alpha.1` archives before changing installed files. To
install that already published release, use its installer pinned to that tag:

```sh
curl -fsSL https://raw.githubusercontent.com/nico97118/git-ez/v0.1.0-alpha.1/install.sh | sh -s -- --version v0.1.0-alpha.1
```

No old assets are modified and no compatibility fallback is included.

## Requirements

Use native Git **2.38 or newer**, a supported Unix OS/CPU and standard platform
utilities. See [platform compatibility](compatibility.md#platforms-and-qualification) for runtime floors and actual
qualification. Go, Python, Node.js and an agent-framework runtime are not needed
for binary installation or use. Resolving conflicts requires your configured model
endpoint; offline audit consultation does not. Your own validation command may
require additional tools. Prefer a recent Git; see the accepted
[native rebase signoff limitation](compatibility.md#signoff-and-cryptographic-signatures).

## Recommended installer

```sh
curl -fsSL https://raw.githubusercontent.com/nico97118/git-ez/main/install.sh | sh
```

This installs `git-ez` and `git-ez.1` into:

```text
$HOME/.local/bin/git-ez
$HOME/.local/share/man/man1/git-ez.1
```

The script requires a POSIX shell, curl, awk, tar with gzip support, standard Unix
file/text tools and one of `sha256sum`, `shasum` or FreeBSD's `sha256`. It checks Git
but never installs or upgrades it. It uses HTTPS GitHub Release metadata to select
the most recently published stable release. Only if no stable exists does it select
the most recently published pre-release, with a warning. Drafts are excluded.
Selection uses publication time, not lexical version ordering. Only conventional
project tags `vX.Y.Z` and `vX.Y.Z-PRERELEASE` are eligible.

Select exactly a published version, including an older release or pre-release:

```sh
curl -fsSL https://raw.githubusercontent.com/nico97118/git-ez/main/install.sh | sh -s -- --version v0.1.0-alpha.2
```

For a custom prefix, download the script and run it directly:

```sh
curl -fsSL -o install.sh https://raw.githubusercontent.com/nico97118/git-ez/main/install.sh
less install.sh
sh install.sh --prefix /usr/local
```

The last command needs permission to write that prefix. There is no automatic sudo
and no interactive confirmation. `sh install.sh --help` lists the two options.
The equivalent piped invocation is `sh -s -- --prefix /chosen/prefix` after the curl
command. You can pin the installer itself to a release tag instead of `main`:

```sh
curl -fsSL https://raw.githubusercontent.com/nico97118/git-ez/v0.1.0/install.sh | sh -s -- --version v0.1.0
```

That example requires the tag/release to exist. Pinning the script does not itself
pin the selected binary version: supply `--version` when both should be fixed.

The installer resolves one release, checks required asset names (including the separate source asset) and downloads only
that target's archive and its `SHA256SUMS`. It verifies the checksum before inspecting
or extracting the archive, rejects traversal, links, special files and duplicate
paths, checks required files, and runs the prepared executable's exact `--version`.
It does not download source during binary installation.

Private temporary storage is cleaned on success, failure and catchable interruption.
The complete installer body and its final entry-point guard must arrive before
installation can begin. Downloading and inspecting the script is preferable when
you want to review code before execution. No shell program can clean up after
SIGKILL or power loss; leftover private temporary files can be removed manually.

Archive checksums detect corruption but do **not** independently authenticate a
compromised GitHub account, release or installer. Obtain installer and artifacts
through a trusted source. Credentials are not required for this public repository;
GitHub API rate limits or download errors cause an explicit failure, with manual
installation as the alternative.

## PATH, manual discovery and verification

The installer changes neither PATH nor MANPATH, startup files, Git configuration,
credentials nor audit data. After installing, it reports whether `man git-ez`
can already find the manual. If not, set these in your current shell yourself:

```sh
export PATH="$HOME/.local/bin:$PATH"
git ez --version
MANPATH="$HOME/.local/share/man:" git ez --help
```

On all supported platforms, man derives part of its search path from PATH, so
`man git-ez` works as soon as the bin directory is on PATH. When you set
`$MANPATH` yourself, verify with `man -w git-ez`; if the page is not found,
use the `MANPATH` prefix with a trailing colon, which preserves system
defaults, or persist it: `~/.manpath` with man-db, or a shell startup file
elsewhere. Persist these settings only if desired and if your platform does
not already search those directories.

The manual page is also embedded in the executable, so it stays readable on
every supported platform, no matter the installation prefix or man search
path configuration:

```sh
git ez man | man -l -
```

`git-ez --help` and `git-ez COMMAND --help` work with the binary alone; conventional
`git ez --help` uses the installed manual. The installer verifies the executable
through its direct destination path even if that directory is not on PATH.

## Shell completion

The binary prints shell scripts for Bash, Fish and Zsh. Once loaded, they complete
Git-Ez commands and options for both `git ez` and `git-ez`. The scripts use the
shell's existing Git completion when invoked as `git ez`. With
`git -C /path/to/worktree ez audit`, type the first few characters of an
execution ID and press Tab to complete it from that worktree. This requires
the shell's Git completion to pass the directory to Git-Ez. For example,
Zsh's native Git completion supports a single `-C`. If your Git completion
does not handle `-C`, change into the worktree first.
Regenerate and reload saved completion scripts after upgrading.

For Bash, load the Git project's `git-completion.bash` first, then load the
Git-Ez script. Replace the first path with the location used by your Git
installation. Using a file also works with macOS Bash 3.2.

```bash
source /path/to/git-completion.bash
git ez completion bash > "$HOME/.git-ez-completion.bash"
source "$HOME/.git-ez-completion.bash"
```

For Fish 4.0.2 or newer, load the script in the current session. Older Fish
versions can lose quoting when delegating completion from `git ez` to `git-ez`.

```fish
git ez completion fish | source
```

For future sessions, save the script as `git-ez.fish` in your Fish completion
directory:

```fish
mkdir -p $__fish_config_dir/completions
git ez completion fish > $__fish_config_dir/completions/git-ez.fish
```

For Zsh, load the Git-Ez script after `compinit`:

```zsh
autoload -Uz compinit
compinit
source <(git ez completion zsh)
```

For Bash or Zsh, add the relevant `source` line to your shell startup file to
load it in future sessions. Git-Ez completes command names and options. For example, try
`git ez audit sh<Tab>` or `git ez merge --ass<Tab>`. It leaves the shell command
passed to `--check` alone and resumes suggesting Git-Ez options after it.

## Upgrades, downgrades and existing files

Run the same installer again for the latest selected release. Use `--version` for
an exact upgrade or downgrade. Configuration and journals remain in their existing
Git/user locations. There is no in-program self-update command.

Downloads, checksum checking, extraction and executable verification finish before
replacement begins. Both files are prepared on their destination filesystems;
the manual is renamed first, then the executable is atomically renamed. These
are separate file replacements, not a multi-file transaction: an exceptional
failure at final binary publication can leave the new manual with the old binary.
An existing running process can continue using its old executable; wait for active
integrations to finish before changing versions.

The installer refuses a symlink, directory, non-executable or unidentifiable file
at `PREFIX/bin/git-ez`. A regular executable is recognized only by a successful
`--version` response starting with `git-ez `; this convention is a heuristic, not
proof of provenance. It does not identify implementation languages or migrate
installations. Inspect unexpected destinations yourself and use manual installation.
There is no force-overwrite option. Manual-page symlinks/directories are also
refused. Other installations earlier on PATH are not managed by this script.

## Offline installation

Download the matching `git-ez_${TAG}_${OS}_${ARCH}.tar.gz` and `SHA256SUMS` from
the same release. Targets are `linux_amd64`, `linux_arm64`, `darwin_amd64`,
`darwin_arm64`, `freebsd_amd64`, `freebsd_arm64`. Transfer both to the offline host.
Authenticate the checksums through a trusted channel, then compare the full
SHA-256 digest and exact filename (stop if missing, duplicated or different):

```sh
archive=git-ez_v0.1.0_linux_amd64.tar.gz # substitute a published version/target
sha256sum "$archive"                  # Linux
# shasum -a 256 "$archive"             # macOS
# sha256 -q "$archive"                # FreeBSD
grep -F "  $archive" SHA256SUMS
```

Inspect/extract the verified official archive into an empty directory, then run
its installer. Examples below use a future stable version for illustration:

```sh
tar -tzf "$archive"
mkdir unpacked
tar -xzf "$archive" -C unpacked
cd unpacked/git-ez_v0.1.0_linux_amd64
./install.sh
./install.sh --prefix /chosen/prefix
sudo ./install.sh --prefix /usr/local
./install.sh --help
```

Only run the desired installation command. Both the script and executable already
have executable permissions. The script works from another current directory,
requires no network or language runtime, checks Git 2.38+, target OS/CPU, executable
version and binary/manual hashes before touching an existing installation. These
internal consistency hashes do not independently authenticate the archive.
No privileges are elevated automatically. The same script performs upgrades,
downgrades and repeated installations. `PREFIX/bin/git-ez` and
`PREFIX/share/man/man1/git-ez.1` are the only installed files.

## Native packages (when published)

Choose a package matching your architecture from the **same GitHub Release** and
verify its entry in `SHA256SUMS`. Illustrative stable-version commands:

```sh
sudo apt install ./git-ez_0.1.0_amd64.deb
sudo dnf install ./git-ez-0.1.0-1.x86_64.rpm
sudo pkg add ./git-ez-0.1.0-freebsd15-amd64.pkg
```

DEB supports amd64/arm64; RPM supports x86_64/aarch64. Linux packages install
under `/usr`; FreeBSD packages under `/usr/local`. Package managers own the files;
they do not execute the standalone installers. Git >=2.38 is declared for DEB/RPM.
FreeBSD pkg records a native Git package dependency but cannot express the same
minimum range in its manifest: install Git 2.38+ yourself; git-ez also checks it at
runtime. Dependencies must already be available for fully offline package installs.
Do not disable dependency or ABI checks.

FreeBSD package preparation targets ABI majors **14 and 15**, on both architectures.
Select the major matching your running system: a package for major 15 is not a
package for 14. The current package qualification floors are 14.4 and 15.1; earlier minors are
not certified, and CURRENT packages are not provided. Publication requires all four
native package jobs to pass. The six
tarballs remain OS/CPU assets; additional pkg ABIs require separate qualification.

Installing a downloaded package does **not** configure an APT, RPM or pkg update
repository. Download a new package for each update; use the manager's documented
local-package downgrade operation when reverting. Uninstall with:

```sh
sudo apt remove git-ez
sudo dnf remove git-ez
sudo pkg delete git-ez
```

## Homebrew (tap setup/publication pending)

After the maintainer has published the stable formula to `nico97118/homebrew-tap`:

```sh
brew install nico97118/tap/git-ez
brew update
brew upgrade git-ez
brew uninstall git-ez
```

The formula installs official precompiled binaries and the manual for macOS Intel,
Apple Silicon and Linux amd64/arm64. No Go compilation or standalone installer is
used. It depends on Homebrew Git; the runtime retains the minimum Git check.
The `git-ez` formula accepts **stable releases only**. Alpha, beta and RC releases
use archives or native packages; there is no preview formula to displace a stable
installation. Homebrew manages upgrades via the tap and formula history. For an
explicit downgrade, prefer a versioned archive/native package in a separate prefix.

## Source and reproducible rebuilding

The matching `git-ez_VERSION_source.tar.gz` is a separate complete corresponding-source
asset in the **same GitHub Release**, as described by `source.txt` and `build.json`.
Verify its digest against authenticated release checksums. GitHub's automatically
generated source archives are not substitutes: the complete archive contains
vendored modules, inventories and exact Go runtime sources.

To rebuild offline, transfer that source archive and its recorded exact Go SDK.
From `git-ez-source/`, run this as one shell command line, substituting the recorded
version:

```sh
CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go build -mod=vendor -buildvcs=false -trimpath -ldflags "-s -w -buildid= -X main.version=VERSION" -o git-ez ./cmd/git-ez
```

A plain `go build ./cmd/git-ez` uses the version declared in
`cmd/git-ez/release-version.json`. In a Git checkout, an untagged commit adds
`+dev.<commit>` and local modifications add `.dirty` to that suffix. The
explicit linker version in the command above takes precedence.

Production binaries omit linker symbols/DWARF. Rebuild without `-s -w` for debugging;
use `-gcflags=all="-N -l"` when needed. Such a debugging binary intentionally differs
from the production binary. See [release engineering](maintainers/release-engineering.md).

## Uninstallation of standalone installations

From any new-format archive (including a subsequently downloaded one):

```sh
./uninstall.sh
./uninstall.sh --prefix /chosen/prefix
sudo ./uninstall.sh --prefix /usr/local
./uninstall.sh --help
```

Choose the matching prefix. The script needs no network and is idempotent. It
checks both destinations before removing either, identifies an executable by its
`git-ez ` version response and a manual by its `GIT-EZ` title, refuses symlinks and
ambiguous destinations, and never recursively removes shared directories. This
identification is a convention, not proof of provenance. Configuration, credentials
and audits are preserved. Use the native package manager/Homebrew to remove files
owned by those managers.

If the original archive is gone, download and verify any new-format archive and
use its `uninstall.sh`; no matching executable version is required. Alternatively,
download `scripts/packaging/uninstall.sh` from a trusted tagged source, inspect it,
and run `sh uninstall.sh --prefix PREFIX`. Remove any PATH/MANPATH settings you
added yourself only if you no longer need them.

### Removal after online installation, with no retained files

The remote installer installs the same two files as the offline installer. It
leaves no archive or installer behind; no package database or removal command is
added. After the new format is published, download the standalone uninstaller
from the trusted project source, then run it (no executable-bit change needed):

```sh
(
  set -e
  uninstall_script=$(mktemp)
  trap 'rm -f "$uninstall_script"' 0
  curl -fsSL --proto '=https' -o "$uninstall_script" https://raw.githubusercontent.com/nico97118/git-ez/main/scripts/packaging/uninstall.sh
  sh "$uninstall_script" --prefix "$HOME/.local"
)
```

For a custom installation, substitute its prefix. For `/usr/local`, run the final
`sh` command with `sudo`; privilege escalation is never automatic. You may inspect
the downloaded script before that command, or pin the URL to a trusted new-format
release tag instead of `main`. A failed download stops before removal. No shell
configuration, Git settings, credentials or audits are deleted. This procedure
needs only the small script, not the original release archive or a language SDK.
