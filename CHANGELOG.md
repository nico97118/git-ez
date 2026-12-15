# Changelog

Release Please generates new entries from Conventional Commits.

## [Development notes through 2026-12-14](https://github.com/nico97118/git-ez/compare/v0.2.0-alpha.1...013d52be03ca6caf4c342ab58a8a6cc75272a51e)

These notes cover work after v0.2.0-alpha.1 up to the switch to generated
entries. They preserve the original editorial descriptions.

### Added

- Promote a published alpha, beta or release candidate through a reviewed release PR without manually creating an empty commit.
- List worktree audits as versioned JSON with full execution IDs, conflict counts and journal availability using `git ez audit list --format=json`.
- Explore conflicts from the audit selector with `c` or open `audit conflicts --ui=rich` directly.
- Read assisted conflicts, selected diffs and tool timelines with `audit conflicts [number-or-id]` in text or JSON.
- Link tool activity to individual reviews and reuse repeated messages in local session logs.
- Review optional per-file model strategies, reasons, confidence and risks.
- Compare verified index entries with committed blobs and warn near audit export limits.
- Inspect the original conflict and selected changes together in assisted audits.
- Resolve conflicts from `git ez revert COMMIT` and resume a manually resolved
  revert with `git ez revert --continue`.
- Review and stage conflict resolutions from `git ez stash pop` while keeping
  the stash entry available for inspection.
- Use `merge --record-conflict` to keep the raw conflicted merge and its
  resolution in separate commits for review. Both commits are signed when Git
  signs the native merge.

### Changed

- Require the stable release to match its release candidate except for the version manifest and changelog.
- Require `cmd/git-ez/release-version.json` for release staging and recovery.
- Read individual conflicts directly from audit archives without extracting them.
- Archive finalized assisted runs as `report.json` and `evidence.audit`. The local `audit_path` points to the verified archive when published.
- Consolidate completed conflict stops into shared JSONL logs and store diffs in `conflicts/`.
- Require the `jsonl-v1` layout for detailed audits in directories and archives. Earlier manifests without this layout are unsupported.
- Place the run ID before the audit command, e.g. `git ez audit <id> show`. All local audit commands accept unique ID prefixes of at least eight characters.
- Reduce audit storage after each conflict stop by keeping verified diffs in place of full proposal copies when safe.
- Distinguish human edits from the model assessment of the preceding proposal.
- Tailor model analysis and resolution instructions to the Git operation in
  progress, including the meaning of each conflict side.
- Warn when model confidence is below the automatic acceptance threshold.
  Interactive review still allows explicit approval. With `--assume-yes`,
  low-confidence proposals are blocked.
- Show the user check command and result in interactive review, including in
  quiet mode. State when no check was requested.
- Allow explicit approval after a failed user check in interactive review.
  Show a warning and the failure diagnostics before approval.
- Show a short check failure excerpt and open retained output with `l` in review.
- Focus the full diff in rich review. Tab preselects acceptance, or revision
  after a check or confidence warning. Add direct shortcuts for review actions.
- Show a compact review update with the edited file, revision and fresh check result.
- Summarize Git completion and final check status together, with one audit
  command. Show timings and token totals in verbose mode.
- Show the model name and its reported confidence on one line in proposal review.
- Put check results and failure excerpts first in plain review, with a compact
  action prompt when returning from the pager.
- Keep analysis, proposal and check progress concise. Show per-phase model
  details and completed model tool actions in verbose mode.
- Use the same focus and heading styles in rich forms and proposal review.
  Adapt the accent to the terminal background and keep focus visible with `NO_COLOR`.

### Fixed

- Start new prerelease series at `alpha.1` so the first build can be packaged and promoted.
- Retain the original resolution error when saving failed proposal evidence also fails.
- Report successful standalone resolution consistently without an unknown failure in the audit.
- Keep the final check marked as not reached when review stops after a proposal check.
- Reject unresolved short conflict markers in supporting files using their Git attributes.
- Include deletions of previously clean tracked files in automatically accepted resolutions.
- Preserve trailing whitespace when locating worktrees and relative CA bundles.
- Preserve the cursor column during line feeds in website terminal recordings.

- Keep short excerpts from both output streams when the final check fails.
- Ignore branches and tags named `AUTO_MERGE` when detecting a native
  resolution reused by Git rerere.
- Require native conflict evidence when resuming with `--record-conflict`.
  Preserve large merge messages and identify the native merge commit if
  recording the conflict and resolution fails.
- Preserve unstaged changes and untracked files allowed by Git when recording
  a merge conflict and its resolution.
- Let low-confidence model proposals reach interactive review through the
  Genkit adapter. The engine still enforces the threshold for automatic acceptance.

## [0.2.0-alpha.1] - 2026-12-11

### Security

- Build release binaries with Go 1.27.5 to include its standard-library security fixes.

### Fixed

- Preserve editor cleanup errors when saving the proposal audit also fails.
- Report proposal diff and conflict view errors and return to the review menu
  when it is safe to continue.

