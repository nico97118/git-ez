# Acceptance status

The native Go engine, Genkit protocols/context integration, interactive review,
restoration, validation, locking, process cleanup and LLM-focused schema-4 audit
have deterministic regression coverage. Native arm64 qualification exists for
Linux, macOS and FreeBSD, including installed CLI and pager/cancellation checks.
Six targets compile without CGO. Git 2.38.0 is the supported minimum; qualification
uses actual isolated Git executables, not simulated version output. See
[Git compatibility](git-compatibility.md)
for the executed version evidence and accepted native signoff limitation.

## Manual conflict resolution

Deterministic tests start a native rebase, run `git ez resolve` at its conflict
stop and verify that HEAD, the branch and the replayed commit stay in place.
Coverage includes automatic staging, interactive acceptance and quit, and
native continuation after the caller edits the staged result. A loopback
Genkit fixture exercises a detached conflict with no active operation.
Separate engine regressions verify preservation of existing staged and unstaged
edits, audit counters and detection of operation metadata changes before staging.

## Material acceptance requirements still open

* Successful representative semantic resolution with a sufficiently capable model,
  preserving both branches' intent and passing independent checks. Qwen3 8B did not
  establish this, and small samples do not rank Genkit against Deep Agents.
* Real-model long-context/summarization quality when genuinely needed. Native
  framework compression and physical request accounting pass scripted regressions;
  token-anchor metadata is not evidence that a real compression occurred.
* Material replay/continuation fault observations in the partial matrix: malformed
  or ambiguous replay identity, selection/topology races, and recovery under every
  relevant staging/restore fault. Existing safety tests are extensive; the entire
  historical fault-injection matrix is not claimed closed.

No confirmed material production defect is intentionally left unfixed here.
The optional-validation-output policy is now implemented: lost diagnostics warn,
retain actual status/available previews, and do not relax mandatory proposal evidence.

## Secondary or implementation-specific observations

Remaining combinations of authorship/signing/hooks, editor/empty/autosquash policies,
CLI aliases/messages, Git configuration overrides and diagnostics are individually
identified as partial; not every cross-product is a release blocker. Deep Agents
backend classes/private scratch storage, exact historical report layout and every
old internal resource limit are not automatically Go product requirements.
Historical Python writer compatibility remains optional; read compatibility is
best-effort. Manifest/discovery limits and sequence/file-policy coupling remain
explicit engineering restrictions, not silently complete resource-limit parity.

Do not claim full functional parity or unconditional production readiness. Repository
hosting, deterministic CI and packaging preparation can proceed independently of
the open real-model gate. No official release is authorized by these checks.

## Native CI evidence (2026-11-29)

