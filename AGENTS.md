# Working on git-ez

git-ez runs native Git operations and assists with conflicts in the current
worktree. **The resolver proposes edits. The engine decides what may be staged
and whether Git can continue.** A native operation can finish without creating
a model adapter.

Use English for code, documentation, terminal messages and commit subjects.
Project-owned sources are GPL-3.0-only. Retain LICENSE, NOTICE and all
third-party terms.

## Conventional Commits and Release Please

Use Conventional Commits for PR titles and commits landing on `main`.
Release Please reads those commits to propose the next version and generate
`CHANGELOG.md` and the GitHub release notes.

- Write a concise subject describing the user-visible effect, for example
  `fix(audit): preserve spaces in worktree paths`.
- Describe incompatible changes and migration steps in a `BREAKING CHANGE:`
  footer. Preserve that footer and `Release-As:` through squash and rebase merges.
- Leave changelog and release manifest updates to the Release Please PR.

## Repository map

- `cmd/git-ez/` builds the executable. `internal/` contains the Go packages
  and their tests. Start with the [architecture guide](docs/architecture.md)
  for design decisions and the two code paths below for implementation.
- `docs/` contains the user guides, static website and `presentation/`.
  `docs/audit/` holds the [report contracts](docs/audit/execution-summary.md),
  schemas and examples. `docs/maintainers/` covers CI, qualification and releases.
- `install.sh` installs a release and its manual. `scripts/` contains build,
  verification and release tools, including packaging in `scripts/packaging/`.
  `.github/workflows/` orchestrates CI and publication.

## Follow a command through the code

Package names below are relative to `internal/`.

1. [cmd/git-ez/main.go](cmd/git-ez/main.go) sets up signals, version and streams.
   `cli.RunCLI` handles help, version, completion and the embedded
   [manual](internal/manual/git-ez.1) locally. It dispatches other parsed
   requests through `cli.Handler`.
   `options` holds supported Git options and `failure` maps errors to exit codes.
2. [application](internal/application) implements the handler. It routes offline
   audits to `audit`, provider probes to `agent` and Git operations to
   `engine.Engine.Run`. It wires streams, reporting and a lazy resolver factory.
   `config` reads `ez.*` through native Git. Keep effective settings scoped to
   one execution, including when assistance loads them late.
3. [engine](internal/engine/engine.go) owns checkout locking, admission and
   pinning revisions to immutable object IDs. Start in `integration.go` for
   merge, rebase, cherry-pick and revert, `continuation.go` for `--continue`
   and `stash.go` for stash pop. In `manual.go`, `resolve` accepts an already
   unmerged index and returns with the resolution staged. The user resumes Git.
4. [application/execution_report.go](internal/application/execution_report.go)
   finalizes the execution report on controlled exit, including native-only
   runs. `journal` writes checkpoints and schema-4 LLM evidence. `audit`
   archives, verifies and renders evidence offline. Keep proposed, accepted,
   staged and integrated outcomes distinct.

## Follow a conflict through the engine

One engine `session` can encounter several conflict stops during a rebase.
An `admittedStop` holds the Git state to protect across revisions. Each
`proposalAttempt` owns the evidence for one proposed resolution.

- **Admit the stop.** [engine/proposal.go](internal/engine/proposal.go) captures
  the conflict stages and worktree baseline. `conflictstate` tracks Git operation
  metadata. The separate `proposal` package checks candidate files without
  changing the index. The engine repeats checks independently of the resolver.
- **Request edits.** [resolver](internal/resolver) defines the framework-independent
  contracts for analysis, arbitration and proposals. Given a `resolver.Stop`,
  [agent](internal/agent) edits the worktree and returns a `resolver.Decision`.
  Genkit owns iteration, native tool calling, context estimation and
  compression. Use `hooks.go` for Genkit callbacks, `protocol.go` for
  native provider messages and `transport.go` for HTTP. Model calls, summaries
  and recovery share the attempt's request budget.
- **Review and validate.** `engine/review_evidence.go` captures the files and
  diffs for each attempt. `engine/review.go` handles review decisions and
  `engine/validation.go` runs configured checks. If optional diagnostic storage
  fails, warn and preserve the original `validation.Result`.
  `review.Interaction` presents choices and returns user input. The engine
  applies the decision. `terminal` reports progress on stderr, `termstyle`
  handles terminal capabilities and `pager` displays long reports.
- **Stage and verify.** Interactive and automatic approval share `applyApproved` in
  [engine/staging.go](internal/engine/staging.go). Recheck Git state, mandatory
  proposal evidence and file contents before staging. Verify the resulting
  index and operation metadata before the engine continues or publishes a result.

## Preserve these boundaries

- `git` delegates repository semantics to Git 2.38+. `sequence` captures the
  native rebase plan. Preserve the lexical `--git-path` lookup in `git.Client.Path`.
  Canonicalizing the final component can hide a symlink from the no-follow
  metadata reader. Keep `TestDiscoveryLinkedWorktreeAndMetadata` in
  [git/git_test.go](internal/git/git_test.go).
- `locking` coordinates git-ez invocations in one checkout. It cannot prevent
  external Git commands from changing the index. Keep the engine's state
  checks under the lock. `process` manages child processes.
  If cleanup is uncertain, stop assistance before retrying, restoring files
  or staging. Do not claim OS sandboxing.
- Preserve native provider semantics and local-only observability. Do not add a
  custom context estimator, second agent harness, repository instruction loader,
  subagents, new provider or config format, remote telemetry or persistent agent
  recovery. Do not add Windows support or automatic fetch, push, stash, backup
  or worktree creation.
- Prefer the standard library. Dependencies require a concrete purpose and a
  license review. Keep third-party notices and licenses in `third_party/`.

## Verify changes

Normal builds and tests must be autonomous. Follow
[CONTRIBUTING.md](CONTRIBUTING.md) for commands and platform prerequisites.
Run gofmt, `go vet ./...`, `go mod verify`, `CGO_ENABLED=0 go test ./...` and
native `go test -race ./...` where supported. Run `scripts/build.py` for platform,
process or build changes. See [CI](docs/maintainers/ci.md) for workflow coverage.

Test observable behavior in the owning package. Use real temporary Git
repositories (`internal/testutil`), self-process helpers and scripted model
fixtures. Normal tests must never change global Git settings or invoke real
models. Keep private evidence local and optional. Record public acceptance
requirements in [qualification.md](docs/maintainers/qualification.md).
Related primitives alone do not establish coverage.

Real-model testing requires separate, explicit authorization. Do not repeat
Qwen3 8B qualification merely to obtain success. Do not invoke paid services
without explicit approval. Keep native execution, compilation and semantic
quality distinct.

## Documentation and releases

- Keep [usage](docs/usage.md), [configuration](docs/configuration.md) and
  [sample settings](examples/ez.gitconfig) aligned with the CLI. When installation,
  configuration, commands, platform support or website links change, check
  `docs/index.html` and update affected English and French copy. Follow the
  [website preview](CONTRIBUTING.md#website) instructions.
- Use SemVer and `v`-prefixed tags. Follow the [release policy](docs/maintainers/release-policy.md)
  for channels and backports and [release engineering](docs/maintainers/release-engineering.md)
  for approval. Review the comparison link and notes before merging a release.
  Preserve released history and required source and license information in
  GitHub release notes.

Never erase unrelated work. Do not create remotes, push, tag or publish without
explicit maintainer authorization. Stop at the authorized milestone for review.
