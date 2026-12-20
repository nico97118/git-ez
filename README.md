<p align="center">
  <img src="docs/assets/favicon.svg" alt="" width="96" height="72">
</p>

<h1 align="center">git-ez</h1>

<p align="center"><strong>Resolve conflicts. Preserve intent.</strong></p>

<p align="center">
  <a href="https://nico97118.github.io/git-ez/">See it in action</a> ·
  <a href="#install">Install</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="https://nico97118.github.io/git-ez/man/">Full manual</a>
</p>

Git-ez adds AI-assisted conflict resolution to Git. Git handles clean merges
and rebases on its own. When Git stops on a text conflict, the model examines
both branches and proposes edits. **By default, you review the diff before
git-ez stages the changes and continues.**

Already stuck on a conflict? [`git ez resolve`](docs/usage.md#resolve-an-existing-conflict)
helps you resolve it without restarting the operation.

## Install

Requires **Git 2.38+** on [Linux, macOS or FreeBSD](docs/compatibility.md#platforms-and-qualification).

```sh
curl -fsSL https://raw.githubusercontent.com/nico97118/git-ez/main/install.sh | sh
```

Add `~/.local/bin` to your `PATH` if needed, then run `git ez --version`.

[Homebrew](docs/installation.md#homebrew) · [Native packages](docs/installation.md#native-packages) · [Offline installation](docs/installation.md#offline-installation) · [Releases](https://github.com/nico97118/git-ez/releases)

## Quick start

### 1. Configure a model

Run the [guided setup](docs/configuration.md#first-setup) in your repository.

```sh
git ez setup
```

Choose a provider and type a model ID that supports tools. For local Ollama
models, run `ollama ls` to find the ID. Review the defaults and choose **Save**
or **Edit** to change a specific setting. The optional live probe may incur
charges. Use `git ez setup --global` for user defaults across repositories.

Prefer an environment variable for [authentication](docs/configuration.md#authentication).
Git stores a key entered directly in Git config in plain text. For Ollama,
git-ez supplies both token limits automatically. No JSON is required.

For manual setup with [Ollama](docs/configuration.md#ollama) in a fresh
repository, replace `qwen3:8b` with your installed model ID.

```sh
git config --local ez.provider ollama
git config --local ez.model qwen3:8b
git ez probe --offline
```

Check the server and credential source. For local Ollama, expect
`http://localhost:11434` and usually no key. [Review inherited settings](docs/configuration.md#switching-providers)
if either looks wrong. [Match the context limits](docs/configuration.md#ollama)
to your model before running `git ez probe` to test tool calling. This live
test may incur charges.

For [OpenAI-compatible APIs](docs/configuration.md#openai-compatible-apis) or
[OpenRouter](docs/configuration.md#openrouter), follow the linked setup guide.

> **Use a trusted repository and endpoint.** The model can run shell commands
> with your privileges and send repository contents to the provider.
> There is no OS sandbox. [Security assumptions](SECURITY.md)

### 2. Choose a workflow

**Review a merge interactively** from a clean working tree.

```sh
git ez merge main
```

On a conflict, press Enter after the analysis to generate a proposal.
On compatible terminals, git-ez opens a menu by default. Use the arrow keys
to select a file and Enter to inspect its diff. Press `r` to request changes,
`a` to accept the entire proposal or `q` to stop.
git-ez falls back to text prompts when needed. Use [`--ui=plain`](docs/usage.md#conflict-analysis-review-and-checks)
to request them explicitly.

**Automate a rebase with tests.** Replace `make test` with your test command.

```sh
git ez rebase main -y --check 'make test'
```

`-y` skips review. [`--check`](docs/usage.md#when-does---check-run) runs on
each eligible proposal before staging, including in interactive mode. If
retries run out, the automatic rebase pauses. Clean integrations skip the check.

### 3. Inspect the result

Run `git ez audit show` for the latest summary or
`git ez audit conflicts` to explore assisted resolutions offline.

## Learn more

- [Usage](docs/usage.md) — rebase, cherry-pick, revert, stash pop and automation
- [Configuration](docs/configuration.md) — providers, credentials and limits
- [Audits](docs/audit/execution-summary.md) — inspect a conflict, export a run or read results in CI
- [Benchmarks](docs/maintainers/qualification.md#openrouter-benchmark) · [Compatibility and public contracts](docs/compatibility.md#cli-and-configuration-contracts) · [Release policy](docs/maintainers/release-policy.md)

Git-ez is experimental. Minor releases before 1.0 may introduce breaking changes.

[Contributing](CONTRIBUTING.md) · [Architecture](docs/architecture.md) · [GPL-3.0-only](LICENSE) · [Third-party notices](NOTICE)
