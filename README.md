<p align="center">
  <img src="docs/assets/favicon.svg" alt="" width="96" height="72">
</p>

<h1 align="center">git-ez</h1>

<p align="center"><strong>Resolve conflicts. Preserve intent.</strong></p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/configuration.md">Configuration</a> ·
  <a href="#audit-and-trust">Audit and trust</a>
</p>

AI-assisted Git integration, implemented in Go and licensed GPL-3.0-only.
Git performs merges, rebases, cherry-picks, reverts and stash pops. When eligible text conflicts remain,
git-ez asks a configured model to investigate the repository and propose edits.
It independently checks the proposal, optionally runs your validation command,
and records the additional LLM activity in a local audit journal.

Model output can be wrong. Review the proposed changes and run your project's
tests. The [benchmark results](docs/maintainers/qualification.md#openrouter-benchmark)
distinguish tested integrations from cases that require a human decision.

## Install

**Experimental.** The synthetic benchmark does not establish reliability on
production repositories. Stable 0.x releases may introduce incompatible changes between minors.
See the [release policy](docs/maintainers/release-policy.md) and
[GitHub Releases](https://github.com/nico97118/git-ez/releases).

Requires **Git 2.38+** and a [compatible platform](docs/compatibility.md#platforms-and-qualification).
A recent Git is recommended; see the [native rebase signoff limitation](docs/compatibility.md#signoff-and-cryptographic-signatures).
Installation for releases adopting the new standalone archive format
(executable and manual under `~/.local`):

```sh
curl -fsSL https://raw.githubusercontent.com/nico97118/git-ez/main/install.sh | sh
```

If necessary, add `~/.local/bin` to your PATH, then verify:

```sh
git ez --version
```

The installer selects the latest published stable release, or warns before using
a pre-release if no stable release exists. It never changes shell or Git settings.
Python, Go, Node.js and a separate agent-framework runtime are not required.

**Offline alternative:** download the matching OS/architecture archive and
`SHA256SUMS` from [GitHub Releases](https://github.com/nico97118/git-ez/releases).
See [installation, verification, upgrades and removal](docs/installation.md),
including the offline installer and native Debian, RPM and FreeBSD packages.
Look for these package formats in the release assets starting with
`v0.1.0-alpha.2`. To install `v0.1.0-alpha.1`, use its tagged installer.
Homebrew distribution is reserved for stable releases.

## Quick start

Run git-ez in your working tree or a subdirectory. To work elsewhere,
use Git's `-C` option, for example `git -C /path/to/worktree ez merge main`.

Configuration uses native Git settings, including normal local/global precedence.
Configure a provider/model before starting an integration. Example for local Ollama:

```sh
git config ez.provider ollama
git config ez.model qwen3:8b
git config ez.endpoint http://localhost:11434/api/chat
git config ez.modelContextTokens 32768
git config ez.modelMaxOutputTokens 8192
git config ez.requestOptions '{"num_ctx":32768,"reasoning":true}'
git ez probe
```

Use a model capable of the task. Qwen3 8B was useful for interoperability and bug
detection; it did not establish successful semantic resolution. Match Ollama's
actual context capacity to the declared model capacity. Local inference is optional.

An OpenAI-compatible Chat Completions endpoint uses the native compatible protocol:

```sh
git config ez.provider openai
git config ez.model YOUR_MODEL
git config ez.endpoint https://YOUR_SERVER/v1/chat/completions
git config ez.apiKeyEnv MY_MODEL_TOKEN
# Set MY_MODEL_TOKEN privately in your environment; do not put secrets in commits.
git ez probe
```

`probe` displays a readable compatibility report; use `git ez probe --format=json`
for structured output. It invokes the configured model and can incur provider charges. The Responses
API is not supported. Both providers support explicit CA bundles and intentional
transport settings; see the [configuration reference](docs/configuration.md).
The configuration guide also covers [OpenRouter](docs/configuration.md#openrouter).

```sh
git ez merge main --check 'go test ./...'
git ez rebase main --check 'go test ./...'
git ez cherry-pick COMMIT --check 'go test ./...'
git ez revert COMMIT --check 'go test ./...'
git ez stash pop --check 'go test ./...'
git ez resolve --check 'go test ./...'
```

Git-Ez runs `--check` with `/bin/sh -c` on each eligible proposal before
staging, including with `--assume-yes`. A failed test can send the diagnostic
back to the model for another attempt. By default, the model gets up to
three attempts. After the last failure, automatic mode stops with the index
unresolved. In interactive mode you can accept despite the warning, request
changes or stop. Each revision starts from the previous proposal, including
new files. Approval covers the entire resulting proposal.
Stopping leaves the current edits available for inspection with `git status`.

A clean integration or manual continuation without a new
proposal runs no check. To test the completed result, use
`git ez rebase main && make test`. For both checks, use
`git ez rebase main --check 'make test' && make test`.
The external test runs outside the git-ez audit.

Missing validation output causes a warning without changing the check result.
Mandatory proposal evidence and integrity checks still precede staging.

Use `git ez merge <target> --record-conflict` to record a conflicted merge as
two commits. The merge commit contains Git's `AUTO_MERGE` snapshot, including
text conflict markers. Its child contains the complete resolution, including
edits to supporting files. Review it with `git show HEAD`. A clean merge or fast
forward behaves as usual.

Git runs its hooks on the native resolved merge. Git-Ez then creates the
pair without another test, including after explicit approval of a failed
proposal check. An error creating the pair leaves the native merge in place.
If Git signed the native merge, git-ez signs both
new commits using the same Git signing configuration or explicit key.
After a manual resolution, stage the edits and resume with
`git ez merge --continue --record-conflict`. This requires Git's native
`AUTO_MERGE` snapshot and conflict evidence in the index. If that evidence
is missing, use `git merge --continue` to finish the ordinary merge.
The resolution commit uses the tree committed by the native merge. Unstaged
changes and untracked files that Git allows remain in the checkout.

For a conflict from a Git operation you started yourself, use the same
resolution workflow on the current index:

```sh
git rebase main
# Git stops at a conflict.
git ez resolve
git diff --cached
git rebase --continue
```

Review the proposal before staging. If you edit a staged resolution after review,
stage your edits before continuing. Repeat
`git ez resolve` if Git stops at another conflict.

Native Git retains ownership of recovery and continuation:

```sh
# Resolve/stage manually when appropriate, then continue through native Git:
git rebase --continue
# Or let git-ez delegate continuation and handle new eligible stops:
git ez rebase --continue
```

Assistance reports progress and concise results on stderr. Native-only success adds
no git-ez summary. Use `--quiet` to suppress assistance progress and request native quiet mode where
supported, or `--verbose`
for bounded execution metadata. Interactive reviews and failures remain visible.
See [terminal behavior and output conventions](docs/usage.md) for examples.

`git-ez --help` lists the commands. Use `git-ez rebase --help` or
`git-ez audit show --help` for the supported options. Arbitrary Git option
forwarding, automatic fetch/push/stash and automatic worktree creation are not provided.
See [shell completion setup](docs/installation.md#shell-completion) for Bash, Fish and Zsh.

## Audit and trust

```sh
git ez audit
git ez audit list
git ez audit list --format=json
git ez audit conflicts
git ez audit conflicts 1
git ez audit conflicts 1 --format=json
git -C /path/to/worktree ez audit show
git ez audit export --output result.audit
git ez audit show --path result.audit
git ez audit inspect
git ez audit inspect --path /path/to/copied/run
```

Use `git ez audit [run-id] <command> [arguments] [options]`. An ID before
the command selects a run by full ID or unique prefix (at least eight hex
characters). For example, `git ez audit a8f39c21 conflicts 2` opens conflict 2.
Start with `audit conflicts` to find the number of a path at a specific stop.
Use `audit conflicts 1` to see the observed conflict, selected patch,
model assessment, tool activity and Git outcome. The same path can recur in
a rebase. Add `--view diff` or `--view timeline` to focus the output.
After each stop, git-ez replaces eligible proposal copies with verified diffs.
The [shared JSONL logs](docs/audit/execution-summary.md#reading-the-shared-journals)
group sessions, actions and proposals by run. After an assisted run, git-ez
normally leaves `report.json` and a portable `evidence.audit` ZIP. The CLI
reads the logs and per-conflict diffs directly inside that archive.
Check the [storage breakdown and retention rules](docs/audit/execution-summary.md#proposal-storage)
before sharing an audit.

Consultation is offline and needs no provider credentials. Native Git pager
conventions apply. Journals explain model requests, tools, proposals, checks,
review and application status; they do not duplicate native Git command streams.
Each integration saves a compact execution report. On a compatible terminal,
`git ez audit` opens the selector. Press Enter for the execution summary or
`i` for the detailed assistance journal when available. Press `c` to pick a
conflict, then `d` for the diff or `t` for the timeline. Escape returns to
the runs. Open the picker directly with `git ez audit conflicts --ui=rich`. `git ez audit list`
prints the execution table. Use `git ez audit show` for the latest summary
and `git ez audit inspect` for its assistance journal.
Use `--run-id-file` and `git ez audit <id> show --format=json` to identify the
exact invocation in CI. The [version 2 report](docs/audit/execution-summary.md)
and conflict view replace `final_validation` with proposal check counts and
individual results. Use the original executable to read version 1 reports.

**LLM shell commands run with your privileges and are not OS-sandboxed.** Use trusted
repositories and endpoints, inspect proposed changes and validate independently.
Repository contents may be transmitted to the configured endpoint. Git hooks,
filters, editors and validation programs retain their native privileges.
See [security assumptions](SECURITY.md) and [architecture](docs/architecture.md).

## Build and contribute

```sh
go mod download
go mod verify
CGO_ENABLED=0 go build -trimpath -o bin/git-ez ./cmd/git-ez
```

Go 1.27 or newer is required; release engineering pins its exact toolchain separately.
See [development/testing](CONTRIBUTING.md) and [release engineering](docs/maintainers/release-engineering.md).
Six targets are built: Linux, FreeBSD and macOS, each amd64 and arm64.
See [CI coverage](docs/maintainers/ci.md) for the native test matrix and
[qualification](docs/maintainers/qualification.md) for open acceptance requirements.

See the [GPL-3.0-only license](LICENSE) and [third-party notices](NOTICE).
