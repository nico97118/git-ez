# Audit observability implementation report

Initial implementation on `feature/audit-observability`, based on local `main` at
`9ae15d5`. Implementation commit: `4ef6097fb6d9c42686b30237b9726cf6e1b9a215`.
Final qualification results are recorded below; the documentation-only follow-up
commit is identified in the delivery message. No merge, remote publication, benchmark changes or real
model calls are part of this change.

## Assessment and decisions

The existing journal is a schema-4 LLM intervention audit with atomic JSON
publication, held directory identities, credential filtering, mandatory proposal
evidence, optional diagnostic streams and transient engine safety storage.
`Journal.Promote` publishes only when assistance begins. There is no independent
audit activation configuration or persistent whole-operation/session manager.

The application owns configuration and terminal reporting. The CLI maps errors
to final exit codes, including its noninteractive cancellation compatibility
exception. The engine owns conflict stops, review cycles, staging, configured
checks, continuation and verified integration completion. The resolver interface
exposes proposal generation and evidence retention, not Git control. The adapter
owns Genkit initialization and the existing context-local model observer, native
provider transport, tool loops and upstream context compression.

Reusable observations before this change included resolver call counts, per-file
conflict records with stop IDs, review decisions, session model/tool counts,
validation outcomes and engine integration result. They lacked one public
invocation summary, authoritative usage aggregation, field-specific coverage and
an exit-aware finalization boundary. Native rerere can bypass an engine stop;
its exact reuse count cannot be recovered reliably without changing Git behavior.
Native continuation deliberately leaves the user's existing stop with Git first.

The implementation therefore:

* Adds `execution_summary` to the existing manifest publication allowlist, with
  independent public version 1 and schema-4 outer compatibility.
* Places the small execution-scoped collector in `internal/journal`, propagated
  by context across sessions. There is no global metrics registry or event bus.
  Concurrent model observations use a mutex; synchronous engine counters remain
  owned by the engine. No persisted-event parsing is used for aggregation.
* Extends engine finalization to retain the actual controlled engine outcome,
  including its existing CLI cancellation exit-code mapping. It keeps the lock
  through publication and best-effort failure correction. Cleanup uncertainty,
  required evidence and diagnostic loss handling remain in their existing paths.
* Counts explicit engine actions rather than instrumenting control decisions.
  Only confirmed native advancement/completion credits an assisted conflict.
* Delegates model action identity, nested-call coverage and final usage delivery
  to the pinned Genkit observer. Its span lifetime supplies monotonic duration.
  Generation aggregate usage is not added a second time.
* Wraps established error provenance without changing diagnostic text, underlying
  errors, retry limits, tool execution or process exit policy. Unknown failures
  stay unknown. Provider code ambiguities are preserved explicitly.
* Preserves native-only and early-failure non-persistence. This is the principal
  coverage limitation, rather than a second execution reporting mechanism.

A synthetic failed-model test establishes that pinned Genkit discards a model
response returned alongside an error before observer delivery; those tokens
remain unavailable. The collector retains a delivered failed-call subtotal.

Genkit remains **v1.14.0**, openai-go remains **v1.8.2**. No production dependency
or license change is introduced. JSON Schema tests reuse the existing transitive
`gojsonschema` test dependency. Production aggregation uses the standard library.

## Components and public contract

| Component | Change |
| --- | --- |
| `internal/journal/summary.go` | Public value structures, availability, execution timing, safe classification and model aggregation |
| `internal/journal/journal_unix.go` | Existing `run.json` allowlist gains the final summary |
| `internal/engine/observability.go` | Final exit mapping and decision-validation observations |
| `internal/engine/{engine,integration,proposal,review,continuation}.go` | Controlled finalization, stop/attempt/check/review observations and confirmed origins |
| `internal/agent/observability.go` | Context-local upstream observer wrapper and typed provider/transport attribution |
| `internal/agent/{session,provider}.go` | Attach observer, count explicit generation entry, preserve transport error cause |
| `internal/application/application.go`, `cmd/git-ez/main.go` | Start invocation observation and pass linked version |
| `internal/git/version.go` | Return the already-queried supported Git version; preserve old check API |
| New and extended journal/agent/engine tests | Contract, concurrency, nested calls, usage, error boundaries, Git/review/check/continuation outcomes |
| `docs/audit/` | Public schema, six examples, semantics, consumer guide and this report |

