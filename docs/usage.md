# Using git-ez

Run [`git ez setup`](configuration.md#first-setup) in the repository or
`git ez setup --global` for user defaults. Select a provider and type the
model ID. At review, **Edit** lets you change a single setting, including
[Ollama limits and reasoning](configuration.md#ollama). Choose **Save**
to write the settings, then optionally test the connection.
Start new integrations in a clean [worktree](#selecting-a-worktree).

| Task | Example |
| --- | --- |
| Merge a branch into the current branch | `git ez merge main` |
| Replay your commits on another branch | `git ez rebase main` |
| Apply a commit | `git ez cherry-pick COMMIT` |
| Undo a commit | [`git ez revert COMMIT`](#revert-and-stash-pop) |
| Apply the latest stash | [`git ez stash pop`](#revert-and-stash-pop) |
| Resolve conflicts left by Git | [`git ez resolve`](#resolve-an-existing-conflict) |

Git handles the operation. When it needs help, you can
[review a proposal](#conflict-analysis-review-and-checks),
[run a check](#when-does---check-run) or
[answer a question about intent](#when-the-model-asks-for-a-human-decision).
Use `git-ez COMMAND --help` for supported options. Git-ez does not fetch,
push, stash local changes or create worktrees automatically.

## When Git-ez cannot start

Run `git status` in the affected worktree first. A refusal before integration
exits with status 2. Git-ez leaves your changes in place. If another git-ez
invocation holds the checkout lock, wait for it to finish before deciding
whether to continue or abort the operation.

| State | Next step |
| --- | --- |
| Operation in progress | Finish the existing operation before starting another. A paused rebase normally detaches `HEAD`. Stay at that stop. |
| Unmerged index | Review the conflicts, then resolve and stage them manually or use `git ez resolve` for supported text files. |
| Detached `HEAD` outside an operation | Preserve any commits you want to keep on a branch, then switch to the intended local branch. |
| Dirty checkout | Save staged, unstaged and untracked work before retrying. |
| Invalid revision | Check that the target and any `--onto` revision name a commit in this repository. |
| No unmerged entries | Review `git diff --cached`. A resolved operation can still be waiting for continuation. |
| No matching operation | Check the worktree and operation name. Only use `--continue` for an operation Git has left in progress. |

## Resolve an existing conflict

If a native Git command has already stopped, leave the operation in place.
For example, after `git rebase main` stops on a conflict, run:

```sh
git ez resolve
git diff --cached
```

Git-ez stages the accepted resolution and leaves the rebase paused. Review
the staged diff and stage any further edits with `git add`. Then choose how
to continue:

- `git rebase --continue` resumes with native Git. Run `git ez resolve` again
  if you want help at a later conflict.
- `git ez rebase --continue` resumes with Git and offers assistance if it
  can verify that the same rebase has advanced to a new conflicting commit.
  If the stop cannot be identified, Git keeps control. Inspect `git status`
  and resolve the current conflict manually or with `git ez resolve`.

If git-ez reports a change to the rebase branch, base or replay position,
stop and inspect `git status`, `git branch -vv` and `git rebase --show-current-patch`.
Confirm the intended branch and commit before continuing or aborting.
Another Git process or a hook may have changed the operation.

For a merge, use `git merge --continue` after staging. If you stopped during
review, inspect `git status` first. The worktree can contain partial edits.

After staging, `git ez resolve` suggests a native continuation only when
the worktree identifies a single paused operation. This includes
`git cherry-pick --continue`, `git revert --continue` and `git am --continue`.
Review the staged diff first. A conflict can also exist without any operation
to continue, for example after a stash pop.

### If continuation fails

Git handles the current stop when you run `git ez <operation> --continue`.
Git-ez preserves Git's output and exit status. If the command fails, use the
state reported for the worktree.

- **Unmerged paths remain.** Resolve and stage those paths, or run
  `git ez resolve` for supported text conflicts. Review the result before
  trying to continue again.
- **No unmerged paths.** Read Git's error and inspect `git diff --cached`.
  A hook or editor can stop a commit even after every conflict is staged.
  Correct the reported problem before retrying. This also applies if a hook
  rejected a commit after Git-ez staged an approved proposal.

If Git-ez cannot determine the index state, inspect `git status` in the
affected worktree. A new integration refused at startup does not carry its
options over to another operation already in progress.

Avoid changing the same checkout from another terminal or IDE during
assistance. The git-ez lock coordinates git-ez commands only. If another
process resolves a conflict or stages an unrelated file after conflict
discovery, git-ez stops when it detects the changed index. It checks the
staged entries, branch and operation metadata again before handing control
back to Git. A change at that point can leave an approved resolution staged
without a commit. Review `git status`, `git diff --cached` and the current
branch before continuing. These checks cannot prevent another process
from writing during a native Git command.

## Conflict analysis, review and checks

By default, when assistance is needed, git-ez first asks the model to analyze
the current conflict set with read-only tools. The terminal shows the current
rebase position when available, followed by context, strategy, and any uncertainty.

The default, `--ui=auto`, opens rich menus with multiline input on compatible
terminals. Both `auto` and `--ui=rich` fall back to text prompts when standard
input or standard error is redirected, or when `TERM` is unset, empty or
`dumb`. Redirecting standard output alone keeps the menus available.
Use `--ui=plain` for text prompts, for example with a screen reader. The
option applies to one invocation, including `git ez rebase --continue --ui=plain`.

In the **Next step** menu, use Up and Down to select an action and Enter
to confirm. In text mode, type the shortcut and press Enter.

- **Generate proposal** (default) asks the model to edit the files.
- **Provide guidance** (`g` in text mode) lets you add instructions first.
- **Stop assistance** (`q` in text mode) leaves the conflict for native Git.

Submitting empty guidance returns to the menu. If the model needs a
[human decision](#when-the-model-asks-for-a-human-decision), answer its
question before generating a proposal. If analysis fails, choose **Retry
analysis** or **Generate without analysis** (`r` or `p` in text mode).
Both options still need the model. For a [provider error](#provider-errors),
choose **Stop assistance** (`q` in text mode) if you need to change the
configuration. Inspect `git status` before using `git ez resolve` on the
remaining conflicts.

The guidance stays with this conflict set through proposal revisions.
Use `--assume-yes` (`-y`) to skip preliminary analysis and apply eligible
proposals without prompting. Both modes verify the proposal and Git state
before staging and check the resulting index before continuing.

Git-Ez rejects explicit conflict markers such as `<<<<<<< HEAD`, `||||||| base`
and `>>>>>>> topic` anywhere in a proposed file. For lines starting with `=`,
it follows Git's `diff --check` rule. Only added lines with exactly
`conflict-marker-size` equals signs (seven by default) followed by whitespace
or the end of the line count as separators. The comparison uses the index
version from our side of a conflict, or the staged version of a supporting
file. An existing `=======` heading underline can stay. A new `========`
underline passes at the default width, but a new `=======` is ambiguous and
blocks the proposal.

During a rebase, review shows the replay step and commit subject. A conflict
set is one stop in Git's replay. The proposal revision starts at 1 for each
new stop. For example, `Rebase 3/7 · Add timeout · set 1 · rev 2` means the
second proposal at the first conflict, while replaying the third commit.
The total is shown when Git provides it.

Rich review opens on **All files**. Press Enter to view the full diff, or
use Up and Down to select a file. Tab switches between files and actions.
The action list initially selects **Accept** or, when the check failed or
the model confidence is below the configured threshold, **Revise with feedback**.
The `v` shortcut opens the selected diff from either focus. Press `a` to
accept, `r` to request a revision, or `q` to stop assistance. Press `e` on
an existing proposed file to edit a private copy in Git's editor. The review returns to the same
file. Saving changes creates a new proposal revision and reruns the check.
After an edit the review shows the revision, selected file and new check
result. Any confidence warning still refers to the original proposal. If
saved changes cannot be applied, the terminal shows where to find the copy.

Press `c` on a conflicted file to see the two Git patches from the base
to ours and from the base to theirs. During a rebase, ours is the rebased
history and theirs is the commit being replayed. A missing base is shown
explicitly. Quit the pager to return to the same file.

Git's pager settings apply, including `GIT_PAGER`
and `pager.ez`. When the pager is disabled or unavailable, the diff is printed
in the terminal. Acceptance applies to the whole proposal.

Interactive review appears on stderr, including in quiet mode. Both interfaces
show the check result before the model's self-reported confidence and rationale.
The file list marks unmerged paths as `conflict` and extra edits as `supporting`.
The approval action names the full scope, even when
you inspect a single file. For `resolve` and a conflicted `stash pop`, it says
**Stage** because git-ez leaves the changes in the index.

In text mode, type a shortcut and press Enter. Pressing Enter alone at
review never accepts a proposal.
Enter `v` to view the complete proposal diff or `c` to view the context for
all conflicted files. Both use the configured pager and return to a compact
action prompt with the file count, check status and any low-confidence warning.
When the pager is unavailable, the selected view is printed directly.

Below `ez.minConfidence`, the review warns and still allows explicit approval.
With `--assume-yes`, git-ez stops before running `--check` or staging a
proposal below that threshold.

```text
Rebase 3/7 · Add timeout · set 1 · rev 2

Check passed · /bin/sh -c 'make test'
Model: demo-fixture · Reported confidence: 95%

Model summary
Preserved the 30s default and added a TIMEOUT override.

2 files · 1 conflict, 1 supporting change
  src/client.go  +1 -1  conflict
  src/config.go  +3 -0  supporting

[v] View diff  [c] View conflict
[a] Accept both files  [r] Revise  [q] Stop
Choice:
```

In text mode, `a` explicitly accepts even when the check failed.
Choose `r` and describe what to change. The model starts from the proposal
you just reviewed, including any edits you saved in the review. The original
conflict versions remain available in the index. Review the full file list
before accepting, including supporting files added in earlier attempts.

### After an interruption

Stopping assistance leaves the working tree and index in their current
state. Inspect `git status`, `git diff` and `git diff --cached` before
retrying. A file can contain partial edits even if the conflict markers
are gone. If you interrupted a `--check`, run the check yourself on the
reviewed files before staging. Continuing a manually resolved stop does
not rerun that check.

If you interrupt staging, `git ls-files -u` shows which paths still have
unmerged entries. Git may already have written the resolution before
git-ez could verify it. Review `git diff --cached` even if the audit says
`staging_failed`. If Git reports `index.lock`, check for another running
Git command first. Git-ez never removes the lock on your behalf.

- To finish the operation, review the edits, stage the intended resolution
  and run the matching continuation, for example `git ez merge --continue`.
  This starts a new execution. The interrupted run keeps its own audit ID.
- To abandon the operation, save any edits you want to keep first. Use the
  matching native command, for example `git merge --abort`. Aborting can
  discard changes made during resolution.

Only use these commands for an operation Git reports as active. A conflicted
`stash pop` has no continuation or abort command. Inspect `git stash list`
and any restored untracked files. If the index still has unmerged entries,
resolve them in place with `git ez resolve` or stage your edits manually.
Do not pop the same entry again to resume.

### When does `--check` run?

Use `--check` with `merge`, `rebase`, `cherry-pick`, `revert`, `resolve` or
`stash pop`. Git-ez runs one shell command in the worktree root on the
proposed files before staging. The index still contains unmerged entries.
Choose a test that can run in that state and leaves the proposal unchanged.

```sh
git ez rebase main --assume-yes --check 'make test'
```

When git-ez retries a failed check automatically, the model receives a
filtered, bounded diagnostic to revise the proposal. The default
`ez.validationAttempts=3` allows the initial proposal and two retries.
Only exit codes 1 through 125 trigger automatic retries.
Git-ez skips retries for timeouts, launch failures and signals. A shell can
report a child signal as 128 plus its number. Git-ez preserves the exit code
and skips retries even if the command returned that high code deliberately.
With `--assume-yes`, a failed check with no retries left stops the operation.
The proposed edits remain available for inspection.
Interactive review lets you approve despite a failure, request changes or
stop. Feedback starts a fresh budget. Editing a file reruns the check and
returns to review.

Automatic retries also build on the files left by the previous attempt.
For example, if the first proposal adds a helper and the second fixes its
caller, the check runs on both changes. Both are staged on approval unless
the revision removes the helper. Git-ez does not clean up new files between
attempts.

No proposal means no check. This includes clean integrations, conflicts
resolved entirely by Git and manual staging followed by `--continue`.
Only `rebase --continue` accepts `--check`, for proposals at later stops.
Remove `--check` when resuming a merge, cherry-pick or revert. If you want
to test a manual resolution, run the command yourself before continuing.

To run tests once on the completed result, use `git ez rebase main && make test`.
That test runs outside git-ez and cannot prevent `merge --record-conflict`
from publishing the pair. A failed external test leaves the commits in place.

Both plain and rich review show the result, including in quiet mode. The command
appears in the review on success and in the logs on failure. Without `--check`, the review states that no user check was requested.
After a failed check, review displays a short excerpt. Press `l` to open the
command and retained stdout and stderr in Git's pager. By default, `less`
keeps even a short log open. Press `q` in `less` to return to the same file.
Explicit pager options and `LESS` still apply. If the pager is disabled or
unavailable, git-ez prints the logs directly. Scroll up to read them, then
press any key in rich mode or Enter in text mode to return to review.
If input or prompt output is redirected, git-ez prints the logs directly
without paging or pausing. If capture is incomplete, the view shows the
available preview.

Failures offer continuation only after observing an active
matching Git operation. Cleanup uncertainty suppresses automatic recovery advice;
inspect the reported retained state. Unsupported cherry-pick and revert sequences receive
native Git advice only. Audit paths appear only for retained audits.

### When the model asks for a human decision

If the resolver identifies incompatible branch intentions or a missing decision
that blocks resolution, interactive assistance asks a question. During a
rebase, **Ours** describes the rebased history and **Theirs** describes the
commit being replayed. Select a listed option or enter an instruction.
The model continues its current session, and
its partial edits remain available. A decision requested by preliminary analysis
is available from the first proposal. Your decisions apply to the current
conflict stop and its proposal revisions. Approve the resulting proposal
separately in review.

With `--assume-yes`, assistance stops with exit status 1 when a decision is
required. You can also stop at the interactive prompt. On either stop, the
working tree and index remain in their current state, including partial edits.
Inspect them with `git status` before resolving the conflict with native Git.

The model may miss a functional incompatibility, so review the behavior of any
proposed resolution.

## Record a conflicted merge

Use `git ez merge main --record-conflict` when you want reviewers to see the
resolution as a separate commit. A clean merge or fast-forward is unchanged.
For a conflicted merge, git-ez creates two commits:

1. The merge commit records Git's `AUTO_MERGE` snapshot with conflict markers.
2. Its child records the resolved tree, including supporting edits. Run
   `git show HEAD` to review the resolution.

Git runs hooks on the native resolved merge. Git-ez creates the pair from
that merge without another check, even if you approved a failed proposal
check. If Git signed the merge, git-ez signs both commits with the same
signing configuration or explicit key. If creating the pair fails, the
native merge stays in place.

After manual resolution, stage your edits and run
`git ez merge --continue --record-conflict`. This requires a local branch,
Git's `AUTO_MERGE` snapshot and conflict evidence in the index. The pending
`MERGE_HEAD` must point directly to one commit. If Git retained an annotated
tag instead, or another requirement is missing, review the staged diff and
use `git merge --continue` for an ordinary merge. Unstaged changes and
untracked files that Git allows remain in the checkout.

## Revert and stash pop

- `git ez revert COMMIT` reverts a single non-merge commit. Git-ez stages an
  accepted resolution and completes the revert. After resolving and staging
  a stopped revert manually, use `git ez revert --continue`. Use native Git
  for commit sequences and reverts that require a mainline parent.
- `git ez stash pop` applies the latest stash from a clean checkout. Pass a
  selector such as `'stash@{1}'` to apply an older entry. A clean pop drops the
  selected entry through Git. After a conflict, git-ez stages accepted
  resolutions and leaves the stash entry available. Review `git status` and
  `git diff --cached` before dropping the entry yourself. Git-ez uses native
  pop's default index behavior. If Git also fails to restore untracked files,
  git-ez leaves the native failure and conflict entries for manual recovery.
  Inspect `git stash list` and the affected files before applying or dropping
  an entry. Resolve any remaining conflicts in place. Stash pop has no
  continuation or abort command.

## Selecting a worktree

Run `git ez` in the worktree or a subdirectory. To select another directory,
use `git -C /path/to/worktree ez merge main`. Git changes directory before
starting git-ez, so relative paths such as `--file`, `--run-id-file` and
`audit export --output` resolve from that directory. Use absolute paths to
keep files outside the checkout. Suggested audit and recovery commands
include the absolute worktree root with `git -C`, so you can run them from
your original directory. If the path contains a secret, a backslash or
characters that cannot be displayed safely on one line, Git-Ez omits these
commands. Return to the affected worktree to inspect its state or look up
the printed audit ID.

Integration, resolution and local audit commands require a Git worktree.
Outside a worktree they exit with status 2 before loading model settings or
creating an execution report. Provider probes and reading an audit with
`--path` work outside a repository.

## Review one assisted file

Run `git ez audit conflicts` and select a file. Press Enter for details,
`d` for the diff or `t` for the timeline. Use `--ui=plain` for a numbered
list, which is also the fallback when the picker is unavailable.
Run `git ez audit conflicts 1` to compare the first conflict with
the selected change directly. Earlier attempts can include their own diffs against
the same initial conflict. To measure local audit size before compression, run
`git ez audit conflicts --format=json | jq .storage`. Add `--view timeline` to
the single conflict command for tool activity or
`--format=json` to pipe the result into another program. See the
[offline conflict views](audit/execution-summary.md#follow-one-conflict).

## Assistance and verbosity

Git-ez keeps native Git stdout and stderr on their original streams. When Git
succeeds without model assistance, git-ez adds no success summary. Native
`--continue` retains Git's editor, input and exit status; assistance only resumes
at a verified subsequent rebase conflict.

Integration commands (`merge`, `rebase`, `cherry-pick`, `revert`, including `--continue`, and `stash pop`)
accept `--quiet`/`-q` and `--verbose`/`-v`. Both control git-ez reporting. Quiet additionally passes native `--quiet` to
initial merge/rebase commands and direct `commit` calls used by assisted
resolution. Verbose is not forwarded to Git. The last verbosity option wins.
Probe uses `--format=text` (the default)
or `--format=json` to select its stdout report.

Default output identifies the provider and model at the first conflict set
and reports resolution attempts, diagnostic command exit codes or timeouts,
and user checks. A capable terminal shows the current model request or tool
activity on a temporary line.

Use `--verbose` for tool names, paths of files read or edited, proposal
validation, model request outcomes and reported token counts. The progress
reporter omits raw tool payloads, hidden reasoning and provider responses.
Framework console logging is disabled in the executable.

Quiet suppresses assistance progress, timings and successful assisted summaries.
Errors, warnings, recovery advice, check-failure diagnostics and interactive
review remain visible. Git-ez does not discard native streams: Git decides which
messages its own quiet mode suppresses. Cherry-pick has no documented quiet
option, so its initial native output remains visible. Git rejects `--quiet` with
`--continue`; continuation is invoked unchanged, preserving editors, errors and
exit status. Rebase can retain quiet mode from its initial invocation; adding
`--quiet` only when resuming cannot force an already active operation to be quiet.
Native hooks and tools can still print their own messages.

Example of an automatic rebase (native output abbreviated, duration illustrative)

```text
$ git ez rebase main --assume-yes
CONFLICT (content): Merge conflict in src/network.c
git-ez: Resolving conflict set 1 (1 file)
  Model: qwen3:8b (ollama)
git-ez: Resolution attempt 1 · Preparing proposal...
git-ez: Conflict set resolved (24.3s)
Successfully rebased and updated refs/heads/topic.
git-ez: Rebase completed successfully.
git-ez: View audit: git -C /path/to/worktree ez audit <id> show
```

In verbose mode, statistics cover assistance in the current invocation, including new stops adopted
by `--continue`; earlier invocations retain their own audits and counts.
A conflict set is one native Git stop handed to assistance. File occurrences sum
the number of conflicting paths at those stops, excluding supporting edits and
without counting revision attempts again. A path conflicted at two stops counts
twice. Successful summaries count only operations that completed successfully.
Resolution time is wall time spent handling those conflict sets, including model
and tool execution, proposal checks, revisions and user review. It excludes
initial Git execution and subsequent Git continuation.
Tokens used is the cumulative model token count reported by the provider for the invocation, input and output, including compression
requests; it appears only when the provider reports usage. On a terminal, the
active spinner also shows this cumulative count while the operation runs.
Waiting for a model is shown only around actual model calls; resolver setup
and scripted/custom resolvers use the broader resolution stage.

## Streams and terminal capabilities

Stdout carries explicitly requested results (the readable `probe` report or explicit JSON, audit reports, help,
version) and native Git stdout. Progress, assisted summaries, review, warnings,
errors and recovery instructions use stderr. Probe emits its selected report on stdout even on protocol failure.
Use `git ez probe --format=json` for the [live compatibility report](probe-live-v1.schema.json).

Git-ez styles human-readable output when the destination stream is a terminal
and `TERM` is set to a value other than `dumb`. Bold identifies headings, green
marks success, yellow highlights conflicts and uncertainty, and red marks
failures. Each status also has a text label. Set nonempty `NO_COLOR` to disable
git-ez interface colors. Rich menus keep headings in bold and use cyan for
the cursor and selected item. The shade adapts to light and dark backgrounds.
If the terminal does not report its background, the selection uses the default text color.
The focus cursor and text labels also work with `NO_COLOR`.
Proposal diffs follow Git's color settings
(`color.diff`, `color.ui`, and `color.pager`). Offline audit diffs use the
same green additions, red removals and bold hunk headers on capable terminals.
They follow `NO_COLOR` and stay unstyled on redirection, even when Git is
unavailable. JSON, version output, and the path printed by
`audit export` have no styling. For colored output in a custom pager, use a
pager that supports ANSI colors, such as `less -R`.

On a capable stderr terminal, active model/tool/check stages use an ASCII spinner
with elapsed time and, once the provider reports usage, the cumulative model
tokens of the invocation. Each animation stops before native Git, review prompts
or final diagnostics. Redirected stderr and terminals without control-sequence
support receive plain stage lines without animation. Native Git and external
commands retain their own terminal formatting. Use `--verbose` to see the
model used for each phase, completed model tool actions, and the check command
during progress.

### Human output compatibility

The former stdout block (`Status:`, `Git integration completed:`, `Journal:`) has
been replaced by human summaries on stderr, omitted on native-only success. Review
also moved from stdout to stderr. Scripts parsing those human strings must adapt;
use exit codes for success/failure and offline audit evidence when needed. There
is no integration JSON-output option. The engine's structured result and audit
schema are retained. Probe defaults to readable text. Use `--format=json`
for the versioned reports described below. Audit and help output use
terminal styling when available.

## Provider probe

### Check settings offline

Run `git ez probe --offline` before sending a request. It reads the effective
Git configuration and checks the provider URL, any custom PEM CA bundle
and, for Ollama, the supported request options and their value types.
It works outside a checkout too. It does not change settings, start an agent,
contact a provider or create an audit.

Review the model, server origin and credential source. The text report
names the selected environment variable even when it is unset or empty.
It only shows standard shell identifiers that do not contain the key itself.
The JSON report omits variable names and key values.
If the server or key source is unexpected, [check inherited settings](configuration.md#switching-providers)
before continuing.

`git ez probe --offline --format=json` writes a separate
[offline report](probe-offline-v1.schema.json) to stdout. An anonymous
local model can produce the following report.

```json
{"schema_version":1,"mode":"offline","provider":"ollama","model":"qwen3:8b","origin":"http://localhost:11434","credential_source":"none"}
```

`origin` contains the scheme, host and optional port. The JSON report omits
URL paths, key values, variable names and request options. `credential_source`
is `git` for an explicit `ez.apiKey`, `environment` for a nonempty selected
environment variable, or `none`. The text report distinguishes [explicitly
disabled authentication](configuration.md#authentication) from an unset variable.
Exit 0 means the local checks passed. Configuration errors exit 2 with
a diagnostic on stderr and no report. A write failure also exits 2.
Only a live probe can test the connection, authentication and tool support.

### Test the provider

`git ez probe` invokes the configured model and checks protocol compatibility.
The default report lists provider/model, recorded check outcomes (`OK` or `FAIL`)
and checks not reached (`NOT RUN`). Transport failures can prevent a check from
producing an outcome; they are reported without inventing a failed check result.
The text report shows the HTTP status when available and suggests what to
check for [recognized provider errors](#provider-errors). It omits raw
responses and implementation error types.

Use the first failed check to narrow down the problem.

- **Chat response** — Check `ez.model` and `ez.requestOptions` if the reply
  did not contain the requested marker or included an unexpected tool call.
- **Native tool calling** — Check that the model and endpoint support native
  tool calls. A text description of a call cannot execute an action.
- **Response after tool execution** — The initial call worked. Check whether
  the endpoint or proxy preserves the tool result and its link to that call.

The probe stops at the first mismatch. A check marked `NOT RUN` gives no
information about compatibility.

```text
Provider: ollama
Model: qwen3:8b

[OK] Chat response
[OK] Native tool calling
[OK] Response after tool execution

Provider protocol is compatible.
Conflict-resolution quality was not tested.
```

Use `git ez probe --format=json > compatibility.json` for structured data,
including recorded response evidence. Both formats return 0 for compatibility,
1 for a failed live check (including transport errors) or 2 for invalid local
settings or output errors. Both probe modes validate the endpoint, CA bundle
and native Ollama options before any request. A local configuration error
writes a diagnostic to stderr and leaves stdout empty.

**Migration for scripts.** Earlier live probes could return 1 and a failed
report for an unsupported endpoint, invalid PEM file or incompatible Ollama
option. Handle exit 2 before parsing stdout. A write error can leave partial
output. Formatting does not change the three checks or add model calls.

The [live report v1](probe-live-v1.schema.json) adds `schema_version: 1`
to the previously unversioned JSON. Existing report fields are retained.
When reading older output, treat an absent version as legacy. Read the
schema for the command you ran. Both probe formats have a version 1.

Read `provider`, `model`, `base_url`,
`model_calls` and `status` (`compatible` or `failed`). The `checks` array
records completed checks in this order, `chat`, `tool_call`, then
`tool_result_roundtrip`. Each entry has a `name` and a Boolean `ok`.
A protocol mismatch records the failed check. A transport error can leave
the array empty. On failure, `error.status_code` can be null when no HTTP
error status was available. Treat timestamps, notes, raw responses and
implementation-specific error types as diagnostic evidence. They can vary
with the provider. The live report can contain URL paths and response
content. Review it before sharing.
The offline report has its own `mode` and `schema_version` and never
reports a compatibility status.

### Provider errors

The analysis prompt, proposal failure message and `git ez probe` text report
use the same provider diagnostics. Check these settings before retrying.

| Diagnostic | What to check |
| --- | --- |
| Cannot reach the provider | Verify `ez.endpoint`, network access and whether the server is running. |
| Request timed out | Check server load and the request limit in `ez.timeout` (seconds). |
| Authentication failed (401) | Check the environment variable named by `ez.apiKeyEnv`. A nonempty `ez.apiKey` takes precedence. [Check inherited settings](configuration.md#switching-providers) without printing the key. |
| Access denied (403) | Verify that your account can use the configured model. |
| Resource not found (404) | Check both the API path in `ez.endpoint` and the model identifier in `ez.model`. |
| Rate or quota limit (429) | Check the provider quota or wait for the rate limit to reset. |
| Service unavailable (503) | Check the provider status and retry later. |
| Invalid JSON from the provider | Check that `ez.endpoint` serves the API selected by `ez.provider`. A proxy may have returned an HTML page. |
| Reply cut short | The provider signaled a length limit. Check `ez.modelMaxOutputTokens`, native output options and the space left in the context window. |
| Request may be too large | Check the gateway's request size limit. If the model's input capacity is lower than configured, reduce `ez.modelContextTokens` to trigger earlier compression. |
| Response exceeded 16 MiB | Reduce the output size or check the endpoint. This cap applies to the whole decompressed HTTP response. |

Configuration changes take effect on the next invocation. A probe makes
real model requests and can incur charges.

### Incomplete model responses

If the model stops without a valid analysis, choose **Retry analysis** or
**Generate without analysis**. The second option skips the read-only step.
It still requires a verified proposal. If the response format is invalid
repeatedly, check that the model supports the requested format and native
tool calls.

A model can edit files and then stop without submitting a verified proposal.
Inspect `git status` and `git diff` in the affected worktree before retrying.
Git-ez leaves those edits in place. You can finish the resolution manually
and stage the files you have reviewed.

If an attempt reaches a [request limit](configuration.md#tool-calls-and-commit-trailers),
the diagnostic names the relevant setting. Check `ez.agentMaxTurns` for model
requests and `ez.agentMaxToolCalls` for tools. Neither setting changes the
provider's rate limit or quota.