[CI run 46220079605](https://github.com/nico97118/git-ez/actions/runs/46220079605)
executed main commit `c96500756e4aa3454798c4fb6423c32593a80e52`.
Linux amd64/arm64, macOS Intel/ARM, FreeBSD amd64 VM and the isolated Git 2.38.0
Linux job passed. The Intel job used Git 2.55.0 and Go 1.27.4 `darwin/amd64`. The native jobs include complete ordinary and race suites,
installed CLI interactive/audit/signal/path checks and installer/manual checks.
All six production compilation targets passed. FreeBSD arm64 is compilation-only
in this run; historical native arm64 evidence above is separate.

The overall run failed only at `go mod tidy -diff`: the schema-4 audit regression
imports `gojsonschema` directly but go.mod still classified it as indirect.
Declaring the existing pinned dependency directly restores the module contract;
it adds no dependency, changes no version and relaxes no CI check.
The native results above apply to the recorded main SHA, not automatically to
the branch correcting that declaration.

Recent red Intel runs had distinct causes:

* [45943105691](https://github.com/nico97118/git-ez/actions/runs/45943105691):
  the 100 ms timeout fixture expected stdout before a loaded helper had started.
  Commit `7ae3605` separates startup-inclusive timeout coverage from cancellation
  after explicit helper/descendant readiness, retaining output and cleanup checks.
* [46024239091](https://github.com/nico97118/git-ez/actions/runs/46024239091) and
  [46033329657](https://github.com/nico97118/git-ez/actions/runs/46033329657):
  the multi-stop rerere fixture encountered `MERGE_RR.lock` contention. Commit
  `9ae15d5` isolates it from automatic maintenance as described below. Earlier
  runs 45941304305 and 46005127942 failed in the same test with an incomplete
  rebase state; their logs alone do not prove the same maintenance race.
* [46132580600](https://github.com/nico97118/git-ez/actions/runs/46132580600):
  ordinary and race suites passed on Intel, but `check-signal.py` rejected an
  empty audit storage directory on all six native/compatibility environments.
  Audit preflight may create that directory without creating an LLM run.
  Commit `017bab8` verifies empty storage and the exact empty audit response,
  while retaining cancellation, child cleanup and clean-worktree assertions.

No tests or Intel target were removed. One green hosted run does not establish
long-term flake freedom. Cross-compilation is not native execution, and scripted
model fixtures do not qualify live-model semantic quality.

## Rerere fixture isolation

The multi-stop rebase rerere regression disables automatic maintenance in its
temporary repository. Git 2.55.0 can run background `rerere gc` between picks,
colliding on `MERGE_RR.lock` before the next conflict stop is fully written.
The regression requires exact native exit codes at each training stop and still
exercises both rerere autoupdate overrides. It does not qualify concurrent
maintenance; production Git configuration and failure handling remain native.

## OpenRouter qualification

OpenRouter is configured through the existing OpenAI-compatible provider; see the
[assessment](openrouter.md) and [opt-in real-conflict procedure](../README.md#opt-in-local-smoke-test).
Loopback scripted coverage verifies Git-loaded configuration, vendor-prefixed model
IDs, selected credentials, native routing/token options, tool-result references and
application of a proposal to a real temporary Git conflict. It does not establish
live gateway behavior or semantic resolution quality for any OpenRouter model.
Qualification requires a separately authorized probe and independently validated
real conflict for each intended model/upstream combination. Models requiring opaque
`reasoning_details` replay remain unqualified with Genkit v1.14.0. No live model was
invoked for this integration assessment.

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

## Terminal presentation qualification

Terminal changes must preserve native Git routing/continuation, check and
interactive admission policies, structured engine results and schema-4 evidence.
The explicitly changed human stdout/review contracts are described in
[terminal behavior](terminal.md).

`TestAssistedTerminalLevelsAndStreams`,
`TestInteractiveTerminalReviewIsOnStderrAndQuietStillReviews`,
`TestTerminalFailuresReportActualGitState` and
`TestNativeSuccessIsTransparentForEachOperation` exercise the application boundary
with real Git and deterministic resolvers. The scripted native adapter regression
checks verbose metadata, redaction and absence of unrestricted payloads; the probe
regression checks JSON stdout on success and incompatibility. Engine regressions
also assert multiple-stop statistics, continuation transfer, check retries and
signal cleanup with reporting enabled. Reporter tests cover line-oriented output,
animation cancellation/join, quiet/verbose behavior and unavailable writers.

Installed interactive checks validate review streams and bindings for both native
provider protocols. Installed signal checks exercise actual pseudo-terminal
animation with `NO_COLOR`, unchanged terminal attributes and interruption during
a managed check. These checks use synthetic local providers/processes, not real
models. Cross-compilation alone does not establish native terminal behavior on a
target platform; run the native suites and installed checks on each release target.

Native quiet forwarding must use documented flags without discarding stdout or
stderr or changing continuation commands. `TestQuietUsesNativeFlagsOnSuccessfulMergeAndRebase`
checks silent native success and unchanged default output in real repositories;
`TestQuietNativeContinuationPreservesNativeGrammar` checks manual continuation for
merge, rebase and cherry-pick without invoking a resolver. Assisted regressions
also check direct commit quietness and signoff preservation. Native continuation
messages and unsupported cherry-pick quiet behavior remain Git-owned limitations,
as documented in [terminal behavior](terminal.md).

## Assisted proposal and provider boundaries

- A real Git conflict with a shorter `conflict-marker-size` must stay unmerged
  when a resolver leaves the native markers in the file.
- Automatic and interactive staging must verify each selected path against the
  proposal before native continuation. Cover a discarded executable bit with
  `core.fileMode=false`, as well as native clean filters and index hints.
- Proposal discovery must include edits hidden by `assume-unchanged` or
  `skip-worktree`, and interactive review must show their proposed contents.
  An unrelated native stage-0 symlink must stay outside the proposal.
- An interactive check that rewrites proposal files must stop the integration
  before approval, even when the command exits successfully.
- Native rebase continuation must run a requested final check after a completed
  rebase from an interactive `edit` or `break` stop. Neither stop establishes
  a replay position eligible for automatic assistance.
- A native continuation with a local check must reject an invalid check timeout
  before moving HEAD or changing the index. Invalid model settings must not
  prevent a native continuation and local check when no assistance is needed.
- Interactive review must preserve an unrelated clean submodule's Git index
  entry and nested checkout. Cover a deinitialized submodule added by the
  incoming branch at an unrelated text conflict in both resolution modes.
  If the nested checkout changes during review,
  stop and leave the nested changes available for manual recovery.
- A successful HTTP response must fit the 16 MiB decoded body limit. Test the
  exact boundary and one byte over with a compressed local provider fixture.

## Execution observability

The [public execution summary](audit/execution-summary.md) is versioned separately
inside the existing schema-4 journal. Acceptance uses deterministic temporary Git
repositories, scripted local provider fixtures and synthetic Genkit models. Tests
must establish per-model-action counting across tool loops and context compression,
field-specific missing/partial usage, streaming without double counting, preserved
exit codes, separate integration completion, proposal revisions, check retries,
interruption and compact native-only reporting. The public JSON Schema and
all examples are validated using the existing test dependency graph. No real or
paid model is required. Unsupported paths must remain explicit in the
[availability matrix](audit/implementation-report.md).

## Distribution acceptance

Before publishing the new packaging format, require all six standalone archives,
eight native packages, Complete Corresponding Source and consolidated metadata in
one release. Full verification must compare native executable/manual hashes with
the corresponding tarballs and reject incomplete inventories. Keep generation,
static inspection, native manager installation and native execution distinct.
Release package gates include upgrades/downgrades with scripted fixtures and
actual product version/help/manual checks. Never substitute cross-compilation for
native evidence or publish an unqualified pkg ABI as supported. See
[release packaging qualification](release-packaging-qualification.md) for the
current evidence and unresolved gates. No real model call is needed for packaging.

The release packaging matrix now requires four FreeBSD package results: major 14
and 15, each on amd64/arm64. The same two tarball executables must be reused; all
four manifests, native manager installs/removals and conflict-free Git smoke tests
must pass. Current release gates execute macOS tests and install archives on
Apple silicon. Intel macOS archives are cross-compiled and statically verified.
Homebrew uses local archives on Linux amd64/arm64 and macOS arm64 without
publishing a release or formula. See the
[targeted follow-up review](release-packaging-review.md) for current evidence.


### Guided interactive resolution

- At an assisted interactive Git stop, show a read-only analysis of the entire
  admitted conflict set before generating a proposal. Clean integrations and
  non-interactive resolution do not request analysis.
- A blocking question requires an explicit instruction or authorization to
  choose an assumption. Quitting leaves the original conflict available.
- Pass terminal guidance as user intent on the first proposal and subsequent
  revisions of that stop. Instructions attempting to bypass Git lifecycle
  ownership, validation, or proposal approval do not change those controls.

### Execution reports

Verify immediate JSON retrieval by the full ID handed to the caller on native
success, assisted success and controlled failure. A failed final check after
integration records both results. Each worktree can read its own reports by ID and through the default latest
view. Verify that a linked worktree cannot query a sibling’s report, and that
moving the linked worktree preserves its latest report. A used handoff path is rejected before integration.

Verify that native and assisted audits can be exported as a compressed
`.audit` file and read from outside a Git repository. The archive report
must retain its exact execution ID, with a relative evidence path when
model evidence is present. Reject traversal entries and existing export
destinations.
