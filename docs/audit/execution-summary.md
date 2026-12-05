# Execution observability

Integrations and standalone resolution save a compact execution report for
each dispatched invocation in a usable repository, including native-only
operations and controlled failures. The report is local to the worktree’s administrative Git
directory at `ez/audits/<run-id>/report.json`. Native-only operations have only
this report. Admitted LLM interventions also retain `run.json` and their
evidence in the same directory. The detailed manifest remains schema 4.

Moving a linked worktree with Git preserves its reports. Removing its Git
metadata removes its local history. Export the JSON before deleting the
worktree if the pipeline needs to retain it.

## Consultation and CI

- `git ez audit` and `git ez audit show` select the most recently finalized compact
  report for the current worktree, ordered by finish time with the run ID as a
  tie-breaker. This selection can change between calls.
- `git ez audit show <full-id> --format=json` reads one report from the current worktree’s
  Git directory by exact ID and writes a single JSON document to stdout.
  `--repo` selects the repository or worktree. `--path` opens detailed
  evidence in text format. `audit list` lists saved operations for
  that worktree, including native reports and detailed interventions. The former `ez/runs` directory is outside normal audit
  discovery. Existing records there are left in place.
- `--run-id-file <path>` publishes the exact full ID and a newline to a new
  file after saving the report, including on integration failure. Use a fresh
  path per invocation. The file is never
  replaced. Git output, validation output and the operation exit code retain
  their meanings. Missing ID or report means data is unavailable. Invalid CLI
  syntax, an unusable repository, abrupt termination and storage failure can
  prevent publication. Reporting failures emit a warning.

```sh
report_dir=$(mktemp -d)
status=0
git ez merge topic --run-id-file "$report_dir/id" --check 'make test' || status=$?
if test -s "$report_dir/id"; then
    git ez audit show "$(cat "$report_dir/id")" --format=json > "$report_dir/report.json"
fi
exit "$status"
```

The [report schema](execution-report-v1.schema.json) defines the top-level
contract. Its `execution_summary` follows the independent
[summary schema](execution-summary-v1.schema.json) version 1. Consumers should
ignore unknown fields and keep the actual process exit code. The detailed audit
may contain confidential evidence.

- `audit_path` points to the detailed `run.json` or is null.
- `result_oid` records the resulting commit when available. A final check may
  fail after Git completes integration.
- `active_integration` and `unmerged_paths` are observations made while holding
  the checkout lock. Null means the state could not be established. Unmerged
  paths still need resolution, and active Git state may require continuation
  even with zero unmerged paths.
- `final_validation` tracks the final user check independently of proposal
  checks. Its states are `not_requested`, `not_reached`, `not_started`,
  `passed`, `failed`, `timed_out` and `interrupted`.

The remainder documents the metrics, including the copy in the detailed audit.
Compact report finalization records the dispatched command status independently
of Git integration completion. For example, `resolve` can succeed after staging
the resolution while leaving continuation to the caller.

## Export and offline consultation

`git ez audit export [<full-id>] --output result.audit` creates a ZIP-compressed
snapshot of a finalized audit. With no ID it selects the worktree’s latest
finalized audit. With no output path it creates `<id>.audit` in the current
directory. Existing files are protected from replacement.

Run `git ez audit show --path result.audit` from any directory. Use
`--format=json` for the final report or `--verbose` for the detailed evidence
when present. In archive JSON, `audit_path` is relative to the archive root.
An archive includes the detailed evidence and may contain sensitive project
data. Exports and reads are limited to 10,000 files and 256 MiB of expanded data.

## Metadata, timing and outcomes

`operation` records merge, rebase, cherry-pick or resolve, plus continuation and
interactive mode.
`git_ez_version` comes from the linked CLI version (null for an embedding that did
not supply it). `git_version` reuses the already required compatibility check;
there is no additional metadata Git command. Model metadata records the selected
configuration: provider, model, configured context capacity and maximum output
capacity. These are application configuration values, which may be defaults;
they are not a claim about effective server-side settings. Temperature, seed,
arbitrary request options, endpoint and routed backend identity are not exported.
`llm.models` lists observed Genkit action identities in first-observed order.
These identities are not independently verified server backend identities.

Start is application integration dispatch, before repository/configuration loading
(or engine invocation for direct engine embeddings). Finish is controlled engine
finalization after validation and verification. Monotonic duration measures that
interval in milliseconds, excluding terminal rendering, process startup/exit and
the final persistence write itself. UTC timestamps use RFC 3339. Invocation scope
never spans a later independent CLI continuation.

`outcome.status` is success, failed or interrupted. `integration_completed` comes
from the existing verified engine result independently of that status. A completed
integration can subsequently fail validation. A generated/accepted/staged proposal
is not an integrated result. Quit has status interrupted, unfinished integration,
and the existing exit code 1. Cancellation preserves existing codes: 1 for initial
noninteractive assisted integration, 130 for manual resolve, interactive or
continuation cancellation.
No new exit code is introduced. Native foreground status retains its existing
precedence.

