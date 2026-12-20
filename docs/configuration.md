# Configuration

Choose one provider and run its commands inside your repository.
Git-ez uses native Git settings. Replace `--local` with `--global` to set
defaults across repositories. Local values override global ones.

- [Ollama](#ollama) for a local model
- [OpenAI-compatible APIs](#openai-compatible-apis) for Chat Completions
- [OpenRouter](#openrouter) for a model routed through OpenRouter
- [All settings](#all-settings) for limits, validation and credentials

After setup, run [`git ez probe --offline`](usage.md#check-settings-offline).
Check the server and credential source before running `git ez probe` to test
tool calling. The second command invokes the model and may incur charges.
A successful live probe confirms protocol compatibility only. You can
[try a small merge](#opt-in-local-smoke-test) in a temporary repository before
working on your own code.

## First setup

Run `git ez probe --help` for setup commands even when no model is configured.
In a repository with no inherited `ez.*` settings, an installed Ollama model
that supports tools needs just two settings to check the local defaults:

```sh
git config --local ez.provider ollama
git config --local ez.model qwen3:8b
git ez probe --offline
```

Replace `qwen3:8b` with your model ID. Expect the server to be
`http://localhost:11434` and no credential for an anonymous local server.
Before a live request, [match the context limits](#ollama) to your server.
For a hosted model, use the [OpenAI-compatible](#openai-compatible-apis)
or [OpenRouter](#openrouter) settings instead.

## Switching providers

Changing `ez.provider` leaves other Git settings in place. Use
`git ez probe --offline` to check the destination and credential source.
If the report shows `ez.apiKey`, find its scope without printing the key:

```sh
git config --show-scope --name-only --get-regexp '^ez\.apikey$'
```

A configured `ez.apiKey` overrides `ez.apiKeyEnv` even if the key is global
and the environment variable name is local. Remove any key meant for another
provider from the scope that defines it before contacting the new endpoint.
If the report names an environment variable from your previous provider,
set `ez.apiKeyEnv` to the new variable name before continuing. Review the
endpoint path privately, as the report only shows the server origin.
When switching to Ollama, replace any incompatible `ez.requestOptions`
such as OpenRouter routing options and repeat the offline check.

## Ollama

Start Ollama and choose an installed model that supports tools. This example
uses the default local endpoint and a 32,768-token context. Adjust both context
values together to match your server.

```sh
git config --local ez.provider ollama
git config --local ez.model qwen3:8b
git config --local ez.endpoint http://localhost:11434/api/chat
git config --local ez.apiKeyEnv LOCAL_MODEL_API_KEY
git config --local ez.modelContextTokens 32768
git config --local ez.modelMaxOutputTokens 8192
git config --local ez.requestOptions '{"num_ctx":32768,"reasoning":true}'
```

Leave `LOCAL_MODEL_API_KEY` unset for a local server without authentication.
Qwen3 8B is an example for testing connectivity. Its qualification did not
establish reliable conflict resolution.

## OpenAI-compatible APIs

Replace the model and endpoint with your server's Chat Completions settings.
Supply the token privately in the `MY_MODEL_TOKEN` environment variable.
Only its name belongs in Git configuration.

```sh
git config --local ez.provider openai
git config --local ez.model YOUR_MODEL
git config --local ez.endpoint https://YOUR_SERVER/v1/chat/completions
git config --local ez.apiKeyEnv MY_MODEL_TOKEN
```

## OpenRouter

OpenRouter uses the existing `openai` provider through Genkit's native
OpenAI-compatible Chat Completions adapter. No extra plugin or dependency is needed.
Use the exact OpenRouter model ID, including its vendor prefix:

```sh
git config --local ez.provider openai
git config --local ez.endpoint https://openrouter.ai/api/v1/chat/completions
git config --local ez.model openai/gpt-4o-mini
git config --local ez.apiKeyEnv OPENROUTER_API_KEY
git config --local ez.modelContextTokens 65536
git config --local ez.modelMaxOutputTokens 8192
git config --local ez.requestOptions '{"max_completion_tokens":null,"max_tokens":8192,"provider":{"require_parameters":true}}'
```

Supply `OPENROUTER_API_KEY` privately in the process environment through your secret
manager; never put its value in commands, Git configuration, logs or commits. An
existing `ez.apiKey` takes precedence: use a fresh repository for isolated tests.
`OPENROUTER_API_KEY` is used only when selected by `ez.apiKeyEnv`.
The explicit token options replace the adapter's OpenAI default with OpenRouter's
`max_tokens` budget. Match the declared context/output capacities to the selected
model. Change `ez.model` to test another ID; no built-in catalog restricts it.

Choose a model and upstream endpoint supporting native tools, tool choice and
multi-turn tool results. `provider.require_parameters` requests routing that honors
the supplied parameters. Availability, pricing and resolution quality depend on the
model/upstream; a successful `probe` establishes protocol compatibility only.
Reasoning models requiring opaque `reasoning_details` replay are not qualified:
Genkit v1.14.0's shared adapter handles textual reasoning but does not preserve that
OpenRouter-specific field. The official plugin uses the same conversion path and
would not remove this limitation. Prefer a non-reasoning model for the first test.

## All settings

Git-ez reads Git configuration with its normal scopes, includes and precedence.
Set a model before starting an integration. Offline audit and help need no
credentials. A native continuation loads model settings only if a later
conflict needs assistance.

| Key (`ez.` prefix) | Default | Purpose |
| --- | --- | --- |
| provider | openai | `openai` compatible Chat Completions or native `ollama` |
| model | required | Exact provider model identifier |
| commitTrailer | true | Record automatic conflict resolution and the model identifier in commit messages |
| endpoint | provider default | OpenAI: `https://api.openai.com/v1/chat/completions`; Ollama: `http://localhost:11434/api/chat` |
| apiKey | unset | Explicit credential, takes precedence over selected environment token |
| apiKeyEnv | provider default | `OPENAI_API_KEY` or Ollama `LOCAL_MODEL_API_KEY`; anonymous local servers allowed |
| allowInsecureHttp | false | Explicit permission for a trusted non-loopback HTTP endpoint; loopback HTTP is supported |
| caBundle | unset | Native Git-expanded path to a regular CA bundle |
| requestOptions | `{}` | JSON object of native provider/model options; explicit options retain reference precedence |
| timeout | 120 | Command/request time control in seconds, 0.1–3600 |
| minConfidence | 0.8 | Minimum model confidence for automatic acceptance with `--assume-yes` (0–1). Interactive review warns below this threshold and allows explicit approval. |
| maxFileBytes | 32m (32 MiB) | Maximum size per file version, from 1 byte to 64 MiB |
| validationAttempts | 3 | Maximum model attempts per proposal cycle when tests fail, including the first attempt (1–1000). At the limit, interactive mode asks for review and automatic mode stops before staging. |
| maxRounds | 100 | Integration conflict-stop budget, 1–10000 |
| modelContextTokens | 65536 | Declared model context capacity, 4096–2000000; keep it at or below what the provider actually accepts |
| modelMaxOutputTokens | 8192 | Output reservation/default generation capacity, 1–128000 and below context capacity |
| agentMaxTurns | 40 | Actual model requests, including nested summarization, 1–1000 |
| agentMaxToolCalls | 100 | Tool requests per attempt, counting each call in a batch and requests for unknown tools, 1–10000 |
| toolOutputBytes | 32768 | Preview/offloading window, 1024–1000000; complete retained artifacts are independent |

### File size

Git-ez checks the size of each conflict stage and the working copy
including conflict markers before calling the model. The same limit applies to
proposed files, including supporting edits outside the original conflicts.
An oversized proposal stops assistance before staging. The model gets no retry
to shrink the file. The diagnostic names the path, size and configured limit.
During interactive editing, git-ez retains an oversized editor copy separately
and leaves the proposal unchanged.

Use `git config ez.maxFileBytes 64m` to raise the limit for this repository,
or choose a smaller value on memory-constrained systems. Git-ez can hold
several versions of every conflicted file in memory at once. This setting
does not control Git metadata, model context or tool output.

### Tool calls and commit trailers

Two limits apply separately to each attempt.

- **Model request limit** (`ez.agentMaxTurns`) counts actual requests,
  including requests to summarize history and retries after a context rejection.
- **Tool request limit** (`ez.agentMaxToolCalls`) counts each requested tool.
  If a batch exceeds the remaining allowance, none of that batch runs.

Review the attempt with `git ez audit inspect` before raising a limit. Repeated
calls without progress may warrant switching models or finishing manually.
A higher limit can increase costs. Changes apply on the next invocation.

If the model requests an unknown tool, it can use the error to correct its
next call within the same attempt. This does not reset either budget. A final
request for human arbitration can still stop the attempt at the tool limit.

After an automatic conflict resolution, git-ez adds
`Git-Ez: assisted conflict resolution by <model>` to the affected rebase,
cherry-pick, revert or merge commit. The trailer travels with the commit and exposes
the configured model identifier to anyone with access to it. Disable it for a
repository with `git config ez.commitTrailer false`. Git can discard the trailer
if a later autosquash step replaces the commit message.

### Credentials and provider options

Use an explicit `ez.apiKeyEnv` for private credentials rather than storing tokens
in repository configuration. Only the selected environment source is used; there
is no implicit SDK credential fallback. `ez.apiKey` overrides it when configured.
Do not commit either real credentials or audit traces containing private source.

OpenAI-compatible endpoints accept base/full Chat Completions URLs, not Responses.
Native Ollama accepts its base or `/api/chat` URL. Ollama options include native
sampling/generation controls and `reasoning`/`think`; options nested in `options`
retain reference normalization. The configuration adapter rejects options that
would replace model, messages, streaming mode, tools or output-format policy.
Unsupported Ollama SDK configuration names are rejected explicitly. Model-specific
capabilities remain the endpoint/model's responsibility; `probe` tests native tools.

### Context and storage limits

Genkit configures its native input threshold as context capacity minus output
reservation. Configure actual Ollama `num_ctx` consistently with the declaration;
explicit native generation options otherwise retain precedence. No custom token
estimation, compression or byte admission policy is used for model context.

Some providers reject prompts longer than the window they advertise. When a
provider rejects a request as too long, git-ez records the rejection locally,
lowers the native compression threshold, and resends the conversation from its
last completed turn, bounded to two recoveries. An empty HTTP 400 or 413
response also triggers this heuristic. Check the gateway's request size
limit before assuming that the model ran out of context. If recovery fails, the
standard terminal output shows the configured window and, when available,
the last reported input size. Lower `ez.modelContextTokens` to match the
actual capacity and trigger compression earlier. Keep it above
`ez.modelMaxOutputTokens`. The current Git operation and worktree remain
in place for inspection.

If the provider cuts a reply short, check the output allowance and remaining
context together. Increasing `ez.modelMaxOutputTokens` leaves less room for
input. Options in `ez.requestOptions` can override the native output limit.

`ez.agentMaxContextBytes` is retired and ignored, including malformed old values.
Other unknown settings are errors. Large diffs,
validation output and aggregate audit evidence do not inherit context-byte limits.
Independent safety bounds remain: native filesystem reads/slices, materialized
16 MiB audit manifests, 10000-entry audit discovery with `--path` fallback, bounded
metadata strings/recursion, OS storage limits and a separate 10 MB limit for Git
control files such as the rebase todo list.

Successful provider response bodies are limited to 16 MiB after
HTTP decompression, before JSON decoding and audit. Model JSON and directory
metadata still materialize in memory.
No OS sandbox or disk quota is claimed. Optional validation diagnostic loss is
explicitly warned and does not invalidate a successful check; mandatory proposal
and decision evidence must still be retained before staging.

## Opt-in local smoke test

Run only after explicitly approving the selected model's cost and source disclosure.
Both `probe` and assisted resolution invoke the model and may incur charges.
With `git-ez` on PATH and any required key supplied privately, create a temporary
repository. These commands do not change global Git settings or publish anything.

```sh
smoke_dir=$(mktemp -d)
cd "$smoke_dir"
git init -b main
git config --local user.name 'Smoke Test'
git config --local user.email 'smoke@example.invalid'
git config --local commit.gpgSign false
printf 'apple\n' > fruit.txt
git add fruit.txt
git commit -m 'Add base fruit'
git switch -c feature
printf 'apple\nbanana\n' > fruit.txt
git commit -am 'Add banana'
git switch main
printf 'apple\ncherry\n' > fruit.txt
git commit -am 'Add cherry'
```

Apply your chosen provider settings **inside this temporary repository**.
Then, after cost approval:

```sh
git ez probe
git ez merge feature --check 'test "$(LC_ALL=C sort fruit.txt)" = "$(printf "apple\nbanana\ncherry")"'
git status --short
git log -1 --oneline
cat fruit.txt
git ez audit show
```

Review that each fruit appears exactly once and accept only a correct proposal
with successful validation. The merge itself creates the real Git conflict; no
separate `git merge` is needed. A successful smoke test has a merge commit, a clean
working tree, all three fruits and an audit showing validated, accepted application.
On failure, inspect the exit status and local audit; do not equate HTTP success or
compilation with semantic correctness. Keep any private traces local and untracked.

See also the [OpenRouter tool calling guide](https://openrouter.ai/docs/guides/features/tool-calling).
