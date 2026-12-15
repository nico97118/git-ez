# CI organization

GitHub Actions owns hosted orchestration. Go discovers and runs tests using its
normal package parallelism. There is no package inventory, test selector or
standard/extended profile to maintain.

## Workflow triggers

| Event | Checks and follow-up |
|---|---|
| PR into `main` | **CI** checks the merge SHA. **Pull request title** checks Conventional Commits and validates curated notes on the repository's Release Please branch. |
| PR edit | The title check runs again. Superseded title and CI runs are cancelled independently per PR. |
| Push to `main` | **Main CI** validates workflows, builds Linux amd64 and runs the CLI version check. **Release Please** independently refreshes the version PR when enabled and the previous version is published. |
| Release Please merge | With staging enabled, the smoke job identifies the bot PR for the exact push SHA. Only a match calls **Release engineering** inside **Main CI**. |
| Manual CI | Full PR coverage at the selected SHA. |
| Manual Promote release | Select the next channel on `main` to create or update the reviewed [promotion PR](release-engineering.md#promoting-a-release). Qualification starts after merge. |
| Manual Release engineering | Qualify a full SHA, or request staging from `main` with the same eligibility checks as automatic staging. |
| Published release or prerelease | **Release Please** checks the current manifest on `main` and refreshes the next PR if there are releasable changes. Manual publication uses the published event. Automated publication calls the same workflow directly. |
| Stable publication | Optional Homebrew preparation after automated publication, or manual dispatch for an already published stable tag. |

Ordinary pushes can show a skipped release job inside Main CI. They create
no separate Release engineering run. Look in Main CI for automatic packaging
logs, approvals and artifacts. Manual release runs remain under Release engineering.

## Documentation-only pull requests

The quality job always checks documentation links, Pages resources, JavaScript
syntax and terminal playback, including mixed code and documentation changes.
PRs limited to recognized prose or changes to listed website files (including
the terminal player) skip the remaining expensive checks. The required quality
check still reports the result, and the native, dependency and compilation jobs
keep their existing names so GitHub can record them as skipped.

Go sources, toolchain files, scripts, workflows, the installed manual, audit
fixtures and unrecognized paths select full CI. Deleting a packaged document or
a website entry file also selects full CI. Documentation classification uses the PR's
three-dot diff with rename detection disabled. It runs the classifier from the
PR base commit, so a change to the classifier is itself reviewed with full CI.
If classification is unavailable, CI uses the full path. Manual dispatch,
release qualification and Main CI keep their existing coverage.

## Jobs and meaningful steps

| Job | Checks |
|---|---|
| Code quality and workflow syntax | Documentation and website checks, formatting, module tidy, pinned actionlint, shell/Python syntax |
| Dependency integrity and vulnerabilities | Module verification and pinned govulncheck |
| Native Linux/macOS matrix | Git/toolchain verification, native vet, one complete verbose Go test invocation, one complete verbose race invocation, native CLI build, four focused CLI scenarios and native installer/manual qualification |
| Compatibility Linux amd64 / Git 2.38.0 | Official source archive with pinned SHA-256, isolated installation and exact executable verification, native vet, complete normal/race Go suites and the same installed CLI/installer checks |
| Native FreeBSD amd64 VM | Same native checks, grouped inside a single VM invocation as a non-root user with copyback disabled |
| Six production compilation targets | One `scripts/build.py` invocation logs each target and stops on the first failure |

Repository-wide formatting and module checks run once. Native vet stays on every
platform that runs native tests because production source selection differs by OS.
PRs run natively on Linux amd64/arm64 and the FreeBSD amd64 VM. Both macOS
architectures are compile-checked with all six production targets on PRs.
Release engineering enables native Apple silicon checks via `include_macos_arm`.
SHA pins, read-only permissions and failure diagnostics are retained.
The Linux and macOS jobs, including Git 2.38, share the same named steps
through a YAML anchor. Only `git-minimum` installs and verifies the isolated Git.

The minimum-Git job adds one Linux amd64 runner with a 40-minute budget, without
expanding the native platform matrix. It is part of the reusable workflow required
by release qualification. See [Git compatibility](qualification.md#git-compatibility-regression-checks).

Each native platform and the minimum-Git job runs:

```sh
CGO_ENABLED=0 go test -v -timeout 15m ./...
CGO_ENABLED=1 go test -race -v -timeout 20m ./...
```

These include deterministic providers, Git/engine, audit/journal, process/safety,
CLI/configuration and installer fixtures. New packages and tests are automatically
discovered by Go, including applicable platform-specific files. Verbose output
shows individual tests/subtests and package durations; Actions shows step durations
and failures. Independent race/CLI steps can execute after a failed normal suite
without concealing that failure. No extra runners compensate for serialized tests.

The native binary installer test is intentionally opt-in and also runs separately
with `GIT_EZ_INSTALL_TEST_BINARY` pointing to the freshly built installer-version
binary. The four focused scripts remain individually named steps:
`check-interactive.py`, `check-audit.py`, `check-signal.py` and `check-paths.py`.
Available CLI JSON diagnostics are retained on failure for seven days. FreeBSD
keeps grouped logs and disabled copyback. FreeBSD arm64 qualification remains
available locally; only its unsupported race detector is explicitly skipped.

## Test budgets

The native job budget is 35 minutes and the VM budget is 40 minutes.
Normal tests have a 15-minute timeout and race tests have a 20-minute timeout.

## Local checks and focused debugging

`sh scripts/ci.sh` runs static checks, native vet, complete normal/race suites and
all installed CLI/native installer checks. `sh scripts/ci.sh --native` omits only
repository-wide static checks for the VM. It groups logs, continues independent
checks and returns the first failing command status. It never schedules individual
Go packages. Actionlint, govulncheck and cross-builds remain separate commands.

Use ordinary Go package commands to investigate a failure, for example:

```sh
CGO_ENABLED=0 go test -v ./internal/agent ./internal/resolver
CGO_ENABLED=0 go test -v ./internal/git ./internal/engine ./internal/conflictstate
CGO_ENABLED=0 go test -v ./internal/audit ./internal/journal
CGO_ENABLED=0 go test -v ./internal/process ./internal/locking ./internal/application
CGO_ENABLED=0 go test -v ./scripts
```

These are optional debugging selections, not a CI partition. Use `-run` for one
regression and `-count=1` to intentionally bypass valid Go test result caching.
Reproduce native failures with the corresponding OS/CPU, Git and SDK. Containers
need an init/subreaper for descendant cleanup tests, and native manual qualification
requires `man` plus its formatter. Missing prerequisites must fail qualification.
See [CONTRIBUTING](../../CONTRIBUTING.md). No tracked development hooks are added.

## Release gates and hosted validation

A PR from this repository's `release-please--branches--main` branch gets
lightweight checks only when the merge changes exactly `CHANGELOG.md` and
`cmd/git-ez/release-version.json` as regular files. CI checks the proposal
and documentation. Other branches and forks changing the manifest get full CI.

Manual CI dispatch runs the same native checks as full PR CI. Release engineering
calls this reusable workflow with the exact packaged commit and
`include_macos_arm: true`, with the shared Go cache disabled. Native archive
installation on Apple silicon remains a separate release-only check. The Intel
archive remains in the verified distribution inventory, with build and static
checks. The packaging build owns the
six production compilations on release runs. Packaging and native
qualification must succeed before drafting. See [release engineering](release-engineering.md)
for eligibility, approval and recovery.

Start with the existing timeout budgets. Compare runner queue time and individual
step durations across hosted runs before changing them. For a runner interruption,
rerun the failed jobs on the same SHA. Test failures remain visible in the native
logs and diagnostics.
