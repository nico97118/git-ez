# CI organization

GitHub Actions owns hosted orchestration. Go discovers and runs tests using its
normal package parallelism. There is no package inventory, test selector or
standard/extended profile to maintain.

## Workflow triggers

- **CI** runs on PRs into `main` and on manual dispatch. New revisions cancel
  only superseded runs of the same PR.
- **Main CI** runs on pushes to `main`. It validates Actions workflows, compiles
  Linux amd64 and runs a version smoke check against the landed SHA.
- **Release engineering** qualifies the exact eligible release merge after
  successful Main CI, or a full SHA selected for manual qualification.
  Release qualification uses the reusable CI workflow and includes Intel macOS.

## Jobs and meaningful steps

| Job | Checks |
|---|---|
| Code quality and workflow syntax | Formatting, module tidy, pinned actionlint, shell/Python syntax |
| Dependency integrity and vulnerabilities | Module verification and pinned govulncheck |
| Native Linux/macOS matrix | Git/toolchain verification, native vet, one complete verbose Go test invocation, one complete verbose race invocation, native CLI build, four focused CLI scenarios and native installer/manual qualification |
| Compatibility Linux amd64 / Git 2.38.0 | Official source archive with pinned SHA-256, isolated installation and exact executable verification, native vet, complete normal/race Go suites and the same installed CLI/installer checks |
| Native FreeBSD amd64 VM | Same native checks, grouped inside a single VM invocation as a non-root user with copyback disabled |
| Six production compilation targets | Six named steps using the shared production build policy in `scripts/build.py` |

Repository-wide formatting and module checks run once. Native vet stays on every
platform because production source selection differs by OS. Native runners remain
Linux amd64/arm64, macOS arm64 and the FreeBSD 15.1 amd64 VM for ordinary
PRs. Release engineering additionally enables macOS 26 Intel through the
reusable workflow input `include_macos_intel`. All six production compilations,
including `darwin/amd64`, remain mandatory on PRs. SHA pins, read-only
permissions and failure diagnostics are retained. Matrices use `fail-fast: false`.

The minimum-Git job adds one Linux amd64 runner with a 40-minute budget, without
expanding the native platform matrix. It is part of the reusable workflow required
by release qualification. See [Git compatibility](git-compatibility.md).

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

## Why the selector and profiles were removed

The former standard normal profile saved only three pure tests on each secondary
platform, while its six family steps prevented Go from running agent and engine
packages concurrently. Focused race selection saved some fixture work but required
an inventory, exemption policy, profile inputs and dedicated regression tests.
The maintenance cost and lost normal-test parallelism outweighed those savings.

All native environments now use complete normal/race suites. This restores broad
qualification and conventional Go discovery without custom coverage accounting.
The CI simplification itself did not change production or Go test sources.
No measured hosted speedup is claimed:
compare actual hosted timings after this simplification, especially Intel macOS
and the VM. Existing 35-minute native, 50-minute Intel and 40-minute VM budgets stay.
Intel normal tests have a 20-minute per-package deadline after a hosted run
exhausted 15 minutes while its race suite passed in 888.552 seconds. Other
normal tests retain 15 minutes; race tests retain 20 minutes.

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
See [CONTRIBUTING](../CONTRIBUTING.md). No tracked development hooks are added.

## Release gates and hosted validation

Manual CI dispatch runs the same native checks as PR CI. Release engineering
calls this reusable workflow with the exact packaged commit and
`include_macos_intel: true`, with the shared Go cache disabled. macOS archive
installation remains a separate release-only check. The packaging build owns the
six production compilations on release runs. Packaging and native
qualification must succeed before drafting. See [release engineering](release-engineering.md)
for eligibility, approval and recovery.

Start with the existing timeout budgets. Compare runner queue time and individual
step durations across hosted runs before changing them. For a runner interruption,
rerun the failed jobs on the same SHA. Test failures remain visible in the native
logs and diagnostics.
