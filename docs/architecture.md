# Architecture

`cmd/git-ez` delegates parsing/application coordination to `internal/cli` and
`internal/application`. `internal/engine` owns native Git admission, immutable
selection, locks, review, validation, staging, continuation and publication.
`internal/resolver` is a framework-independent proposal boundary. A resolver
investigates and proposes edits; it cannot own Git lifecycle.

The application supplies a resolver factory. The engine creates the resolver
on the first assisted stop using the effective configuration for the run.
Analysis and subsequent revisions share that resolver. Native continuation
can complete without constructing a model adapter. Each execution owns its
configuration. A late load for an existing conflict cannot change the
configuration of a later invocation. The CLI reconstructs continuation
arguments from reusable options and omits the previous run's ID file.

The integration commands and `git ez resolve` share proposal generation,
review, evidence checks and staging. Integrations establish a native conflict
stop and verify continuation. Manual resolution admits an existing unmerged
index and checks the current HEAD, branch and operation metadata around the
proposal. On success it returns control with the resolution staged.

Automatic and interactive approval share the same staging path. It checks
the admitted Git state and captured proposal evidence before staging, then
verifies the resulting index and operation metadata before continuation.
On cancellation during `git add` or `git update-index`, the process runner
sends SIGINT to the direct Git child so Git can release its own index lock.
After one second it falls back to forced termination. This does not change
process-group cleanup for managed checks or agent commands.

The engine owns the staging checks. The active interaction selects the inspection
data it needs. `internal/review` handles paging and rendering through a read
handle supplied by the engine. `internal/terminal` formats progress and
diagnostics. Both consume the result of the configured check directly.

`internal/agent` delegates generic iteration, tool calling, filesystem tools and
context management to Genkit. Experimental compression is isolated there. The
native threshold is configured context capacity minus output reservation;
permanent policy and authoritative mission remain anchored. Nested summarization
requests count against the actual model-request policy. There is no custom token
estimator, byte/token conversion or compression algorithm.

Genkit's `SoftToolErrors` middleware returns an unknown tool error to the
model alongside the results of valid calls in the same response. Each result
keeps its call identity. The unknown call consumes budget without running a
command. The model can correct it within the same attempt. An invalid human
arbitration request or a failure to inspect Git state still stops the attempt.

The adapter separates HTTP exchange from message conversion. The protocol
restores provider fields and reads usage and tool identities from the wire.
The transport checks the destination, applies credentials and bounds the
response. A single request budget spans the attempt, including compression
and recovery. Recovery consumes each context rejection once and lowers
Genkit's input trigger only when there is history to retry.

Three compatibility corrections remain isolated in the adapter:

* Genkit's pinned native Ollama converter flattens reasoning into visible content;
  preserve separate native `thinking` and `content` fields.
* It joins batched tool results into one unnamed message; preserve independent
  named native tool-result messages.
* Filesystem writes update a cache entry with zero offset. A default reread can
  incorrectly refer to stale content. Invoke the equivalent first-line offset one
  on native reads, leaving Genkit responsible for actual IO, caching and slicing.
  Original model arguments and the effective adaptation remain separately audited.

Remove a workaround only when a published framework release corrects its cause
and the corresponding protocol/freshness regressions pass without it. Do not fork
a second generic harness or tune prompts to compensate for one weak model.

`internal/process` manages child processes. Uncertain cleanup stops assistance
before any retry or staging. Stopping leaves the current worktree and index
in place.