The exact schema is [execution-summary-v1.schema.json](execution-summary-v1.schema.json).
It describes `schema_version`, `execution_id`, versions, operation, configured
model metadata, timing, outcome, conflicts, resolution, executable validation,
engine decision validation and LLM observation. Nullable metrics are explicit.
Future optional fields are allowed. The [contract guide](execution-summary.md)
defines counters and completeness; [examples](examples/llm-success.json) are
synthetic and validated, never private execution evidence.

## Metric availability matrix

All persisted rows below are conditional on promotion of the existing audit and
controlled finalization. “Complete” is relative to the documented observation
boundary, never a guarantee about unobservable provider/backend behavior.

| Requested metric | Source | Providers / paths | Coverage and limitations |
| --- | --- | --- | --- |
| Invocation ID | Existing journal ID | Retained interventions | Complete; no persistent cross-invocation session ID |
| git-ez version | Linked CLI version | Production CLI | Complete; nullable when embedding omits version |
| Git version | Existing compatibility check | All engine integrations | Complete without an extra Git command |
| Operation / continuation / interactive | Engine request | merge, rebase, cherry-pick, assisted rebase continuation | Complete for retained invocation |
| Start / end / duration | Application/engine and monotonic clock | Retained invocation | Excludes process startup, terminal rendering and final persistence write |
| Status / integration completion | Existing engine result, error | Retained invocation | Independent fields; no successful-integration inference from proposals |
| Exit code | Existing domain mapping / native result | Retained invocation | Existing 1/2/130 semantics preserved; disk errors can prevent correction |
| Failure category / code / stage | Typed errors and known call boundaries | Covered SDK, transport, engine, check and cancellation paths | Unknown where provenance is lost; no error text parsing |
| Retryability | No authoritative existing policy metadata | All | Unavailable/null, not inferred from HTTP status |
| Conflict encounters | Observed unmerged-index integration stops | Engine-handled stops | Complete at boundary; native rerere may bypass it |
| Conflicted files | Distinct path count per observed stop | Engine-handled stops | Repeated path at another stop counted again |
| Assisted resolutions | Verified new replay stop or completion | Assisted engine flow | No credit merely for proposal/acceptance; unresolved until confirmation |
| Rerere resolutions | No exact observation source | Native rerere | Unavailable/null; native behavior unchanged |
| Manual / other / unknown origins | No exact origin evidence | Native continuation and other native handling | Other metric unavailable/null; manual never inferred |
| Unresolved encounters | Observed stops minus confirmed assisted stops | Retained invocation | Includes unfinished accepted proposal; not a repository-wide conflict count |
| Total / initial attempts | Actual resolver entries | All engine resolver paths | Complete; tool turns do not add attempts |
| Automatic retries | Existing failed-check retry transition | Interactive review | Complete for requested retry transitions; no provider retry inference |
| User-requested revisions | Explicit feedback transition | Interactive review | Complete; requested transition may outlive the next cycle |
| Validation-driven revisions | Same existing check-retry transition | Interactive review | Overlaps automatic retries intentionally |
| Accepted / rejected proposals | Stage confirmation / explicit revision and retry decisions | Automatic and interactive proposals | Failed generation and quit are not rejection counts |
| Invalid proposals | Engine decision validation failure | Resolver decisions reaching engine validation | Narrow scope; not every Genkit schema/tool failure |
| Internal validation | Engine decision rationale/confidence validator | Both review modes | Narrow complete counter; safety guards/tool schemas are not aggregated |
| Configured check executions / passed / failed / interrupted / timed out | Existing started process result | Proposal and post-integration checks | Complete; no command/arguments/output exported |
| Generation calls | Explicit adapter `genkit.Generate` entry | OpenAI-compatible and native Ollama | Complete top-level entries; nested compression is model usage, not a new top-level entry |
| Model calls / failed calls | Genkit context observer | Tool loops, nested/auxiliary actions, failed actions | Complete observed synchronous actions; not HTTP request count |
| Provider HTTP retries | Not exposed by model observer | SDK/provider internals | Unavailable; existing OpenAI SDK retries disabled already |
| Input tokens | Per-action Genkit usage | Compatible adapter and Ollama | Positive authoritative subtotals; zero/absence ambiguous |
| Output tokens | Per-action Genkit usage | Compatible adapter and Ollama | Separate reasoning excluded where provider reports it separately |
| Total tokens | Per-action Genkit usage | Compatible adapter and Ollama | Upstream provider total or Genkit fallback; not recalculated locally |
| Reasoning tokens | Genkit ThoughtsTokens | Compatible providers supplying distinct counts | Positive subtotal; native Ollama separate reasoning unavailable |
| Cached input / cache writes | Genkit usage | Compatible metadata; Ollama cache input where present | Field-specific positive subtotal; cache remains included in input |
| Usage on failed calls | Final model response if retained by Genkit | Model actions returning reliable partial usage | Included when delivered; upstream error paths may discard partial metadata |
| Streaming usage | Single final model observer callback | Genkit model action | No chunk counting; no cumulative chunk re-addition |
| Model duration | Observer action span | All observed models | Sum of per-action rounded durations; overlaps may exceed wall time |
| Provider cost / currency / source | No compatible structured currency/source at chosen boundary | Including OpenRouter-compatible routing | Unavailable/null; Custom cost scalar alone is insufficient for safe aggregation |
| Configured model/provider/capacity/output limit | Selected configuration | Both production adapters | Configuration only; explicit-vs-default provenance not retained upstream |
| Temperature / seed / arbitrary parameters | No safe uniform configuration provenance | Provider-specific request options | Omitted; no raw config export |
| Model identities | Observed Genkit model action names | Including auxiliary/multiple model actions | First-observed identities, not independently verified routed backend names |
| Usage per model identity | Not separately aggregated | Multiple action identities | Omitted to keep one authoritative accounting aggregate |
| Local execution billing applicability | No reliable backend billing identity | Local endpoint may proxy cloud | Unavailable; locality does not prove zero cost |
| Native-only / pre-admission summary | Existing policy retains no audit | Clean integrations, manual/native continuation, early errors | No persisted summary; consumers record missing/unavailable |