The summary is finalized while the checkout lock is held. A close failure of that
lock causes a best-effort summary correction. Publication failure is still fatal
under the existing policy; it never repeats or reverts Git. A visible file can be
the last successful write if storage prevents correction. Consumers must preserve
the actual observed process exit code rather than trust stale on-disk success.
No finalization guarantee exists after SIGKILL, a panic, power loss or OS/storage
failure. Panic evidence may retain the legacy failed state without a summary.

## Counters

* `conflicts.encountered` counts distinct **engine-observed unmerged-index stops**,
  not files. `files` sums distinct conflicted paths at each such stop; the same
  path at successive rebase commits counts again. Retries do not create stops.
  A resumed rebase counts only the new stop reached after native Git continuation
  has positively advanced. The pre-existing manually owned stop is not counted.
* `resolved_by_llm` requires successful assistance followed by native completion
  or verified advancement to another stop for integration commands. For
  `resolve`, it requires successful staging and verification that no unmerged
  entries remain. The caller retains responsibility for any subsequent Git
  operation, and `integration_completed` stays false. `unresolved` counts
  observed stops without confirmation at the applicable boundary. These counters
  reflect stops observed by the engine. Native rerere may skip the unmerged
  boundary entirely. `resolved_by_rerere` and `resolved_by_other` are unavailable
  and appear as null.
* `resolution.attempts` counts actual engine `Resolver.Resolve` entries.
  `initial_attempts` counts the first entry per stop. `automatic_retries` counts
  validation-triggered retry transitions; `validation_driven_revisions` currently
  overlaps that counter exactly. `user_requested_revisions` counts explicit
  feedback/revision transitions. These count requests even if the next cycle
  cannot start; they need not sum to `attempts` after an interruption.
* `accepted_proposals` counts proposals successfully staged after admission and
  evidence checks. `rejected_proposals` counts explicit user revision and automatic
  check-retry decisions. Quit, failed generation and low confidence are not
  rejections. `invalid_proposals` counts decisions rejected by engine decision
  validation, not every malformed tool result Genkit handles internally.
* `decision_validation` counts engine validation of decision rationale/confidence
  before proposal admission. It is a deliberately narrow internal-validation
  metric, not a count of all safety guards, filesystem checks or tool schemas.
* `validation` counts started user-configured executable checks, including each
  interactive proposal check and the final integrated-result check. Passed,
  failed, interrupted and timed_out are mutually exclusive execution outcomes.
  A command that never starts is not an execution. No command/arguments/output
  enters the public summary. No additional check is run for instrumentation.

## Genkit observation and token semantics

Pinned Genkit **v1.14.0** provides context-local `ai/exp.Observer.ModelDone`,
including nested model actions, tool-loop turns, compression and failed calls.
The adapter wraps this upstream observer only to measure monotonic action elapsed
time. It observes model actions, not exact HTTP request counts. Provider SDK
internal retries are not individually observable. The existing OpenAI SDK route
already uses `WithMaxRetries(0)`; instrumentation does not change that policy.

`generation_calls` counts the adapter's explicit top-level `genkit.Generate`
entries, one per resolver session that reaches generation. Nested framework
compression does not add to this counter but does add model actions and usage.
`model_calls` counts each observer completion once, successful or failed.
`failed_model_calls` is the subset with a non-nil model action error. Hooks that
supply a response without running a model action are not model invocations.
The observer covers streaming completion once, not individual chunks.

`llm.duration_ms` sums individual action durations truncated to milliseconds.
It includes provider execution within the action, excludes tool execution outside
it, and can exceed wall time when actions overlap. It is neither HTTP-only
latency nor a subtraction from whole-execution time.

Only per-action `Response.Usage` is aggregated. Genkit's `TotalUsage` already
aggregates nested calls, so adding it would double count; it is deliberately
ignored. Positive usage returned alongside an action error is retained if Genkit
makes it available. Failed calls without responses contribute no invented usage.
Genkit/provider error paths may discard partial responses before observation.
A synthetic model returning a response plus an error confirms that pinned
Genkit discards that response before the observer; usage then remains unavailable.
The collector still retains usage if an observation actually delivers it alongside
a failure, as exercised independently by its aggregation test.

Each usage field is a `{status, value, calls}` aggregate. `calls` counts model
observations supplying a positive authoritative value for that field:

* complete: all observed model actions supplied unambiguous values;
* partial: `value` is the known subtotal from some actions;
* unavailable: no unambiguous value, `value: null`;
* not_applicable: reserved for metrics that do not apply.

With zero model calls, all token fields are known zero, complete, with zero
contributing calls. With model calls, **zero upstream numeric values are treated
as ambiguous**, since Genkit's value fields lose absent-vs-zero presence. Even a
real reported zero cannot be certified from that boundary. Availability is
field-specific; complete input tokens do not imply known reasoning/cache usage.
There are no local token estimates or tokenizers.

Genkit's token conventions are preserved:

* Input includes cached input and cache writes; neither is added again.
* Output excludes separately reported `ThoughtsTokens`. Providers that do not
  separate reasoning include it in output. Reasoning content is never recorded
  in the public summary.
* Total is Genkit's supplied provider total or its upstream fallback
  input + output + separate thoughts. git-ez does not recompute it.
* Ollama `eval_count` includes thinking without a separate count; reasoning is
  unavailable. Native input/cache counts follow Genkit's Ollama conversion.
* OpenAI-compatible conversion separates reported reasoning from completion
  where applicable and preserves provider totals and cache counts. No independent
  provider normalization is introduced by git-ez.

## Provider costs and failures

Cost amount/currency/source are null with status unavailable. Genkit's compatible
adapter can preserve an OpenRouter `usage.cost` scalar in `Usage.Custom`, but
there is no structured currency or universal billing-source identity at this
boundary. This implementation does not sum amounts with unestablished currency,
query billing endpoints or infer cost from token prices. A local endpoint may
also proxy a billed backend; no zero-cost or not-applicable claim is inferred
from its hostname. There is no financial-accounting guarantee.

Failure metadata contains category, code, stage and nullable retryable. It never
contains exception text. The following are established classifications:

| Observation | Category | Code |
| --- | --- | --- |
| Cancellation via errors.Is | interruption | canceled |
| Explicit review quit | interruption | user_quit |
| Existing configuration kind | configuration | unknown |
| Unattributed audit/cleanup kind | internal | unknown |
| Structured OpenAI SDK HTTP 401 / 403 | provider | authentication_failed / authorization_failed |
| Structured SDK 404 | provider | resource_not_found |
| Structured SDK 429 | provider | rate_or_quota_limited |
| Structured SDK 503 | provider | service_unavailable |
| Other structured SDK HTTP failure | provider | unknown |
| Provider transport failure / typed network timeout | provider | network_error / timeout |
| Genkit typed invalid output | resolution | invalid_model_output |
| No verified finish / invalid engine decision | resolution | no_verified_proposal / invalid_decision |
| Failed engine native command/commit step | git | command_failed |
| Configured check failure / timeout / execution error | validation | check_failed / check_timeout / check_execution_failed |
| Unattributable error | unknown | unknown |

404 does not prove a model is missing; 429 does not distinguish quota from rate
limits. No arbitrary text matching resolves that ambiguity. Ollama errors without
structured retained provenance may remain unknown. Retryability is always null:
HTTP status alone does not establish whether retrying this integration is safe.
Admission failures before the detailed audit lifecycle can appear in the compact report.
Cancellation takes precedence; otherwise explicit boundary attribution precedes
configuration/audit/cleanup fallback. Joined errors can carry several causes; the
summary retains the first attributed cause, not a list of diagnostic exceptions.

## Confidentiality and examples

The summary allowlists types and scalar metadata. It excludes API keys, endpoint
URLs, headers, raw configuration, error messages, repository content, prompts,
responses, reasoning content, command arguments and tool payloads. Existing
confidential detailed LLM evidence is neither expanded nor made public by this
contract. Audit storage is local and shared writable storage is not authenticated
proof. Consumers should extract only `execution_summary`, not publish `run.json`
wholesale.

Representative synthetic summaries:

* [Native success](examples/native-success.json).
* [LLM-assisted success](examples/llm-success.json).
* [Resolution failure](examples/resolution-failure.json).
* [Provider failure](examples/provider-failure.json).
* [Interrupted integration](examples/interrupted.json).
* [Partial usage](examples/partial-usage.json).

See the [implementation report and availability matrix](implementation-report.md)
for qualification and remaining coverage limits.

## Detailed agent evidence

Each `agent-*/events.jsonl` contains UTF-8 JSON records with a one-based
`sequence`, UTC `at` timestamp, `event` name and `data` payload. Analysis
decisions are stored in `analysis-<stop-id>.jsonl`, with one record per attempt
and explicit `stop_id` and `attempt` fields.

Within a session, `command_started` and `command_finished` share a numeric
`command_id`. The start identifies the command and its working directory. The
finish records the timeout, elapsed time and captured streams. It includes an
exit status when the process started and cleanup was confirmed.
A nonempty stream has a `stdout` or `stderr` object with a session-relative
`file`, zero-based byte `offset` and byte `length`. Read exactly that many
bytes from the indicated offset. The files are raw filtered bytes and may
contain non-UTF-8 data. An omitted stream has no captured bytes.
`stdout_complete` and `stderr_complete` distinguish complete captures from
incomplete process output. Model-facing previews are limited separately.

Oversized tool responses share an optional `tool-results.jsonl` file. A
`tool_artifact` event maps the artifact name to a byte range in that file,
including the record's terminating newline. The artifact names passed to the
model are handles, while ranges in the audit use actual file names.

Use only newline-terminated event records. An interrupted write can leave a
partial final record or bytes beyond the last published output range. A start
without a corresponding finish records an incomplete command. Archive export
preserves the relative paths and byte ranges, and the archive can be opened
directly with `git ez audit show --path`.
