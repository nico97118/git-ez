# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

## [0.1.0-alpha.1] - 2026-11-29

First public prerelease of the standalone Go implementation of git-ez.

### Added

- Native Git merge, rebase and cherry-pick orchestration, including continuation
  and model-assisted proposals for eligible text conflicts.
- Interactive proposal review with acceptance, rejection and revision feedback.
- Proposal verification and optional user-supplied validation commands before
  accepting assisted changes.
- Ollama and OpenAI-compatible providers, including OpenRouter configuration,
  with a compatibility probe.
- Local LLM-focused audit records, offline inspection and execution summaries
  with explicit availability of model usage metrics.
- Checkout locking, managed process cancellation and restoration of rejected
  proposals when process cleanup is confirmed.
- Installation script, manual and binary archives for Linux, macOS and FreeBSD
  on amd64 and arm64; corresponding source, checksums and dependency inventories.

### Requirements and limitations

- Git 2.38 or newer is required.
- This is an experimental alpha. Model-generated resolutions can be incorrect;
  review proposals and use project-specific validation.
- Native qualification and minimum-OS coverage vary by platform. Cross-compilation
  alone does not establish native execution or production readiness.

[Unreleased]: https://github.com/nico97118/git-ez-go/compare/v0.1.0-alpha.1...main
[0.1.0-alpha.1]: https://github.com/nico97118/git-ez-go/releases/tag/v0.1.0-alpha.1
