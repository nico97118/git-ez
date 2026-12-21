# Audits

Use the audit to review the result of a Git operation after the command exits.
For assisted conflicts, it also records what the model proposed, what was
checked, and what was staged or integrated.

Start with `git ez audit` to pick a run in the terminal, or use these
commands for the latest run:

| What do you want to see? | Command |
| --- | --- |
| Result and checks | `git ez audit show` |
| Files that needed assistance | `git ez audit conflicts` |
| Model activity and review decisions | `git ez audit inspect` |

Read [one conflict](#follow-one-conflict), [export a run](#inspect-or-export-a-run)
or [use the report in CI](#read-the-report-in-ci). Audits can contain private
source code. Review [what is saved](#what-is-saved) before sharing.

## Follow one conflict

```sh
git ez audit conflicts
git ez audit conflicts 1
git ez audit conflicts 1 --view diff
git ez audit conflicts 1 --view timeline --format=json
git ez audit conflicts 1 --path result.audit --format=json
```

Choose a file in the picker or use the number or full conflict ID from
`git ez audit conflicts --ui=plain`. Each path gets
a new number at each assisted stop, even if an earlier commit touched the
same file. Both commands default to the latest finalized execution. Place a
full execution ID or unique prefix (at least eight lowercase hex characters)
**before** the command. The conflict number or full conflict ID goes after
`conflicts`. The selectors `--latest`, an execution ID and `--path` are mutually
exclusive. Use `--path` for a copied directory or archive.

### Migration from command-first syntax

Move the execution ID before `show`, `inspect` and `export`. For example,
`git ez audit show <id>` becomes `git ez audit <id> show`. An ID on its own
also opens the summary. Use full IDs in scripts to avoid future collisions.

```sh
git ez audit list
git ez audit a8f39c21
git ez audit a8f39c21 conflicts 3 --view diff
git ez audit a8f39c21 export --output investigation.audit
```

The default text summary places the observed change next to the model's
explanation, human revisions and final Git outcome. A path kept exactly as
it was in HEAD can still show a resolution because the comparison starts
with the conflicted file. Use `--view diff` to omit the activity log or
`--view timeline` to omit patch contents. Direct actions name this path.
Shared actions concern the stop. Unknown scope includes shell commands
whose effects cannot be inferred safely from their arguments.

### JSON output

`--format=json` writes one versioned object to stdout without a pager.
Use `git ez audit list --format=json` for the [execution list](run-list-v1.schema.json).
Its `runs` array includes full IDs, the number of assisted file conflicts
(`conflict_count`) and whether a detailed journal exists (`has_journal`).
Repeated paths at different stops count separately. An empty worktree history
returns an empty array. An unreadable execution report triggers a warning
on stderr with its ID. A readable journal can still appear in the list.
Runs are ordered by start time, whereas `--latest` uses completion time.
To select a run for a script, prefer the ID captured with `--run-id-file`.

```sh
git ez audit list --format=json | jq -r '.runs[] | select(.conflict_count > 0) | .id'
git ez audit "$id" conflicts 1 --format=json | jq '.detail.reviews'
```

See the [conflict view schema](conflict-view-v2.schema.json). The conflict list
contains `conflicts`, `run_id`, `storage` and `diagnostics`. Native reports
return an empty list. A single conflict adds `detail`, including
`patch_text`, `reviews`, `timeline`, analyses, arbitration and per-attempt check results.
An unknown or ambiguous selector fails. Older or damaged evidence may give
a null patch and a diagnostic. In timeline mode a null patch is intentional.
An attempt's `assessment_status` distinguishes a reported file assessment,
a proposal-only score, a user edit without evaluation and no decision.

```sh
git ez audit conflicts 1 --format=json | jq -r '.detail.patch_text'
git ez audit conflicts --format=json | jq '.storage.by_category'
```

Storage counts logical bytes once per regular file in the selected source.
For a local archived run, this normally means two files (`metadata` for the
external report and `archive` for the compressed evidence). When reading an
explicit `.audit` file with `--path`, the breakdown describes the expanded
entries inside the ZIP. Filesystem allocation can differ from both totals.
An incomplete measurement has a null total. The archive cannot reconstruct
every source file from its stage IDs. Export sensitive evidence only to trusted
locations.

### Proposal storage

During review, git-ez retains the complete proposed files and worktree diff.
The engine verifies them before staging. At the end of each stop, including
each replay stop in a rebase, it can replace these copies with patch references.
A selected proposal requires verified staging. Earlier revisions, rejected
attempts and complete failed captures can have independent diffs. Read these
in `detail.reviews[].patch_text` when available. The selected change appears
once in `detail.patch_text` or `detail.selected_diff`. Timeline mode omits diffs.

During review, each proposal has a working `files.json`. After consolidation,
read it from the proposal record’s `files["files.json"]`. Resolve attempt-local
patch names through its `blobs` map as described in
[Reading the shared journals](#reading-the-shared-journals).

Each entry keeps the path, file or deletion state
and available fingerprint, mode and original size. For a compact entry, read
`patch` in place of `artifact`. Verify `patch.sha256` against the stored bytes.

| Scope | Base | Location and interpretation |
| --- | --- | --- |
| `run` | `conflict` | The run's `conflicts/conflict-NNNN.diff` or `conflicts/selected-NNNN.diff` compares the observed conflicted file with the selected change. |
| `proposal` | `conflict` | The attempt's `resolution-NNNN.diff` compares that same initial file with this attempt. |
| `proposal` | `head` | A supporting file's diff uses the stop's `diff_base_oid` tree, or an absent file for a new path. |

An empty patch can mean identical bytes. Check state and mode for a deletion,
empty file or permission change. The original size and `recorded_bytes`
describe capture, not the current patch size. Use `storage` for current totals.
The manifest is replaced atomically before temporary copies are removed.
Interrupted review, uncertain cleanup, failed staging, redacted proposal files,
incomplete captures or failed verification can leave full copies in place.
Large rewrites, additions and model logs can
still dominate storage.

### Storage before final archiving

A [scripted rebase](../maintainers/qualification.md#audit-storage-benchmark)
changed one line in a 540 kB text file at each of 50 stops. Both versions
already replaced eligible proposal copies with verified diffs. The comparison
measures the effect of sharing journals across stops in one run.

| Completed audit | Per-attempt directories | Shared journals |
| --- | ---: | ---: |
| Files | 402 | 55 |
| Subdirectories | 100 | 1 |
| Logical bytes | 1,493,801 | 1,391,415 |
| Allocated bytes including directories | 3,235,840 | 1,601,536 |
| Separate ZIP export (bytes) | 500,118 | 101,514 |

Before the archive is written, the 55 files comprise two JSON files, three JSONL logs and 50 conflict diffs.
On the test filesystem, fewer small files reduced allocated space by 50.5%
while logical size fell by 6.9%. These figures exclude Git objects and
temporary review space. The sampled peak during the rebase fell from
3.78 MB to 2.17 MB. Results depend on the filesystem and captured content.

### Final storage

Replaying finalization on saved shared-log fixtures produced the same ZIP
bytes as an explicit export of each original run. The following comparison
includes the run directory, the external report and all allocated blocks
on the test filesystem. The archived runs contained two regular files and
no subdirectories. These are separate samples from the 50-stop run above.

| Stops | Loose files | Loose bytes allocated | Archived bytes allocated | Reduction |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 6 | 61,440 | 20,480 | 66.7% |
| 50 | 55 | 1,597,440 | 110,592 | 93.1% |
| 500 | 505 | 15,667,200 | 921,600 | 94.1% |
| 1,000 | 1,005 | 31,289,344 | 1,810,432 | 94.2% |

The scripted provider repeats similar requests. Less repetitive payloads
may compress less effectively. The final sizes exclude temporary review
space and the separate export.

## Inspect or export a run

```sh
git ez audit list
git ez audit show
git ez audit <full-id> inspect
git ez audit <full-id> export --output result.audit
git ez audit show --path result.audit
git ez audit inspect --path result.audit
```

Consultation is offline and requires no provider credentials. On a compatible
terminal, `git ez audit` opens a selector. Use the arrow keys to select a run,
Enter to open its summary, or `i` to open its assistance journal when available.
Press `c` on a run with conflicts to browse its files. The picker shows the
stop, file, reported file confidence for the staged model proposal (— when
unavailable) and Git outcome. Enter opens the details, `d` shows the diff
and `t` shows the timeline. Closing Git's pager restores the selection.
Escape returns to the run list and `q` leaves both selectors.

The summary and diff views show added lines (`+`) in green and removed
lines (`-`) in red. Set `NO_COLOR=1` or redirect stdout for unstyled text.
Colors never enter the stored patches or JSON output.

Open the conflict picker directly with `git ez audit conflicts` or
`git ez audit <id> conflicts` on a compatible terminal. Use `--ui=plain`
to print the list. Redirecting any stream or using an incompatible terminal
also gives you the list, even with `--ui=rich`. A conflict number, a full
conflict ID or `--format=json` always bypasses the picker.
Use `git ez audit list` for the text table, or `git ez audit --ui=plain` for the
latest summary.

`git ez audit show` and `git ez audit inspect` default to the most recently
finalized execution for the current worktree. Pass an ID to select a run.
Use `git -C /path/to/worktree ez audit show` to consult another worktree.
Native-only executions have a summary but
no assistance journal. Use `git ez audit <full-id> show --format=json` for
structured output in scripts.

An `.audit` file is a compressed snapshot of a finalized run. Without an ID,
export selects the latest finalized report. Without an output path, it writes
`<id>.audit` in the current directory. Existing files are protected from
replacement. Use `--format=json` when reading an archive to get the compact
report. In that JSON, `audit_path` is relative to the archive root.
For a compacted run, export copies and verifies the existing ZIP. It does
not recompress the evidence or include local cleanup leftovers.

Exports and reads are limited to 10,000 files and 256 MiB of expanded data.
Review an archive before sharing it because it may include repository content,
diffs, model inputs and outputs, and command captures.

## What is saved

Records live in `ez/audits/<run-id>/` inside the worktree's administrative Git
directory. Export records you need before removing the worktree.

After a typical assisted run the directory contains two files.

```text
ez/audits/<run-id>/
├── report.json
└── evidence.audit
```

The external report is the publication marker. Its local `archive_index`
supplies branch, status, start time and conflict count for discovery. The
CLI omits this internal field from JSON output. Local `audit_path` points
to `evidence.audit` for a compacted run, to `run.json` for loose evidence,
or is null for a native-only report.

At finalization git-ez writes a private temporary ZIP, checks the contents
against the source digests, publishes it without replacing an existing
archive, then publishes the external report. Only then can it remove verified
working files. Temporary space must accommodate both layouts during this step.
If archiving fails, for example when an export limit is reached, git-ez warns
and retains loose evidence without changing the Git result. Interrupted runs
may retain working files. An orphan ZIP does not make a run the latest one.

The archive contains the following entries. Unarchived runs have the same
logical layout on disk. The portable copy of the report uses a relative
`audit_path` so the archive can travel on its own.

| File | When present | Contents |
| --- | --- | --- |
| `report.json` | On controlled exit from a dispatched integration or standalone `resolve`, if the repository and storage are usable | Operation, exit status, integration completion, proposal check counts, resulting commit when available, and execution metrics. Native-only runs save this report too. |
| `run.json` | When detailed evidence is retained for an LLM intervention | Schema-4 manifest for conflict stops, proposals, review decisions, sessions, validation and application status. |
| `conflicts/*.diff` | Per conflict when captured | Observed conflict, resolution and additional comparisons when needed. |
| `analysis.jsonl` | Guided analysis | Analysis and user guidance keyed by stop and attempt. |
| `sessions.jsonl` | Closed agent sessions | Session summary, mission, shared configuration and instructions, event ranges and blob references. |
| `events.jsonl` | Captured model and tool activity | Filtered events in session order. Each line identifies its session. |
| `proposals.jsonl` | Closed proposal captures | One record per attempt, with decision evidence, file list and references to its own artifacts. |
| `artifacts/<sha256>` | When needed | Shared binary streams, large evidence and auxiliary patches, addressed by the hash of the stored bytes. |

### Reading the shared journals

Detailed audit commands require a schema-4 manifest with `"layout": "jsonl-v2"`.
This applies to directories and ZIP archives, including copies opened with
`--path`. A missing or different layout fails explicitly. Use the version of
git-ez that produced an older `jsonl-v1` audit to inspect it. No files are
converted. The standalone execution summary has its own schema.
The ZIP reader opens entries on demand without extracting the directory.
There is one `events.jsonl` stream for the run. Its byte offsets refer to
uncompressed data. Reading a late session decompresses the preceding bytes
and discards them. The reader verifies the selected range's SHA-256 before
interpreting it. A targeted read does not check the integrity of unrelated
entries. The interactive conflict picker keeps the archive and manifest open.
For full inspection of multiple reviews, git-ez caches the uncompressed
sessions and proposals logs only when each respective log fits within
4 MiB. Larger logs can require repeated decompression. The event stream
stays outside this cache. Native-only runs still need just the external report.

During review, the current stop uses private working directories. Once its
writers close, git-ez appends records to the run logs, verifies the written
ranges, and publishes the updated `run.json` atomically before removing redundant
working files. A cancelled operation or an uncertain cleanup can leave both
layouts in one run. A warning about consolidation does not change the Git result.

For each item in `run.sessions` or `run.reviews`, use the following rules.

1. With no `record`, look up the original directory named by `artifacts`.
   This applies during review and when consolidation was interrupted or failed.
2. With a `record`, treat `artifacts` as a logical ID. Read the indicated range
   in `sessions.jsonl` or `proposals.jsonl` respectively. Verify the SHA-256,
   `id` and `stop_id`. Offsets start at byte zero. Length includes the final
   newline. Ignore unpublished tails, including complete lines that the manifest
   never adopted.
3. The record's `files` object maps logical filenames to inline JSON values,
   for example `files["files.json"]`. The `shared` map references earlier
   configuration and instruction records in `sessions.jsonl`. Read their
   `value` field. The `blobs` map resolves logical names such as `stdout`
   and `resolution-0001.diff` to files under `artifacts/`.
4. The session's `events` range addresses `events.jsonl`. Match `session_id`
   with the session ID. Sequence numbers and message references are local to
   the session. Stream byte ranges in command events refer to the original
   session streams resolved through `blobs`.

For a quick look inside an archive, run these commands from its directory.

```sh
unzip -p evidence.audit run.json | jq -c '.sessions[] | {stop_id, artifacts, record}'
unzip -p evidence.audit events.jsonl | jq -c 'select(.event == "command_finished")'
```

For loose journals, read the files directly.

```sh
jq -c '.sessions[] | {stop_id, artifacts, record}' run.json
jq -c 'select(.event == "command_finished") | {session_id, data}' events.jsonl
jq -c '{id, stop_id, decision: .files["decision.json"]}' proposals.jsonl
```

These raw queries do not validate references. Use the current CLI for copied
runs and exports.

Detailed evidence distinguishes a proposal from user acceptance, staging and
verified integration. It captures agent shell commands separately from native
Git command output. A `command_started` event and its `command_finished` event
share a `command_id`. Read a stored range using its session-relative `file`,
zero-based byte `offset` and byte `length`. Captured streams contain filtered
bytes and can include non-UTF-8 data. Check `stdout_complete` and
`stderr_complete` before assuming the range contains the full stream. The model
preview has a separate limit. `tool_artifact` events identify oversized tool
records, including their terminating newline.

When processing JSON Lines directly, use newline-terminated records and their
published ranges. An interruption can leave an incomplete final record or a
command start without a matching finish.

## Read the report in CI

Use a fresh handoff path for each invocation. The ID file is written only after
the report has been saved. Keep the actual command exit status even if no report
can be read. Invalid invocation, abrupt termination or storage failure can
prevent the handoff. Failure to publish the compact report emits a warning
without replacing the operation's exit status.

Use `--assume-yes` for unattended conflict resolution. In this example,
`make test` runs on each eligible proposal before staging. A clean merge
can succeed with zero checks. If CI requires a test of the completed merge,
run it separately after the merge succeeds.

```sh
report_dir=$(mktemp -d)
status=0
git ez merge topic --assume-yes --run-id-file "$report_dir/id" --check 'make test' || status=$?
if test -s "$report_dir/id"; then
    git ez audit "$(cat "$report_dir/id")" show --format=json > "$report_dir/report.json"
fi
exit "$status"
```

Use the [version 2 report schema](execution-report-v2.schema.json) and its
independent [version 1 execution summary](execution-summary-v1.schema.json).
Version 2 of the report and conflict view removes `final_validation`.
Scripts should read `execution_summary.validation` for counts and
`detail.reviews[].validation` for individual results. Export any version 1
reports you need as JSON with the original executable before upgrading.
Listing, latest-report lookup, prefix matching and shell completion skip
unsupported report versions. Requesting one by full ID returns an error.
Existing reports are left in place.

For both local reports and archives, `audit show` rejects a missing or
inconsistent outcome. In particular, a missing or null `exit_code` never
means success. If a signal terminates only the native Git process during
`--continue`, the report stores the negated signal number (for example,
`-15` for SIGTERM). Test for a nonzero `exit_code` to detect a failure.

A failure must include its category, code, stage and `retryable` (which
can be null). Its category must agree with the recorded
status. An unreadable outcome returns 2 with no JSON on stdout.
A readable report can describe a failed operation even when `audit show`
itself returns 0.

Ignore unknown fields. `audit_path` is null when no detailed manifest is linked.
When known, `result_oid`, `active_integration` and `unmerged_paths` describe the
resulting state. An active operation can still need continuation with no
unmerged paths.

- **Outcome.** Git completion and proposal checks describe different facts.
  A failed attempt can be followed by a successful revision or an explicit
  human override. Standalone `resolve` can succeed after staging while Git
  still needs to continue. An external test after integration is outside
  the audit.
- **Proposal integrity.** The proposal diff records the files before the
  check. If a command exits successfully but changes the proposal, its
  status stays `passed`, `proposal_unchanged` is false and the operation
  fails with `check_changed_proposal` before staging.
- **Review evidence.** Each attempt lists the complete proposal in `paths`,
  including changes retained from earlier attempts. Compare consecutive
  file lists and patches to see which edits survived a revision. The
  `feedback_from_review_id` link identifies the earlier review that
  requested a revision at the same stop. For a failed proposal check,
  `validation.json` retains the filtered diagnostic and any automatic
  retry instruction. The reader verifies `diagnostic_sha256` before
  using either part. The check's raw streams can contain output beyond
  the resolver's input window.

  `audit inspect` shows the full recorded message for each attempt.
  `audit conflicts` previews up to 16 KiB of each automatic retry message.
  `feedback_truncated` indicates a shortened preview. This display limit
  does not alter the resolver input, user feedback or other attempts.
  `feedback_incomplete` indicates missing or damaged evidence, or a retry
  based on incomplete check output. A missing diagnostic never changes
  the check result. Before an automatic retry, git-ez verifies the original
  proposal evidence. If it is missing or altered, the audit records the
  failed check and git-ez stops without counting a retry.
- **Conflicts and retries.** The report counts engine-observed conflict stops and
  distinct paths per stop. A path can recur at later rebase stops. Native
  `rerere` may bypass the observed boundary, so exact reuse and manual-origin
  totals are unavailable. Assisted resolutions are credited after verified
  Git completion or advancement, or verified staging for standalone `resolve`.
  Resolution attempts count resolver entries. Revisions and check retries count
  requested transitions, which may be recorded before a new attempt can start.
- **Checks.** Validation counters count started proposal checks and their outcomes.
  Decision validation separately tracks the engine's rationale/confidence check.
  The summary excludes validation command text and captured output.
- **Model calls.** Generation counts top-level Genkit calls, including context recovery.
  Model actions include tool-loop turns, nested compression and failed actions.
  These counts do not measure HTTP requests or provider retries. Summed action
  duration can exceed elapsed time if actions overlap. The configured model and
  the observed model identities do not establish which backend served a request.
- **Usage and cost.** With no model actions, token totals are known zero. After calls,
  each token field has its own coverage. A partial value is a known subtotal;
  unavailable is null. The adapter cannot always distinguish upstream zero from
  missing usage, including when a failed call loses its response. Cached input
  is already included in input. Separately reported reasoning is tracked when
  supplied, and totals come from Genkit's provider total or fallback. Cost and
  retryability are unavailable; neither can be inferred from these counts.
- **Failures.** The summary exposes typed category, code and stage values where
  attribution is possible. For recognized provider and resolution failures,
  `git ez audit show` derives troubleshooting advice from the recorded
  category and code, offline.
  Neither raw exception messages nor the advice are part of the JSON summary.
  If you quit after an analysis failure, the final outcome records your
  interruption. Use `git ez audit inspect` for the preceding attempts.
  A provider response that cannot be decoded as JSON (`malformed_response`)
  differs from an invalid model output (`invalid_model_output`) or a model
  stopping without a verified proposal (`no_verified_proposal`).
  Resolution codes `model_request_limit` and `tool_request_limit` identify
  local per-attempt limits. A provider throttle uses `rate_or_quota_limited`.
  The provider category distinguishes a suspected input size limit
  (`context_wall_exceeded`, including empty HTTP 400 or 413 responses),
  an incomplete reply with an explicit length stop (`response_truncated`) and
  a response exceeding the local 16 MiB limit (`response_too_large`).
  Git preflight failures use category `git` and stage `preflight`.
  The code `invalid_revision` means the target or `--onto` revision could
  not be resolved to a commit.
  The codes `operation_in_progress`, `unmerged_index`, `detached_head`,
  `dirty_worktree`, `no_unmerged_entries` and `no_active_operation` describe
  the [state at admission](../usage.md#when-git-ez-cannot-start). The last
  code refers to the requested operation. Inspect the current worktree
  before acting on a saved report.

The compact report omits detailed prompts, repository contents and tool payloads.
It can still identify the worktree, so review it before publishing. Use the
synthetic examples for [native success](examples/native-success.json),
[assisted success](examples/llm-success.json),
[resolution failure](examples/resolution-failure.json),
[provider failure](examples/provider-failure.json),
[interruption](examples/interrupted.json) and [partial usage](examples/partial-usage.json).


When resolution reports that it needs a human decision and assistance cannot
prompt, the execution outcome is `arbitration_required` and the exit code is 1. The schema-4 audit records the
structured request in `arbitrations`, linked to the conflict stop and the
originating analysis or resolution attempt. `resolution.arbitration_requests` counts valid requests by kind
when present. The working tree and index remain in their current state. See the
[example execution summary](examples/arbitration-required.json).

An interactive answer is retained in the corresponding arbitration record as
`response.terminal_user_instruction` with disposition `answered`. Abandoning
the prompt records disposition `abandoned` and an interrupted execution.

## Conflict evidence

Each assisted stop assigns a separate conflict ID to each path. The manifest
records the index stages (1 base, 2 ours, 3 theirs) and a filtered preimage
digest. Before resolution, `conflicts/conflict-NNNN.diff` contains the observed marker
blocks or a comparison of the two stages for a markerless conflict. When
the selected proposal covers all blocks, its unified diff against the observed
file replaces the excerpt. Otherwise a separate `conflicts/selected-NNNN.diff` preserves
the comparison. Selection alone does not establish staging or integration.

Human edits link to the previous review through `parent_review_id`. An edited
revision has no model assessment, even if only a supporting file changed.
The interactive warning about low confidence refers to the original proposal.

A verified index entry includes its mode and blob ID. A verified deletion
has an explicit JSON `null` in `index_entry` or `integrated_entry`.
An absent field alone does not establish a deletion.
For a verified merge, cherry-pick or revert, compare it with the recorded
commit entry. A difference may have an additional integration diff. A rebase
can advance several commits at once, so an advanced stop does not identify
the final tip as its resolution. Standalone resolve and stash conflict
resolution do not publish resolution commits. An audit warning at 80% of
either export limit leaves Git's result unchanged.

Each decision is stored once in the proposal's `decision.json`.
Both audit views verify `decision_sha256` before displaying a score.

The decision's optional `conflicts` array maps each conflict ID at a stop to
a declared strategy, rationale, confidence and risks. An absent array means
only a proposal score is available. The automatic threshold still applies to
the proposal. A local score is neither a test result nor a calibrated probability.

Session records carry stop, phase and review or analysis identifiers. Pair
tool events by session and `action_id`, then shell streams by `command_id`.
A request can store null placeholders for repeated messages and a separate
`data.message_refs_v1` map keyed by zero-based position. Each entry points to
the original filtered message in the same session by sequence, index and
SHA-256 of its compact JSON. Inspect expands these references within a bounded
budget. A missing source is incomplete evidence. Provider requests are unchanged.