### Added

- Select a saved audit from an interactive terminal list and open its report
  in Git’s pager. Press `q` to leave the selector.

- In rich review, press `c` on a conflicted file to compare each side with
  the Git conflict base in your pager.

- Show the replay step, commit subject, and proposal revision when reviewing
  a rebase conflict.

- In rich review, press `e` to edit the selected file in Git’s editor. Saving
  a change updates the proposed diff and reruns the configured checks.

- Use `--ui=rich` for enhanced conflict review prompts on compatible terminals or
  `--ui=plain` for text prompts, including when continuing an operation.

- Stop assistance when the model reports that it needs a human decision,
  including with `--assume-yes`.
- Answer blocking questions during interactive resolution and keep those
  decisions as user instructions when revising the same conflict proposal.
- Use the same arbitration prompt when preliminary analysis needs a human
  decision, even if it cannot propose a strategy yet.

### Changed

- Use `git ez audit show` for execution summaries and `git ez audit inspect`
  for detailed assistance journals. The audit selector opens the summary with
  Enter and the journal with `i`. `git ez audit list` prints the execution table.
- Replace `git ez audit show --verbose` with `git ez audit inspect`.

- Return to the same selected audit after closing the report pager.

- Show the model summary and its self-reported confidence in plain review.

- In plain review, list the proposed files and line counts. Open the complete
  diff or the context for all conflicts on demand.

- Use Git’s color settings for captured proposal diffs, including when a pager is active.

- Show the model-reported confidence as a percentage in the rich review action menu.

- In rich review, highlight the selected action and failed checks, and keep
  arbitration options next to their consequences. Show line additions in green
  and deletions in red in the proposal summary.

- In rich review, focus the proposal actions first. Tab switches between the
  actions and the file list. Closing the diff pager returns to the same file.

- Leave the working tree and index in their current state when assistance stops
  or fails, including partial edits and any entries Git has already staged.
  Interactive revisions still restart from the original tracked conflict state.
  The audit reports a staging failure if checks fail after Git writes the index.

### Fixed

- Restore the terminal and exit when rich conflict review is interrupted by SIGINT.

- Tell the model which arbitration kinds are accepted so a blocking question
  can reach the user during analysis or resolution.
- Honor a human arbitration request after the resolver exhausts its tool budget.
- Retain the arbitration diagnostic if the user interrupts the same attempt.

### Removed

- Remove the option to delegate a blocking analysis question to the model.

## [0.1.0-alpha.4] - 2026-12-07

### Added

- Show the cumulative model token usage in the interactive spinner on a TTY,
  and announce the total tokens used (input and output) in the final summary
  of each assisted operation, so the context cost of a resolution is visible
  at a glance.
- Read the manual page from any installation with `git ez man`, which prints
  the embedded page in roff format. View it with `git ez man | man -l -` when
  the man search path does not cover the installation prefix.
- Recover from providers that reject a model request as longer than their
  context: git-ez compresses the conversation natively and resends it from the
  last completed turn, up to two times. When recovery is exhausted, the error
  reports the last reported input size and the `ez.modelContextTokens` value
  to lower, and the in-progress merge, rebase, or cherry-pick remains in place
  to resume.
- Announce context compression in the terminal when the conversation is
  summarized to fit the model context, so the action is visible in default
  interactive mode, not only in the audit log.
- Recognize more provider wordings for context-length rejections, including
  TGI, LiteLLM, Bedrock, DeepInfra, Novita, Z.ai, Tencent and gateway
  payload-size 413 errors, and never classify throttle or output-cap
  messages, so requests these providers reject as too long are compressed
  and resent instead of failing opaquely.
- Treat a provider rejection returned with an empty error body as a
  context-length rejection for HTTP 400 and 413, so gateways that drop the
  body of an oversized request still trigger the bounded compression and
  resend.

### Changed

- Raise the default `ez.modelContextTokens` from 32768 to 65536 so
  large-context models are not compressed earlier than necessary. The setting
  stays optional; set it explicitly for smaller models, and context-length
  recovery still corrects a too-high declaration.
- Add fullscreen projection to the conference presentation and keep speaker
  notes out of the audience view.
- Jump to any slide from the presentation selector, grouped by part.
- The installer reports whether `man git-ez` can already find the manual and
  shows the `MANPATH` hint only when the man search path does not cover the
  installed manual.

### Fixed

- Keep slide numbers continuous across parts in the presentation selector.

## [0.1.0-alpha.3] - 2026-12-05

### Added

- Add a bilingual project website with terminal demos and a standalone
  42-slide conference presentation.

- Complete Git-Ez commands and options in Bash and Zsh with scripts generated
  by `git ez completion`.
- Generate Git-Ez completion for Fish 4.0.2 or newer with `git ez completion fish`.

- Highlight interactive review, proposed diffs, validation, audit reports,
  provider probe and help in capable terminals. Set `NO_COLOR` for plain text.

- Export a finalized audit as a compressed `.audit` file and inspect it
  outside the original repository.