`internal/journal` separates transient engine safety checkpoints from
atomic schema-4 LLM evidence. A private checkpoint stores only its scope, ID
and status. Each atomic write still checks directory ownership and storage
availability. The engine keeps Git options and the replay plan in memory.
Sequence captures remain separate and retain their verification checks.
Native engine command streams are not audit events;
Git commands initiated by the LLM are. Proposed, accepted, staged and integrated
are distinct states. Failed and interrupted attempts remain inspectable. Mandatory
proposal evidence precedes staging. After the stop, the engine verifies captured
hashes, publishes per-file patch references atomically in `files.json`, then
removes redundant copies through the held proposal directory. Revisions
keep access to earlier complete proposals until the conflict stop ends.
Every assisted run starts with the `jsonl-v2` layout. At each closed stop,
the engine consolidates working directories into shared
JSONL streams. The run manifest publishes byte ranges and hashes. The reader
resolves each reference independently so a previous stop can be consolidated
while the current one still has its working files. Repeated configuration and
instructions share records within one run. Large or binary data share files
by digest.
[Proposal storage](audit/execution-summary.md#proposal-storage) describes the
fallback and the scope of each patch.

Interactive and automatic resolution share the same proposal loop. Every
model revision starts a fresh session in the current worktree. The engine
verifies the Git operation, index, paths and file fingerprints before
handing over the previous proposal. The model receives the paths and
feedback. The unmerged index still holds the original conflict versions.
The engine compares each complete proposal with the original stop, so
a supporting edit remains in scope even when a later attempt leaves it
untouched. No revision writes back a saved index or worktree.

The engine captures each proposal before running `--check`, then verifies
the Git state and proposal fingerprints again. The result and diagnostics
belong to that attempt. A failed test can trigger a revision within the
configured budget. Automatic mode stops at the limit. Interactive review
allows an explicit override. A user edit is checked again before review.

Native completion still requires Git integrity checks. No user command runs
between completion and publication of a recorded merge conflict.

The journal publishes linked sessions and reviews in one checkpoint.
The manifest and execution report use the same execution summary. A late
mandatory checkpoint failure updates the outcome while preserving timing.
A review references its filtered decision by digest and its predecessor
by ID. The engine prepares each failed check diagnostic once, including
the instruction for an automatic retry. The journal stores those parts
together outside the manifest. Both audit views verify and read the same
message. Check previews only enter review metadata when a stream was lost.
The manifest writer and reader share a 16 MiB limit per metadata document.
This bounds the JSON materialized by the reader. It does not bound the
combined check streams. Oversized updates fail before replacing the last
readable checkpoint. A separate limit applies to decoded HTTP responses.

Validation output files are optional diagnostics. If storage fails, the
engine warns and retains available redacted previews. The command result
stays unchanged. Metadata and proposal integrity failures remain fatal.

At controlled exit, the application asks `internal/audit` to archive closed
evidence. The external report selects the committed layout. Archive
publication and report publication both precede cleanup. The report alone
supports discovery and summary views for archived runs. The direct ZIP
reader validates entry names, types, collisions and size limits. Per-session
offsets address uncompressed bytes in a single Deflate stream. The reader
skips the prefix and authenticates the requested range against the manifest
digest. Large ranges use a second streaming pass to bound memory. A digest
checks consistency within the audit and does not establish its provenance.

Audit reports stream offline through native Git pager conventions. No database,
external observability platform, repository instruction loader, persistent agent
recovery or OS sandbox is provided. The approved lexical/no-follow Git metadata
admission remains deliberate, including legitimate linked-worktree handling.

## Terminal reporting

`internal/terminal` owns serialized, best-effort stderr reporting and one joined
TTY animation at a time. The engine reports at existing conflict, attempt,
proposal and check boundaries; the agent adapter reports at native model/tool
hooks. Reporting returns no policy decisions or errors into the resolution flow.
No event bus, provider-specific renderer or new persistent state is introduced.
The application formats the existing structured result with small presentation
statistics. Review verifies the hashes of captured evidence and displays
the model's self-reported confidence. The raw evidence manifests stay in
the journal. Native lifecycle commands mirror their original
streams while preserving the captures used by the engine. See
[terminal behavior](usage.md) for output contracts and timing definitions.

The CLI saves a compact report on controlled exit, including for native-only
operations. A retained LLM intervention also records detailed evidence in the
schema-4 journal. See [audits](audit/execution-summary.md) for the layouts
and the versioned report contract.

## Conflict views

The engine observes stages and conflict blocks before the first agent call.
It binds the selected proposal to the conflict with a review ID and compares
verified stage-zero entries to commit entries when attribution is possible.
The journal retains one conflict patch in the common case. Repeated filtered
messages can refer to an earlier literal in the same session. The audit
reader joins these sources offline and renders one [conflict view](audit/execution-summary.md#follow-one-conflict)
as terminal text or JSON. Storage accounting covers all logical files.