## Qualification and compatibility

The new deterministic tests cover public schema/version/types/nulls, example
validation, known zero vs unavailable usage, field-specific partial subtotals,
concurrent observations, synthetic nested model identities, streaming, upstream
aggregate usage without duplication, production tool loops for both providers,
HTTP authentication/authorization/rate-or-quota/service failures and typed
network/timeout/invalid-output attribution. Existing compression qualification now
asserts that every nested provider turn contributes once to observed token totals.

Real Git scenarios cover successful and failed merge/rebase/cherry-pick, user quit,
cancellation, explicit revision, validation retry, multi-stop rebase, native Git
failure after accepted staging, failure after completed integration, supported
native-to-assisted continuation and native-only no-artifact behavior. Existing
regression tests continue to own rerere, process cleanup, lock ownership, Git
history, terminal output and the approved lexical/no-follow deviation.

A synthetic plain/observed generation comparison checks identical model requests,
responses and invocation count. This is not a claim that exhaustive repository
behavior equivalence has been proven by a new parallel harness. No harness,
provider client, prompts, context construction, model selection, retry policy or
Git commands are added or changed to collect metrics. Error wrappers preserve
original diagnostics and error identities. The only Git metadata refactor reuses
the existing version command.

Qualification platform: native **darwin/arm64**, Go **1.27.4**, Git **2.51.0**.
The implementation remains compatible with the documented Git 2.38 minimum;
this task does not independently rerun every historical Git-version qualification.