- Query a final JSON report at `ez/audits/<id>/report.json` for each integration,
  including native successes. Use `--run-id-file` to identify the exact report
  in CI.

- In interactive mode, review a conflict analysis and optionally give guidance
  before generating the first resolution proposal for each conflict set.

- Resolve and stage existing conflicts with `git ez resolve`, then review the
  staged changes and continue the operation with native Git.

- Record automatic conflict resolutions and the model used in a commit trailer.
  Set `ez.commitTrailer=false` to disable it.

### Changed

- Keep audit events, repeated analysis attempts and tool evidence in shared
  files. Command output is retained in up to two files per agent session, with
  byte ranges in the event log for scripts and exported audits.

- Pass validation as one shell command, for example `--check 'go test ./...'`.
  Git-Ez runs it with `/bin/sh -c` and accepts Git-Ez options after it.

- Review assisted conflict resolutions by default. Scripts that apply eligible
  proposals automatically must pass `--assume-yes` (`-y`). The former
  `--interactive` option has been removed.

- Separate the proposed diff, model summary, and validation in interactive
  reviews with whitespace and styled headings.

- During assisted resolution, show the model and phase, display request waits on a
  temporary terminal line, and keep a transcript of completed tool actions.

- Report Git completion and final validation separately, and show a command
  to open the exact published audit.

- Use consistent interactive menus and explain unavailable acceptance next to
  the available actions.

- Align audit list columns in the terminal while keeping full audit IDs.

- Include native execution reports in the current worktree’s audit list.

- Keep detailed audits under `ez/audits` in the worktree’s Git directory.

- Open the latest report for the current worktree with `git ez audit` or
  `git ez audit show`. Use `--repo` to select another worktree.

- Show the current rebase commit in guided conflict analysis and present context,
  strategy, uncertainty, and actions in separate terminal blocks.

- Source builds report the declared release version and identify untagged or modified Git checkouts in `--version`.
- Use `nico97118/git-ez` for GitHub releases and installation.
- Run native macOS release qualification on Apple silicon. Intel Mac archives
  remain available with build and static archive verification.

### Fixed

- Keep interactive prompts on separate lines when terminal input or output
  is redirected.

- Validate local check settings before native continuation and allow standalone checks without a valid model configuration.
- Preserve clean submodule entries already integrated by Git while resolving unrelated conflicts.
- Run a requested final check when native rebase continuation completes after an interactive stop.
- Stop interactive review when a validation command changes the proposal it checked.
- Include edits hidden by index hints in assisted proposals and show proposed contents for files omitted by the Git diff.
- Preserve unrelated symbolic links already integrated by Git during assisted resolution.
- Stop with a clear error when a model provider returns more than 16 MiB of response data.
- Allow interactive conflict resolution when the repository contains unrelated, clean submodules.
- Verify automatically staged resolutions before continuing Git, including executable modes and deletions.
- Keep prerelease Debian and RPM filenames consistent with their checksums after
  upload to GitHub Releases.
- Reject unresolved conflict markers when a file uses a shorter Git conflict marker width.

## [0.1.0-alpha.2] - 2026-11-30

This prerelease adds native Debian, RPM and FreeBSD packages to the existing
binary archives and Complete Corresponding Source. Download native packages
from the GitHub release. Homebrew distribution starts with a stable release.

### Added

- Standalone offline installers and uninstallers in all six binary archives.
- Release preparation for Debian, RPM and FreeBSD 14/15 packages using the same
  precompiled binaries, with native installation qualification gates.
- Stable-only binary Homebrew formula generation and an opt-in tap update PR workflow.

### Changed

- Run native macOS Intel tests during release qualification, using macOS ARM for
  routine CI while retaining all six production compilation targets.
- The online installer delegates installation to the downloaded archive installer.
- Structured release metadata uses lowercase names: `source.txt`, `build.json`,
  `dependencies.json`, `sbom.cdx.json`, `provenance.json`, `source-manifest.json`.
  The new installer cannot install the old v0.1.0-alpha.1 archive format;
  `--version` is supported starting with the first release adopting the new format.

### Fixed

- Resolve macOS installation-prefix aliases only when the corresponding system
  symlink actually exists and points to the expected private directory.
- Refuse replacement or removal of unrelated manuals whose title merely starts
  with `GIT-EZ`.
- Manual release qualification defaults to the selected workflow branch rather
  than silently packaging `main`.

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

[0.2.0-alpha.1]: https://github.com/nico97118/git-ez/releases/tag/v0.2.0-alpha.1
[0.1.0-alpha.4]: https://github.com/nico97118/git-ez/releases/tag/v0.1.0-alpha.4
[0.1.0-alpha.3]: https://github.com/nico97118/git-ez/releases/tag/v0.1.0-alpha.3
[0.1.0-alpha.2]: https://github.com/nico97118/git-ez/releases/tag/v0.1.0-alpha.2
[0.1.0-alpha.1]: https://github.com/nico97118/git-ez/releases/tag/v0.1.0-alpha.1
