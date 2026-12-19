# Contributing

Target `main` for features and fixes. Flag fixes that need a separate backport
to a supported series. Follow the [release policy](docs/maintainers/release-policy.md)
for exceptions and use Conventional Commits for PR titles and landed commits.

Release Please generates `CHANGELOG.md` and the GitHub release notes from
landed commits. Write a short English subject that explains the user-visible
change, for example `fix(audit): preserve spaces in worktree paths`. Put
migration instructions in the `BREAKING CHANGE:` footer. Preserve trailers
when squashing. Leave the changelog and release manifest to the bot.

Use Go 1.27+, Git 2.38+ and a supported Unix platform. Release/tool checks pin Go
in `.go-version`. Normal Go tests use native Git, a POSIX shell, `awk` and standard Unix utilities.
See [Git compatibility](docs/maintainers/qualification.md#git-compatibility-regression-checks) for minimum-version qualification
and the accepted native signoff limitation. SSH signing tests use `ssh-keygen`; Python 3.12+ is used only by
build/packaging and optional installed-CLI checks. No provider account is needed.

To build the CLI from a checkout, run:

```sh
CGO_ENABLED=0 go build -trimpath -o bin/git-ez ./cmd/git-ez
./bin/git-ez --version
```

To run the development checks and build all release targets:

```sh
go mod download
go mod verify
go mod tidy -diff
test -z "$(gofmt -l cmd internal scripts)"
go vet ./...
CGO_ENABLED=0 go test -timeout 15m ./...
CGO_ENABLED=1 go test -race -timeout 20m ./...
python3 scripts/build.py --output /tmp/git-ez-builds
```

Race testing is supported on the configured Linux/macOS runners and FreeBSD amd64;
FreeBSD arm64 is not supported by the Go race detector. Cross-compilation is a
separate check. To inspect the modules linked into a binary, run
`go version -m -json /tmp/git-ez-builds/git-ez-linux-amd64`.

Normal Go tests use temporary Git repositories, self-process signal
helpers, deterministic resolvers and local scripted HTTP/TLS providers. They do not
invoke a real model, require credentials or modify global Git settings.

Add regressions for observable behavior, using real Git for Git semantics and
scripted providers for protocol behavior. Preserve the framework-independent resolver
boundary. Test stdout/stderr failures independently from mandatory evidence loss.
Only explicit interactive approval can override a failed proposal check.
Uncertain process cleanup must stop assistance before retry or staging.
Use gofmt and explicit contexts/errors. Do not add a dependency without a concrete
purpose and license review.
See the [qualification status](docs/maintainers/qualification.md) for open acceptance requirements.

Installed CLI checks accept explicit binary/evidence paths:

```sh
python3 scripts/check-interactive.py --binary /tmp/git-ez-builds/git-ez-linux-amd64 --evidence /tmp/interactive.json
python3 scripts/check-audit.py --binary /tmp/git-ez-builds/git-ez-linux-amd64 --evidence /tmp/audit.json
python3 scripts/check-signal.py --binary /tmp/git-ez-builds/git-ez-linux-amd64 --evidence /tmp/signals.json
python3 scripts/check-paths.py --binary /tmp/git-ez-builds/git-ez-linux-amd64 --evidence /tmp/paths.json
```

Use the binary matching the actual host. These are deterministic local fixtures.
Real-model evaluations are explicitly opt-in, separate from normal tests, CI and
release builds, and require an intentional endpoint/cost decision. Do not repeat
weak-model experiments merely to obtain a pass. Successful semantic resolution
with a sufficiently capable model remains open. Historical evaluation tools and
private traces are archived outside this repository, not product dependencies.

Prepare changes with their behavior, rationale, regression results and limitations.
Never include credentials, private repositories/model traces, local environment
paths or generated binaries. [Architecture](docs/architecture.md),
[release engineering](docs/maintainers/release-engineering.md), [security](SECURITY.md).

Installer regression tests run with `go test ./scripts` (also included in `./...`).
They use local release fixtures and real shell/archive/checksum tools, with mocked
GitHub transport; no network or published releases are required. Native installer
qualification is explicitly enabled by `GIT_EZ_INSTALL_TEST_BINARY` pointing to a
matching binary built with `-ldflags "-X main.version=v0.0.0-installer-test"`.
That check additionally requires `man` and the platform manual formatter. Existing
native CI runs it after building its smoke-test executable.

## CI and local checks

`sh scripts/ci.sh` runs complete local qualification: static checks, native vet,
one complete normal Go suite, one complete supported race suite, and installed
CLI/native installer checks. `sh scripts/ci.sh --native` skips repository-wide
static checks for the FreeBSD VM. Normal hosted runners execute the checks directly
as named Actions steps. Go retains package-level parallelism and automatic discovery;
there is no test inventory or qualification profile to update for new tests/packages.

Use normal Go commands for focused debugging, for example:

```sh
CGO_ENABLED=0 go test -v ./internal/agent ./internal/resolver
CGO_ENABLED=0 go test -v ./internal/git ./internal/engine ./internal/conflictstate
```

Before committing, run formatting, module verify/tidy, native vet and complete
normal/race tests as above. Run the shared build utility for platform/process/build
changes. Workflow changes also require pinned actionlint and shell/Python syntax
checks. The local convenience script does not run actionlint, govulncheck or
cross-builds; CI runs them separately. No tracked development hooks are installed.
See [CI organization](docs/maintainers/ci.md) for job/platform coverage and diagnostics, and
[release engineering](docs/maintainers/release-engineering.md) for packaging and the complete
native qualification gate on the exact packaged commit before publication.

Release packaging changes must also run the fast `scripts/test-packaging.py` and
`scripts/test-homebrew.py` policy checks (Ruby is needed for the latter). Native
DEB/RPM/pkg install tests are destructive and belong only in disposable containers
or VMs; `--isolated` is an explicit acknowledgement, not OS sandboxing. See
[release engineering](docs/maintainers/release-engineering.md) for separate, nonpublishing
asset generation and release qualification commands.

## Website

From the repository root, serve the static files in `docs/`:

```sh
python3 -m http.server 8000 --bind 127.0.0.1 --directory docs
```

Open [the showcase](http://127.0.0.1:8000/),
[the command manual](http://127.0.0.1:8000/man/) or
[the presentation](http://127.0.0.1:8000/presentation/). To check relative paths
under a prefix, serve the repository root and visit `/docs/`, `/docs/man/` and
`/docs/presentation/` on the local server. Run `node --check` on any modified
scripts. In the browser, check the language switch, provider tabs, command
copying and demo playback on the showcase. In the presentation, check slide
navigation across parts, fullscreen mode, and playback position when switching
languages. Speaker notes remain in the slide source and are excluded from the
audience view.

Edit `internal/manual/git-ez.1` for both the installed manual and the website.
Run `python3 scripts/render-man.py` with `mandoc` installed, then commit the
generated `docs/man/index.html` alongside the source. The offline documentation
check verifies the source digest without requiring `mandoc`.

To regenerate the three terminal recordings shared by the showcase and presentation, build
the current CLI and run the recorder on a Unix host with Git, Python 3 and a
C compiler. It creates temporary repositories and uses a scripted provider
on localhost.

```sh
go build -o /tmp/git-ez-demo ./cmd/git-ez
python3 scripts/record-demos.py --binary /tmp/git-ez-demo
python3 scripts/check-docs.py
```

To try the same rebase in your terminal without changing the recordings, run
`GIT_EDITOR=vim python3 scripts/record-demos.py --binary /tmp/git-ez-demo --live`.
Use `--live plain` for text prompts. The live demo honors `GIT_EDITOR` and
`GIT_PAGER` while keeping global Git settings isolated. Press Enter to generate
the first proposal. In rich review, press `l` to read the failed check, then
`q` in `less` to return. Select `inventory.c` and press `e` to edit it.
Saving a change reruns the check. The temporary repository is removed on exit.

In [GitHub Pages settings](https://github.com/nico97118/git-ez/settings/pages),
select **Deploy from a branch**, then **main** and **/docs**. GitHub Pages
publishes the showcase at `/git-ez/`, the manual at `/git-ez/man/` and
the presentation at `/git-ez/presentation/`.
