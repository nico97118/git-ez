# Working on git-ez

Communicate with the maintainer in French. Use English for code, documentation,
terminal messages and commit subjects. Project-owned sources are GPL-3.0-only.
Retain LICENSE, NOTICE and all third-party terms.

Normal builds and tests must be autonomous.

Release Please generates `CHANGELOG.md` from landed Conventional Commits.
Write concise English subjects that explain the effect on users. Describe
incompatible changes and migration steps in a `BREAKING CHANGE:` footer.
Leave changelog and manifest updates to the release PR.

When a change affects installation, configuration, commands, platform support
or documentation links shown on the website, check `docs/index.html` and update
the affected English and French copy. See [website preview](CONTRIBUTING.md#website)
for local checks.

Use Conventional Commits for PR titles and commits that land on `main`
(`type(scope): subject`, with optional scope). Preserve any `BREAKING CHANGE:`
and `Release-As:` footers in the final commit message, including after a squash
or rebase merge. Release Please uses the landed commits to propose the version.

Use SemVer for release versions and prefix release tags with `v`, for example
`v0.1.0` or `v0.1.0-rc.1`. Follow the [release policy](docs/maintainers/release-policy.md) for
channel selection and backports. See [release engineering](docs/maintainers/release-engineering.md)
for release approval.

Review the generated comparison link and notes before merging a release.
Keep released history intact and retain required source and license information
in the GitHub release notes.

Keep native Git orchestration in the engine and Genkit in the agent adapter.
The resolver investigates/proposes edits; the engine owns admission, immutable
revisions, review, validation, staging, continuation and publication. Genkit owns
context estimation/compression and native tool calling. Preserve native provider
semantics, local-only observability, schema-4 LLM-focused audit and Git 2.38 minimum.
No custom context estimator, second harness, repository instructions, subagents,
new provider/config format, remote telemetry, persistent agent recovery or Windows.
No automatic fetch/push/stash/backup/worktree product features.

Use stdlib when sufficient. Dependencies require a concrete purpose and license
review. Preserve process-cleanup uncertainty, checkout lock ownership and mandatory
proposal evidence before staging. Diagnostic storage is optional and must warn on
loss without changing actual check status. Do not claim OS sandboxing.

Run gofmt, go vet ./..., go mod verify, CGO_ENABLED=0 go test ./... and native
race tests where supported. Run scripts/build.py for platform/process changes.
Use real temporary Git repositories, self-process helpers and scripted model
fixtures. Normal tests must not change global Git settings or invoke real models.
Keep private qualification evidence local and optional for normal builds and tests.
Public acceptance requirements belong in docs/maintainers/qualification.md.
Related primitives alone do not establish coverage.
Preserve the approved lexical metadata/no-follow deviation and its regression.

Real-model testing is explicitly opt-in and separately authorized. Do not repeat
Qwen3 8B qualification merely to obtain success. Do not invoke paid services without
explicit approval. Keep native execution, compilation and semantic quality distinct.
Never erase unrelated work. Do not create remotes, push, tag or publish without
explicit maintainer authorization. Stop at the authorized milestone for review.