| Check | Result |
| --- | --- |
| gofmt on changed Go sources | PASS |
| `go vet ./...` | PASS |
| `go mod verify` | PASS |
| `CGO_ENABLED=0 go test ./...` on implementation commit | PASS; 261.685 s |
| `CGO_ENABLED=1 go test -race ./...` on implementation commit | PASS; 356.610 s; no race detected |
| `scripts/build.py` all six supported targets | PASS; 31 linked external modules per target |
| `scripts/check-audit.py` on native built CLI | PASS; 14 cases, zero failures |
| `git diff --check` | PASS |

Build results establish compilation for linux/freebsd/darwin on amd64/arm64;
they do not establish native execution on all those systems. Build enumeration
emitted a sandbox module-stat-cache write warning after successful compilation;
the script still completed successfully. Its incidental go.sum graph-enumeration
additions were removed, retaining the original dependency files.

During development, the first full run exposed an overly strict equivalence test
that compared Genkit's per-call latency. The comparison now excludes that timing
field while retaining identical request, content, usage and invocation checks.
Another run exposed the false assumption that a partial failed model response
reaches Genkit's observer. The regression now verifies the observed upstream
loss and unavailable accounting instead. Both corrected cases pass in isolation;
the final complete runs in the table supersede those development failures.
Initial sandbox runs could not write the default Go cache, then failed to bind
local fixture ports. These were environment restrictions; subsequent qualification
uses a temporary cache and authorized local test execution. They are not hidden
as product-test successes.

## Security review

The requested review used the `security-best-practices` skill. Its installed
reference set contains no matching Go/Genkit CLI guide; this review therefore
uses direct source/data-flow inspection, not a framework-specific certification.
Scope is the newly introduced metadata contract and error propagation.

No high-severity finding remains in that scope. At
`internal/journal/summary.go:16` and `:27`, public structures contain only allowlisted scalar
metadata and typed counters; `Classify` at `internal/journal/summary.go:228` does not copy exception messages. At
`internal/agent/observability.go:35`, `usageValues` copies only six numeric usage
fields and action identity. Raw provider objects, configuration options and
custom metadata are not copied. At `internal/journal/journal_unix.go:267`, the summary
uses the existing publication/filtering paths and existing directory checks.
Confidentiality tests include exception text that must not appear in serialization.
The conclusion is bounded to these changes; detailed pre-existing evidence remains
confidential and this is not a repository-wide security audit.

## Deviations and remaining limits

The implementation deliberately prioritizes reliable observations and existing
policy over exhaustive metrics. Native-only/early errors remain unretained; exact
rerere/manual origin, effective backend settings, explicit/default parameter
provenance, field presence for upstream zero tokens, per-model usage breakdown,
provider retry counts, compatible billing metadata and exhaustive internal safety
validation counts are not claimed. Some provider/Git failures lack retained typed
provenance and remain unknown. Hard termination and storage failure can leave
incomplete evidence. All of these are consumer-visible limitations, not zeros.

An external benchmark can follow the exact isolation/snapshot/import procedure in
[the contract guide](execution-summary.md#activation-retention-and-discovery).
It must keep campaign statistics, functional scoring and cost analysis outside
this repository. In particular it cannot treat lack of a native-only audit as
zero model usage unless it has independent evidence for that conclusion.


The original qualification ran against implementation commit `4ef6097`; the follow-up
changes only these documentation files. No hosted CI result is claimed. All
qualification model interactions were deterministic fixtures or synthetic Genkit
models; real model requests and paid API requests were both **zero**.


## Rebase qualification, 2026-11-29

The branch was rebased onto `main` at `b5781da`. The implementation is now
`98a9634`; references to `4ef6097` and the original base above describe the initial
qualification before this rebase. Conflicts were resolved by preserving main's
terminal reporting, progress shutdown and review assertions alongside the audit
observations. The existing `resolveAttempt` reporting wrapper remains in use.

Targeted engine/application/adapter regressions passed before the complete suites.
`gofmt`, `go vet ./...`, `go mod verify`, all six builds and all 14 offline audit
smoke cases passed. The full no-CGO suite passed in **362.683 s**.
The full native race suite passed in **420.200 s**, with no race detected.

The source implementation was unchanged during these qualification runs; the
follow-up changes are documentation only. No real model, paid API or hosted CI
qualification was invoked, and the rebased branch was not force-pushed.
