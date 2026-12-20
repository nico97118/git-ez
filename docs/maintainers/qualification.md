# Acceptance status

The native Go engine, Genkit protocols/context integration, interactive review,
incremental revisions, validation, locking, process cleanup and schema-4 audit
have deterministic regression coverage. Native arm64 qualification exists for
Linux, macOS and FreeBSD, including installed CLI and pager/cancellation checks.
Six targets compile without CGO. Git 2.38.0 is the supported minimum; qualification
uses actual isolated Git executables, not simulated version output. See
[Git compatibility](../compatibility.md#git-behavior)
for the version floor and native signoff limitation.

## Manual conflict resolution

Deterministic tests start a native rebase, run `git ez resolve` at its conflict
stop and verify that HEAD, the branch and the replayed commit stay in place.
Coverage includes automatic staging, interactive acceptance and quit, and
native continuation after the caller edits the staged result. A loopback
Genkit fixture exercises a detached conflict with no active operation.
Separate engine regressions verify preservation of existing staged and unstaged
edits, audit counters and detection of operation metadata changes before staging.

## Rebase continuation

`TestContinuationRequiresVerifiablePreviousStop` checks a symbolic
`stopped-sha`, a mismatched commit, an invalid step and a `done` prefix
too short to identify an object, even when a ref with that name points to
the expected commit or a different one. A symbolic `REBASE_HEAD` or a
branch of that name in place of the missing marker must also prevent
assistance. Git must retain its exit status and the manual resolution at
the next conflict. No resolver or assistance journal
may start, and native abort must restore the branch.
`TestNativeContinuationOwnershipAndTransfer` covers both rebase backends,
including a valid abbreviated commit in the merge backend's `done` list.

`TestRebaseRejectsRedirectedBranchBeforeFirstStop` changes the destination
branch from a post-checkout hook. `TestRebaseRejectsChangedStopBeforeAssistance`
changes the branch, original commit, base or step between discovery and
admission. `TestNativeContinuationRejectsReplacedReplayPosition` changes
the next step during the handoff from native Git. Each must preserve the
unmerged index without invoking the resolver or advancing a branch.

## Material acceptance requirements still open

* Successful representative semantic resolution with a sufficiently capable
  model, preserving both branches' intent and passing independent checks.
  The [OpenRouter benchmark](#openrouter-benchmark) covers synthetic cases and
  two historical merges from one project. A single run per operation and model
  cannot establish reliability across repositories.
* Real-model long-context/summarization quality when genuinely needed. Native
  framework compression and physical request accounting pass scripted regressions;
  token-anchor metadata is not evidence that a real compression occurred.
* Material replay/continuation fault observations in the partial matrix: malformed
  or ambiguous replay identity, selection/topology races, and recovery under every
  relevant staging or continuation fault. Existing safety tests are extensive; the entire
  historical fault-injection matrix is not claimed closed.

No confirmed material production defect is intentionally left unfixed here.
The optional-validation-output policy is now implemented: lost diagnostics warn,
retain actual status/available previews, and do not relax mandatory proposal evidence.

## Secondary or implementation-specific observations

Remaining combinations of authorship/signing/hooks, editor/empty/autosquash policies,
CLI aliases/messages, Git configuration overrides and diagnostics are individually
identified as partial. These combinations do not all block a release.
Audit format compatibility, manifest/discovery limits and sequence/file-policy
constraints remain bounded.

Do not claim unconditional production readiness. Repository
hosting, deterministic CI and packaging preparation can proceed independently of
the remaining real-model checks. No official release is authorized by these checks.

## Native CI coverage

See [CI organization](ci.md) for the native matrix, installed CLI checks and
minimum Git job. Check the workflow run for the commit being qualified.
Cross-compilation and native execution cover different requirements.

The multi-stop rebase rerere regression disables automatic maintenance in its
temporary repository to avoid contention on `MERGE_RR.lock`. It exercises both
rerere autoupdate overrides. Production Git configuration remains native.

## Git compatibility regression checks

Use actual executables on PATH, with recorded versions and source provenance.
Version-parser/installer fixtures test admission boundaries only; they do not
establish native compatibility. Do not replace system Git or global configuration.

* Run the complete deterministic Go suite on stock Git 2.38.0 and current Git.
* Run relevant engine compatibility/differential scenarios on stock 2.38.5,
  2.43.0 and 2.46.0, plus the Git, options and installer suites.
* Compare equivalent native and assisted conflicted rebases: continuation status,
  message/trailers, author, tree, direct parent, branch, replay count, clean index
  and worktree, removed operation metadata, and cryptographic verification.
  On 2.46+ additionally require the expected trailer. Do not skip older Git.
* Keep retained-empty signoff/signature assertions and all integrity, recovery,
  staging and hook checks. Qualify installed interactive CLI, audit, signals,
  repository paths, installer and manual with minimum Git.
* For `merge --record-conflict`, verify the raw merge parents and marker
  content and supporting-file edits in the resolution commit. Cover a clean
  fast-forward, manual continuation and rerere reuse without a proposal check.
  Verify that automatic check exhaustion leaves the index unmerged and
  explicit approval after a failed test still publishes both commits.
  Verify both commit signatures under configured signing and
  with an explicit key, the explicit signing opt-out, and retention of the
  native merge if signing a new commit fails.
* Reject a clean continuation, cleared resolve-undo data, and an
  `AUTO_MERGE` homonym without a root ref. Verify a long merge message is
  preserved and a failed finalization identifies the native merge.
* Resume a conflicted merge with an unstaged edit and an untracked file.
  Verify that both remain in the checkout and the commits contain the raw
  and resolved trees.
* Verify that rerere detection reads Git's root `AUTO_MERGE` even with a
  branch or tag of the same name, and treats those refs alone as absence.

CI has one Linux amd64 `git-minimum` job. It builds the official 2.38.0 source
archive under an isolated prefix, verifies its SHA-256 and selected executable,
and runs the full standard Go and race suites plus installed CLI checks. Native
platform jobs keep their normal Git. Release qualification reuses the entire CI
workflow, so publication depends on the minimum-version job as well. Workflow
validation alone is not an executed Linux qualification.

## Tool error recovery

Use scripted OpenAI-compatible and Ollama sessions to request a valid diagnostic
and an unknown tool in one response. Verify that the next request carries the
result and error separately, each linked to its original call. The unknown
call must consume tool budget without executing a command. The model may
correct its request within the same attempt. Analysis must remain read-only.

Reject malformed arbitration requests even when Genkit detects the schema
error before the handler runs. Verify that no further model request, including
a context summary, follows the rejection.

## OpenRouter qualification

OpenRouter is configured through the existing OpenAI-compatible provider; see the
[OpenRouter setup and smoke test](../configuration.md#opt-in-local-smoke-test).
Loopback scripted coverage verifies Git-loaded configuration, vendor-prefixed model
IDs, selected credentials, native routing/token options, tool-result references and
application of a proposal to a real temporary Git conflict. It does not establish
live gateway behavior or semantic resolution quality for any OpenRouter model.
Qualification requires a separately authorized probe and independently validated
real conflict for each intended model/upstream combination. Models requiring opaque
`reasoning_details` replay remain unqualified with Genkit v1.14.0.

## OpenRouter benchmark

### Consolidated results for v0.3.2, December 19, 2026

**128 of 129 runs met expectations (99.2%).** All 122 completed integrations
passed independent Git and functional checks. In all six cases requiring a
human decision, git-ez requested one and preserved the unmerged index.

Each model ran 24 merges and 19 rebases across 25 scenarios. The
[benchmark](https://github.com/nico97118/git-ez-benchmark/tree/d98a8dc3a03444d42af3f23ba39a25d50bcdc29a)
covers 39 operations requiring resolution, two requiring a human decision
and two without conflicts.

| Model | Integrations passing checks | Justified stops | Expected outcomes | Median git-ez time | Median tokens |
| --- | ---: | ---: | ---: | ---: | ---: |
| Qwen 3.8 27B | 41/41 | 2/2 | 43/43 (100%) | 17.69 s | 64,732 |
| GPT-6.2 Sol | 40/40 | 2/2 | 42/43 (97.7%) | 17.76 s | 20,273 |
| Mistral Large 4 | 41/41 | 2/2 | 43/43 (100%) | 41.13 s | 70,032 |

Both medians cover the 42 operations all three models passed, including
justified stops. Runtime excludes independent evaluation. Token counts
round to the nearest whole token.

All three models passed the four historical merges. Each preserved the
11 reStructuredText heading underlines in 022 and integrated upstream
changes into the Chi fork in 025. On rebase 010, GPT requested a decision
despite the documented rule for an empty `DEPLOY_SLOT`.

The comparison combines 117 verified v0.3.1 results with 12 level-5 runs
on the v0.3.2 candidate (`8e6592d`). All models used `--assume-yes` and an
8,192-token output limit. Levels 1–4 allowed 32,768 context tokens, 40 model
calls, 100 tool calls and five minutes. Level 5 allowed 100,000 context tokens,
100 model calls, 250 tool calls and 15 minutes. Each model ran each case once.

## Audit storage admission

Before native integration or continuation mutates Git state, the engine prepares
`ez/audits` in the worktree’s Git directory and probes directory creation, file writing,
synchronization and atomic publication. The probe is removed; model-free runs
still leave no detailed LLM audit. An unusable audit destination stops admission.
Existing audit directories may have group/other permissions or a different owner;
actual filesystem access determines whether they are usable. No existing modes or
ownership are changed. New directories use 0700 and new artifact files use 0600
(subject to the process umask). Directory symlinks and observed directory identity
changes remain rejected. The internal safety workspace remains private and temporary.
Admission cannot guarantee later writes against permission changes or storage
failures, and shared audits carry no authenticity guarantee against other writers.

Regression coverage includes existing 0755 parents, writable shared run directories,
restrictive new artifacts, rejection of unsafe/unwritable storage, unchanged Git
HEAD/index/worktree on admission failure, and ancestor replacement during a run.

Installed interactive qualification also exports real scripted session evidence,
reopens the archive outside the originating repository, and checks that two
commands share one byte stream with exact, contiguous ranges and ordered JSONL
records. Tests cover binary bytes, streaming credential filtering, empty
streams and refusal to continue after evidence replacement.

## CLI and configuration defaults

`TestAssumeYesAlias` checks interactive review, automatic UI selection
and both approval spellings across integration continuations, `resolve`
and `stash pop`. `TestModelOnlyGitDefaults` loads a real repository with
only `ez.model`. `TestNativeGitSettingsAndCABundle` exercises the documented
limits, booleans and numeric conversions through Git. See the
[public contracts](../compatibility.md#cli-and-configuration-contracts).

`TestOptionalValuesPreserveTheTarget` checks abbreviated and clustered
options against their long forms. `TestCLIReportHandoffOnConfigurationFailure`
distinguishes a syntax error from a configuration failure, verifies the
reported exit code locally and after export, and checks warning separation
on a partially unreadable audit list. `TestListWarnsAboutUnreadableReport`
checks that text and JSON list a journal without a finalized report and
warn only about a damaged report. `TestAuditRejectsIncompleteOutcomes`
covers missing fields and contradictory failure categories both locally
and in archives.
`TestReviewQuitPreservesProposalCheckInExport` validates the JSON conflict
detail after interruption for both passing and failing checks.

## Guided setup

`TestSetupReadsGlobalDefaultsWithoutRepositoryOverrides` checks Git includes
and typed settings. `TestSetupGlobalFiles` checks precedence and the write
target when XDG and home files coexist. `TestSetupFirstGlobalSaveRespectsExistingLock`
keeps a missing destination absent on lock contention.
`TestSetupLocalAndGlobal` exercises both scopes, including
a global edit outside a repository, provider switching and review edits.
`TestSetupStopsBeforeWriting` checks cancellation, invalid input and inherited
keys. `TestSetupRejectsDuplicateBeforeChangingProvider` covers an ambiguous
write. `TestSetupProbesOnlyOnExplicitConsent` checks the saved global target,
zero requests by default and a failed opt-in probe against a local fixture.

`TestSetupShortPathAndTargetedModelEdit` checks the four-response Ollama
path and changing a free-form ID without repeating provider selection.
`TestSetupRetriesOnlyInvalidFields` and `TestSetupRetriesMaskedKeyWithoutLeakingIt`
exercise retries in place. `TestSetupRepairsInvalidInheritedFields` checks
that local corrections preserve the global file. `TestSetupOpenRouterNextSteps`
covers missing credentials and the separate live probe decision.
`TestSetupEquivalentEndpoints` distinguishes base and full URLs from custom
paths. `TestSetupRepairsUnknownProvider` replaces an invalid inherited provider.
`TestSetupEmptyLocalKeyRejectsInheritedSelectorBeforeProbe` verifies zero
requests with a local empty key and a global variable selector.
`TestSetupIncompatibleOptionsAllowBack` covers returning to provider selection.

`TestSetupAuthenticationScopes` checks that local choices preserve the global
file. `TestSetupConfirmsStoredKeyChanges` covers replacement, clearing and
Git trace output. `TestSetupKeepsLocalCredentialsWithTheirServer` checks
that changing global defaults cannot redirect a local credential.
Tests also exercise config locks, included keys and
higher-priority overrides. `TestExplicitAnonymousProbeOmitsAuthorization`
checks both providers with ambient tokens present. The interactive CLI
qualification checks masked input and terminal restoration after saving
or interrupting setup in rich and plain modes using a temporary global file.

`TestSetupOllamaAutomaticLimits` checks the actual request body against a
loopback server with no `ez.requestOptions`. `TestSetupOllamaCustomOptions`
covers nested and inherited overrides, reasoning aliases, numeric precision
and Git traces. `TestSetupOllamaRejectsInvalidLimitsAndCancels` checks that
invalid input and cancellation leave the file unchanged. The rich and plain
terminal journeys edit both limits and enable reasoning.

## Offline configuration checks

`TestFirstModelSetup` follows the missing-model diagnostic to the local
help examples and checks the Ollama defaults in a fresh repository.
`TestOfflineProbeReportsEffectiveSettingsWithoutRequests` exercises both
formats against a local HTTP fixture. It checks the origin, credential
precedence, redaction, unchanged local configuration and zero requests.
Only text identifies an inherited environment variable.
`TestOfflineProbeHidesUnsafeCredentialNames` covers control characters and
names containing the key. `TestOfflineProbeChecksProviderSettings` checks
custom PEM bundles and native Ollama options in both formats. Invalid
settings must return 2 with empty stdout and a diagnostic that omits
private paths, option names and values.
`TestOfflineProbeChecksEndpointBeforeReporting` checks Ollama defaults
outside a checkout and rejects malformed or unsupported endpoint URLs.
The [offline report](../usage.md#check-settings-offline) must never claim
protocol compatibility.
`TestProbeRejectsInvalidConfigurationBeforeDispatch` requires exit 2, empty
stdout, a safe diagnostic and zero requests in both modes and formats.
It covers invalid models, unknown keys, JSON syntax, endpoint paths and
ports, unreadable certificate data and incompatible native Ollama options.
`TestCLIProbeUsesNativeConfigurationAndJSONStdout` checks the live JSON
fields and ordered results on success and at each protocol mismatch.
It validates stdout against the [live schema](../probe-live-v1.schema.json).
`TestLiveProbeSchemaRequiresDistinctChecks` rejects a successful report if
any check is replaced by a duplicate, even with different response data.
`TestProviderAdviceAcrossConflictAndProbe` also validates HTTP authentication
failures. `TestProviderProbeBothProtocols` checks that key redaction preserves
public statuses and check names on both providers.

## Terminal presentation qualification

Terminal changes must preserve native Git routing/continuation, check and
interactive admission policies, structured engine results and schema-4 evidence.
The explicitly changed human stdout/review contracts are described in
[terminal behavior](../usage.md).

`TestAssistedTerminalLevelsAndStreams`,
`TestInteractiveTerminalReviewIsOnStderrAndQuietStillReviews`,
`TestTerminalFailuresReportActualGitState` and
`TestNativeSuccessIsTransparentForEachOperation` exercise the application boundary
with real Git and deterministic resolvers. The scripted native adapter regression
checks verbose metadata, redaction and absence of unrestricted payloads; the probe
regression checks JSON stdout on success and incompatibility.
`TestGitPreflightAdvice` checks admission diagnostics and offline reports
without calling a resolver. A paused rebase and an unmerged detached index
take precedence over a branch-switch suggestion.
`TestCLIInterruptedIntegrationPreservesReferenceExitAndRecoveryPolicy`
interrupts the resolver during merge, rebase, cherry-pick and revert. It
checks manual staging followed by git-ez continuation after an automatic
stop and native abort after an interactive stop. Both paths must leave the
original interrupted report readable by ID and the checkout clean.
`TestBusyCheckoutDoesNotSuggestTakingOver` checks that an invocation refused
the checkout lock offers no continuation or abort command.
`TestResolveSuggestsOnlyThePausedNativeOperation` checks the native handoff
for merge, cherry-pick, revert, am, apply-based rebase and an unmerged
index without an operation. Conflicting markers and a sequencer alone must
never produce a guessed continuation or abort command.
`TestFailedNativeContinuationReportsObservedIndex` compares the native exit
status with unresolved paths and a rejecting commit hook. It also checks
that a detached `HEAD` or cleared resolve-undo data prevents a repeated
`--record-conflict` hint. `TestRecordConflictFallback` covers an annotated
tag in `MERGE_HEAD` and a missing `AUTO_MERGE` tree. It verifies the refusal,
the native fallback and the exact tree committed after manual staging.
`TestAssistedMergeReportsStagedChangesAfterHookFailure` verifies that the
staged resolution remains available after a rejected commit. Once the hook
accepts the commit, `git ez merge --continue` must record that exact tree
with both original parents and no new resolver call. `TestStashPop`
checks retained entries, including an untracked-file collision before
assistance, without suggesting a continuation or abort command. After an
interrupted pop of an older entry, it also verifies that `git ez resolve`
stages the resolution while preserving both stash entries, the restored
untracked file and the original `HEAD`.
`TestProviderAdviceAcrossConflictAndProbe` checks both provider protocols
with a local server, including rejected credentials, malformed JSON, network failure,
retained conflict stages and the separation of text advice from JSON.
`TestProductionResolverAnalysisQuitAndRecovery` checks that an incomplete
analysis offers recovery without printing the model's free-form reply.
`TestProbeDistinguishesProviderTimeoutFromCancellation` covers timeouts
before and after HTTP headers and cancellation by the caller. Engine regressions
also assert multiple-stop statistics, continuation transfer, check retries and
signal cleanup with reporting enabled. Reporter tests cover line-oriented output,
animation cancellation/join, quiet/verbose behavior and unavailable writers.

Installed interactive checks validate review streams and bindings for both native
provider protocols. Installed signal checks exercise actual pseudo-terminal
animation with `NO_COLOR`, unchanged terminal attributes and interruption during
a managed check. They send SIGINT and SIGTERM directly, signal the Git
parent and send Ctrl+C through a pseudo-terminal. Each case checks that
the child stops, the proposed edits and conflict stages survive, and a
manual correction followed by `git ez merge --continue` commits the staged
tree with the provider offline. The interrupted report must remain intact
and the continuation must record a separate native execution. These checks
use synthetic local providers and processes. Cross-compilation alone does
not establish native terminal behavior on a target platform. Run the
native suites and installed checks on each release target.

`TestSignaledNativeContinuationReport` uses a Git wrapper to send SIGTERM
only to the foreground child during `merge --continue`. The latest report
and the exported archive must both preserve the negative native status.

The installed plain review fixture verifies the check outcome and failure
excerpt before the approval controls. Returning from the diff or conflict
pager repeats the scope, check status and compact actions without printing
the proposal again. Verify that low-confidence warnings survive inspection
and that blank input cannot approve a proposal.

The installed interactive fixture exercises default and explicit rich menus for analysis,
arbitration with Unicode input, proposal acceptance, and interruption with
Control-D or SIGINT without staging. It also resizes an active review and
checks terminal attributes after rich-mode exits. On Darwin, the kernel's
pending canonical input flag (PENDIN) may differ after restoring termios.
The rich review fixture also verifies that validation precedes the model
summary, conflict and supporting files are distinguished, approval still
covers both after inspecting one file, a pager receives the complete captured proposal, and
quitting it returns to the same review before acceptance. Explicit `--ui=auto`
also exercises theme selection with and without color. Check text fallback
with redirected stdin, redirected stderr, an unset `TERM` and `TERM=dumb`.
Verify that `--ui=plain` still selects text in a capable terminal.
For failed checks, verify that a short log stays open in the default `less`
until dismissed. With paging disabled, dismissing inline logs must not approve
the proposal. With a pager, returning to review must take only one dismissal.
With piped answers and stderr on a terminal, verify that logs print without
launching a pager or consuming the next answer.
Qualify both modes on supported release systems before release.
On a real terminal, verify resize, SSH and terminal multiplexing, the
plain flow with a screen reader, and rich prompt cancellation and restoration.
Cancellation must leave the next prompt able to read input in the same process,
and progress animations must release the terminal before a form starts.

The installed theme fixture answers the background query with light and dark
colors, verifies neutral bold headings and a cyan cursor and selection, and
checks that `NO_COLOR` keeps the focus markers without emitting color codes.

Native quiet forwarding must use documented flags without discarding stdout or
stderr or changing continuation commands. `TestQuietUsesNativeFlagsOnSuccessfulMergeAndRebase`
checks silent native success and unchanged default output in real repositories;
`TestQuietNativeContinuationPreservesNativeGrammar` checks manual continuation for
merge, rebase and cherry-pick without invoking a resolver. Assisted regressions
also check direct commit quietness and signoff preservation. Native continuation
messages and unsupported cherry-pick quiet behavior remain Git-owned limitations,
as documented in [terminal behavior](../usage.md).

## Assisted proposal and provider boundaries

- Exercise clean, conflicting and rejected revert through the CLI in real
  Git repositories. Verify inverse conflict stages, the native commit message,
  and manual continuation without another check.
- Exercise clean, conflicting and rejected stash pop through the CLI in real
  Git repositories. Verify that a clean pop drops the selected entry and that
  a conflicting pop retains the entry and HEAD while staging an accepted
  proposal. When a tracked conflict coincides with a failed restore of an
  untracked file, preserve the native failure and the unresolved index.

- A real Git conflict with a shorter `conflict-marker-size` must stay unmerged
  when a resolver leaves the native markers in the file.
- Compare added separators with native `git diff --check` at short, default
  and long marker widths. Preserve existing heading underlines and allow
  longer ones. Reject an added separator even if an identical line already
  exists. Keep explicit start, base and end markers blocking throughout the file.
  Verify that a rejected `finish` reports the file, one-based proposal lines
  and marker symbols in the next model request. Omit labels and unchanged
  underlines. An independent engine rejection must leave the index unmerged.
- `TestAdmissionRejectsConcurrentIndexChanges` stages a manual resolution or
  an unrelated file between conflict discovery and admission. The resolver
  must stay idle, the external change must survive in the index and worktree,
  and `HEAD` must not advance.
- Automatic and interactive staging must verify each selected path against the
  proposal before native continuation. Cover a discarded executable bit with
  `core.fileMode=false`, as well as native clean filters and index hints.
  If a verification filter replaces a selected entry or adds an unrelated one,
  HEAD must stay unchanged and the audit must report failed staging.
- `TestConcurrentChangeAfterVerifiedStaging` changes the index, switches
  branches at the same commit, edits the merge message or invalidates the
  replay position after staging. Stop before native continuation or standalone
  success. Preserve the observed index and record the proposal as staged
  without counting a completed resolution.
- Proposal discovery must include edits hidden by `assume-unchanged` or
  `skip-worktree`, and interactive review must show their proposed contents.
  An unrelated native stage-0 symlink must stay outside the proposal.
- For automatic retries and user feedback, verify that the next session reads
  the previous proposal and the index keeps the original unmerged entries.
  Retain earlier supporting edits, exclude a discarded addition from staging
  and verify that each audit still describes the corresponding proposal.
- In both modes, a check that rewrites proposal files must stop the integration
  before staging. The recorded diff must preserve the original proposal
  and the audit must distinguish a passing command from a rejected change.
  Verify filtered feedback on retry, no retry after timeout or a direct or
  shell-reported signal, and an unmerged index on automatic exhaustion.
- Only rebase continuation may carry a proposal check. Run it at a later
  assisted conflict and preserve the manually staged resolution. Verify
  recovery hints and completion follow the same rule.
- Native continuation from interactive rebase `edit` and `break` stops must
  skip proposal checks. A model-free continuation must succeed even with
  invalid model or check timeout settings.
- Interactive review must preserve an unrelated clean submodule's Git index
  entry and nested checkout. Cover a deinitialized submodule added by the
  incoming branch at an unrelated text conflict in both resolution modes.
  If the nested checkout changes during review,
  stop and leave the nested changes available for manual recovery.
- Change the repository model during interactive review. Analysis and all
  revisions must use the model admitted for this invocation. Include a small
  context window and verify that each context retry lowers the trigger,
  consumes the rejection once and stays inside the same request budget.
- A successful HTTP response must fit the 16 MiB decoded body limit. Test the
  exact boundary and one byte over with a compressed local provider fixture.
- Distinguish a rejected context from an incomplete reply with a native
  `length` stop on both providers. Check the probe diagnosis, unchanged
  conflict stages and recorded failure code. An empty HTTP 413 response
  must not be presented as proof of model context exhaustion. Provider error bodies must
  stay out of terminal advice, including after context recovery.

## Execution observability

The [public execution summary](../audit/execution-summary.md#read-the-report-in-ci)
is versioned separately from the detailed schema-4 journal. Acceptance uses deterministic temporary Git
repositories, scripted local provider fixtures and synthetic Genkit models. Tests
must establish per-model-action counting across tool loops and context compression,
field-specific missing/partial usage, streaming without double counting, preserved
exit codes, separate integration completion, proposal revisions, check retries,
interruption and compact native-only reporting. The public JSON Schema and
all examples are validated using the existing test dependency graph. No real or
paid model is required. Unsupported paths must remain explicit in the
[audit guide](../audit/execution-summary.md#read-the-report-in-ci).

Compare the manifest and execution report after quitting review with a
passed or failed proposal check. Require the same ID, completion time and
interruption outcome. Attribute the check only to its proposal. Exercise
repeated checks with large stdout and stderr. Verify that conflict details
remain readable and that an oversized manifest preserves the previous
checkpoint. A damaged linked decision must never supply confidence scores.
Read schema-4 directories and exported archives in the `jsonl-v2` layout.
Compare confidence, user feedback and automatic retry
diagnostics in both `audit conflicts` and the attempt sections of
`audit inspect`. Set `ez.toolOutputBytes` below the check output size.
Require agreement with the actual resolver input, including redaction.
Damage the diagnostic beyond the displayed preview and confirm the reader
withholds it. A failed diagnostic write must warn without changing the
check result or the next resolver input. Verify explicit null entries
for confirmed deletions and absent entries before verification. Verify
that a mismatched layout fails explicitly for both directories and archives.

### Audit storage benchmark

Run `python3 scripts/benchmark-audit.py --binary /absolute/path/to/git-ez --stops 50`
with both the baseline and candidate binaries on the same filesystem. The
fixture uses a loopback provider, GNU sed, a 540 kB text file, two model calls
per stop and a real Git rebase. It raises `ez.maxRounds` only in the temporary
repository when necessary. Use 1 and 50 for comparison and 500 and 1000 for
long runs. Do not mix concurrent runs when comparing timings.

Report logical bytes, filesystem blocks including directories, file count,
archive bytes, rebase time, export time and local and exported CLI latency. The sampler
checks the audit tree every 50 ms during rebase. Its observed maxima are separate from
the final snapshot and may miss short-lived files. Compare local
and exported conflict details for every stop through 50, then sample the
first, middle and last stops on larger runs. The 50-stop fixture should
leave two files and zero subdirectories after successful archival. The
shared-log baseline leaves 55 files and one subdirectory. These counts
exclude the separate export. Check that the local archive and export match
byte for byte and that one `events.jsonl` covers the entire run. Compare
median and p95 over 30 CLI reads per position with the same filesystem
and no competing workloads. Also verify
interruption, corrupt ranges, blob deduplication, interactive revisions and
rejection of missing or unknown layouts. Verify that interrupted runs with
working evidence remain readable. A native run retains only its report.

## Distribution acceptance

Before publishing the new packaging format, require all six standalone archives,
eight native packages, Complete Corresponding Source and consolidated metadata in
one release. Full verification must compare native executable/manual hashes with
the corresponding tarballs and reject incomplete inventories. Keep generation,
static inspection, native manager installation and native execution distinct.
Release package gates include upgrades/downgrades with scripted fixtures and
actual product version/help/manual checks. Never substitute cross-compilation for
native evidence or publish an unqualified pkg ABI as supported. See the
[release qualification procedure](release-engineering.md#integrity-and-qualification-phases).
Packaging qualification uses deterministic fixtures.

The release packaging matrix now requires four FreeBSD package results: major 14
and 15, each on amd64/arm64. The same two tarball executables must be reused; all
four manifests, native manager installs/removals and conflict-free Git smoke tests
must pass. Current release gates execute macOS tests and install archives on
Apple silicon. Intel macOS archives are cross-compiled and statically verified.
Homebrew uses local archives on Linux amd64/arm64 and macOS arm64 without
publishing a release or formula. Verify the native jobs and consolidated
asset inventory on the release candidate.


### Guided interactive resolution

- At an assisted interactive Git stop, show a read-only analysis of the entire
  admitted conflict set before generating a proposal. Clean integrations and
  non-interactive resolution do not request analysis.
- A blocking question requires an explicit user instruction. Quitting leaves
  the original conflict available.
- Pass terminal guidance as user intent on the first proposal and subsequent
  revisions of that stop. Instructions attempting to bypass Git lifecycle
  ownership, validation, or proposal approval do not change those controls.

When assistance stops on quit, interruption, resolver failure or a rejected
external change, verify the current index and files remain intact. A failed
staging verification leaves the actual staged entries available for inspection.
Verify that native Git can continue once the user has staged an intended
resolution. Exercise revision resets separately from stopping assistance.

`TestRepeatedSIGINTWaitsAndPreservesEdits` interrupts a clean filter while
`git add` holds the index lock and again in a separate run during the
verification hash. In the first case Git must release its lock and retain
the conflict stages. In the second the staged entry must survive. Both
runs must record interrupted, unverified staging and allow a manual merge
to finish. `TestForegroundInterruptBeforeForcedExit` checks the graceful
exit and the bounded fallback for a child that ignores SIGINT.

### Execution reports

`TestCLIJSONMatchesPublishedSchemas` runs a scripted resolution in a
temporary checkout. It validates the exact stdout of the offline probe,
audit list, execution report with nested summary, conflict list and single
conflict detail against their [published schemas](../compatibility.md#json-for-automation).
The test resolves schema references locally.

Outside a worktree, check that integration, resolution and local audit commands
return Git's discovery error before reading provider settings, publishing an
execution report or writing a run ID. Verify that a scripted probe and
explicit-path audit consultation still work there.

Verify immediate JSON retrieval by the full ID handed to the caller on native
success, assisted success and controlled failure. A clean integration must
report zero proposal checks. Each worktree can read its own reports by ID
and through the default latest
view. Verify that a linked worktree cannot query a sibling’s report, and that
moving the linked worktree preserves its latest report. A used handoff path is rejected before integration.

Verify the [audit CLI](../audit/execution-summary.md#follow-one-conflict)
using full and abbreviated execution IDs before the command. Reject ambiguous
prefixes. Compare text and JSON by conflict number and full conflict ID.
Check empty native-only lists, counts across repeated paths, and no pager
or selector on JSON output. On a terminal, open a conflict from the run
selector and check that returning from the pager preserves the selected row.
Escape returns to the selected run. Open the picker directly with
`audit conflicts` on a compatible terminal. Check the numbered list with
`--ui=plain`, redirected output and an incompatible terminal, including
an explicit `--ui=rich` request. Check that the pager receives colored
additions and removals on a capable terminal, including for a copied
audit without Git. Verify unstyled patches with `NO_COLOR`, `TERM=dumb`,
redirected stdout and JSON.

Verify that native and assisted audits can be exported as a compressed
`.audit` file and read from outside a Git repository. The archive report
must retain its exact execution ID, with a relative evidence path when
model evidence is present. Reject traversal entries and existing export
destinations.


### Human arbitration

Scripted OpenAI-compatible and Ollama sessions must stop at a valid arbitration
request before or after edits. An invalid request and a batch containing an
arbitration request must stop the attempt. A rejected batch must execute none
of its tools. Verify preserved partial edits, unmerged index entries and no
Git continuation on an unanswered stop, including an advanced rebase.
Interactive tests must cover structured choices, custom instructions, several
questions in one session, and decisions carried across proposal revisions and
context recovery. The installed CLI smoke test exercises abandonment and
resumption before proposal review.


Preliminary analysis uses the same prompt and may request a decision without
supplying a strategy. Test that the answer is available during the first
proposal and later revisions, that a new resolution question uses the same
interaction, and that quitting in analysis leaves the proposal unstarted.
Audit records must distinguish analysis from resolution requests.
