# Release engineering

The public repository is `github.com/nico97118/git-ez`. The Go module path
remains `github.com/nico97118/git-ez-go`.
Release preparation and public publication are separate operations. Changing the
module path requires updating imports and requalification.

## Local packaging

Use Python 3.12+, native Git 2.38+ and the exact Go SDK in `.go-version`.
Run from a committed checkout:

```sh
python3 scripts/release.py --revision HEAD --output /tmp/git-ez-release
python3 scripts/verify-release.py /tmp/git-ez-release --archives-only
# Linux packages (nFPM must be installed separately):
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
python3 scripts/package-native.py /tmp/git-ez-release --format linux
# On each native FreeBSD 14/15 architecture, using the same downloaded tarballs:
python3 scripts/package-native.py /tmp/git-ez-release --format freebsd --arch amd64
# Use --arch arm64 on FreeBSD arm64. Copy only the resulting .pkg back.
# After collecting all four FreeBSD packages:
python3 scripts/finalize-release.py /tmp/git-ez-release
python3 scripts/verify-release.py /tmp/git-ez-release
```

The output directory must be empty. Untagged commits produce development versions;
exactly one semver `vMAJOR.MINOR.PATCH[-prerelease]` tag selects a release version.
`--snapshot` packages only the explicitly staged tree and cannot be published.
No command here creates tags or publishes anything. Version selection, commit/tree,
Go SDK, build flags, hashes and unsigned provenance are recorded. Checksums detect
corruption, not authenticity; obtain them from a trusted channel.

The stdlib Python scripts are preferred over GoReleaser: six archives, checksums,
source bundling and inventories remain in the existing scripts. nFPM adds only
DEB/RPM serialization; native pkg creates FreeBSD packages. GoReleaser is not needed. Source
selection uses `git archive`; unrelated working-tree changes are excluded.
Production builds disable CGO and VCS auto-stamping, use trimpath, an empty build ID
and linker `-s -w`. Development builds keep their default debug information.
`-s` omits the symbol table and debug information (and implies `-w`); the explicit
pair documents the distribution policy. Runtime stack traces remain available,
but symbol/debugger inspection of the shipped binary is limited. Rebuild the exact
source without these flags for debugging; no extra debug archive is published.
See the [Go linker documentation](https://pkg.go.dev/cmd/link) and
[debugging guidance](https://go.dev/doc/gdb).
Tar/gzip ordering, timestamps, permissions and ownership are normalized. Exact
byte reproducibility depends on the same source, SDK and provenance environment;
a second independently built matching manifest is evidence, not a blanket promise.

Each of six archives contains the executable, documentation, complete GPL license,
NOTICE, third-party license texts, per-target CycloneDX SBOM, exact dependency
inventory, `build.json` metadata and `source.txt` identifying the separate complete source
archive by filename, SHA-256 and (for published tags) a direct release download URL.
There is one complete source archive per release, the seventh archive overall. It includes the selected
project tree, vendored modules, exact Go standard-library/runtime sources, upstream
licenses, build scripts and a SHA-256 source manifest (excluding itself). The SDK
compiler, native Git, operating system and model weights are not redistributed.
Rebuild with the matching SDK and `GOPROXY=off go build -mod=vendor ./cmd/git-ez`.
Source and all six binaries must be offered together in the same GitHub Release
Assets, with equivalent access at no additional charge, under GPL-3.0 section 6(d).
Recipients need not download source to install the binary. Maintain source access
for as long as needed to satisfy that provision, including after binary mirroring.
No time-limited written source offer or automatically generated GitHub source archive
is substituted for the complete archive. See [GPL section 6](https://www.gnu.org/licenses/gpl-3.0.html#section6).

## CI choices and boundaries

`ci.yml` runs deterministic formatting, vet, module verification/tidy, unit and
integration tests, scripted native-provider fixtures, race detection where supported,
and installed CLI review/audit/signal/path tests. Complete normal/race suites run
on each configured native platform, with Go's package-level parallelism.
Linux amd64/arm64 and macOS amd64/arm64 use native hosted runners. Separate quality
and dependency jobs run pinned actionlint and govulncheck;
a build job exposes all six targets as named steps. See the
[CI organization](ci.md). Dependency caching is an acceleration only;
`go.sum` verification remains required. Real-model inference is never a CI step.

FreeBSD options considered: Cirrus CI introduces another hosted service/account;
a self-hosted runner requires maintenance and is unsuitable for untrusted PRs;
a QEMU FreeBSD VM on a hosted Linux runner provides a native FreeBSD kernel without
new paid infrastructure. The pinned MIT-licensed `vmactions/freebsd-vm` action is
selected, with non-root tests and copyback disabled in ordinary CI. Release packaging enables copyback to
retain newly generated pkg files and qualification evidence. Its VM image and pkg repository
are not content-addressed here: OS/package supply-chain inputs remain mutable.
A version guard fails if installed Git is below 2.38 or Go cannot build the module.
This is qualification, not a hermetic build claim. Ordinary CI uses amd64;
release packaging uses amd64 and aarch64 VMs for both 14.4 and 15.1. Race detection is unavailable there.
Runner labels/platforms must be reviewed when GitHub retires images.
See [runner inventory](https://github.com/actions/runner-images) and
[FreeBSD action](https://github.com/vmactions/freebsd-vm).

## Workflow security and publication

All actions are pinned by full commit SHA; review upstream source/license and SHA
updates together. Build/test tokens have only `contents: read`, checkout does not
persist credentials, PRs run on disposable hosted environments, and no provider
or publication secrets are passed to builds. No `pull_request_target` or privileged
`workflow_run` pattern is used. Actionlint v1.7.12 (MIT) and govulncheck v1.10.0
(BSD-3-Clause) are development tools, not production dependencies. Vulnerability
results are dated observations of the Go database, not a guarantee of absence.

`release.yml` supports manual packaging of a selected revision without publication.
Tag pushes prepare artifacts in a read-only job. After packaging, the same CI
workflow runs complete native qualification on the exact packaged commit; publication
depends on compilation, complete native CI, Linux package tests, all four FreeBSD
package jobs, both macOS archive tests, and consolidated asset verification succeeding. Manual release preparation also includes this
complete native qualification. Publication requires all of:
`RELEASE_PUBLICATION_ENABLED=true`, a `v*` tag event, and approval of the protected
`release` environment. Only that separate job has `contents: write`. It checks out
the trusted default branch, verifies every artifact checksum, binary hash and the separate
source archive association, verifies the tag's immutable commit against provenance and build output,
and requires that commit to be an ancestor of the checked-out default branch.
Publication first creates a draft with all assets, downloads/verifies that draft
and compares its checksums with the qualified files, then makes it public. A failed
upload/verification leaves a draft for maintainer inspection, never a public partial
release. The publication token is limited to those final upload/verification steps.
Artifacts from this workflow run are used; no arbitrary user artifact URL is accepted.

These protections require remote settings: configure `release` required reviewers,
restrict deployment tags and withhold the enable variable until
reviewed. Workflow YAML alone cannot enforce environment reviewers. Keep default
workflow token permissions read-only, disable Actions creating/approving PRs, enable
private vulnerability reporting if desired, and protect `main` with review and
required status checks: all four `Native (...)` jobs, `Native (FreeBSD amd64 VM)`,
plus `Code quality and workflow syntax`, `Dependency integrity and vulnerabilities`,
and `Six production compilation targets (CGO disabled)`. Require review of workflow
changes. Do not enable publication before these settings exist. See GitHub's
[secure-use guidance](https://github.com/github/docs/blob/main/content/actions/reference/security/secure-use.md)
and [workflow syntax](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax).

For this single-maintainer repository, `nico97118` approves the `release`
environment and self-review is explicitly allowed. Otherwise a release triggered
by that account could not be approved. Only `v*` tags may deploy to it. Main
requires the native, compatibility, quality, dependency and compilation checks
and one approving review; administrators retain their explicit bypass capability.
Workflow tokens default to read-only and cannot create or approve pull requests.
The publication enable variable remains false during preparation.

Tags with a prerelease suffix, including `v0.1.0-alpha.1` and `v0.1.0-rc.1`,
create a GitHub prerelease and are explicitly excluded from the latest stable
release. Stable tags retain GitHub's normal latest-release selection. Manual
preparation of an untagged commit produces development-version artifacts; it
does not create a version tag or publish a release.

## Preparing a release

1. Review the license/notice inventory, security reporting channel and applicable
   acceptance gates in `docs/qualification.md`, including real-model evidence.
2. Check branch protection, Actions permissions and the protected environment above.
3. Run the manual release workflow with the exact approved commit as `revision`.
   Inspect the workflow's native qualification and downloaded archives on the
   intended platforms; ordinary CI does not validate the complete source bundle.
4. With separate release authorization, create/review the version tag, enable
   protected publication and push the tag. The tag workflow rebuilds and qualifies
   the versioned assets before requesting environment approval. Manual preparation
   never publishes development-version assets as a release.

For local native archive qualification, run
`python3 scripts/check-package.py /tmp/git-ez-release --evidence /tmp/package-check.json`.
It verifies the intermediate archives, installs through their offline script,
tests Git extension discovery, then rebuilds the native
binary from the separate complete source archive with empty module/build caches and dependency
network access disabled. The rebuilt binary must match byte for byte.

## Package policy and build tools

`scripts/packaging/nfpm.json` and `freebsd-manifest.json` hold declarative package
metadata. `package-native.py` reads the already built tarballs; it never compiles,
strips, edits, or executes their binaries during packaging. All documentation,
third-party terms, inventories and source directions are retained under
`share/doc/git-ez`; DEB installs the top-level LICENSE as `copyright` there,
while RPM uses `/usr/share/licenses/git-ez/LICENSE` with the native license flag.
Native executable/manual destinations are `/usr/bin` and `/usr/share/man/man1`
for Linux, `/usr/local/bin` and `/usr/local/share/man/man1` for FreeBSD. Managers
own the files; no lifecycle script calls the standalone installers.

nFPM **2.49.0** is pinned by module version, downloaded through Go's checksum
verification, and checked at execution (including Go module build information for
source-installed tools reporting `dev`). Its [MIT license](https://github.com/goreleaser/nfpm/blob/v2.49.0/LICENSE.md)
permits this release-tool use; it is neither linked into git-ez nor bundled in
packages. It supports DEB and RPM directly, avoids rpmbuild strip macros and adds
no dependency to go.mod. See its [configuration reference](https://nfpm.goreleaser.com/docs/configuration/).
FreeBSD pkg is the platform tool (BSD-2-Clause); its version and OS inputs are
provided by the selected native VM/package repository. Those inputs remain mutable,
as with the existing FreeBSD qualification job; byte reproducibility of pkg across
unrecorded tool updates is not claimed. `pkg create -t` uses the source epoch and
normalized payload modes. The Linux qualification container bases are pinned by
multiarchitecture image digest; apt/dnf test dependencies remain mutable.

DEB/RPM use `0.1.0~alpha.1` (RPM release `1`), then `~alpha.2`, `~alpha.10`,
`~beta.1`, `~rc.1`, stable `0.1.0`, and `0.1.1`. FreeBSD uses `0.1.0alpha1`,
`0.1.0alpha2`, `0.1.0alpha10`, `0.1.0beta1`, `0.1.0rc1`, then stable `0.1.0`.
DEB and RPM asset filenames use `.` in place of `~` so GitHub preserves the
names recorded in the checksum manifest.
`test-packaging.py --native deb|rpm|pkg` checks these comparisons with the actual
manager (RPM uses its Python bindings). The publication vocabulary is stable tags
and `alpha.N`, `beta.N`, `rc.N`; other SemVer prerelease vocabularies currently fail
explicitly during native packaging rather than receiving an unverified ordering.
Local dev/snapshot versions remain nonpublishable. This alpha/beta/RC vocabulary is the accepted release policy; no generic SemVer
conversion mechanism is planned.

FreeBSD assets explicitly target **FreeBSD:14:amd64**, **FreeBSD:14:aarch64**,
**FreeBSD:15:amd64** and **FreeBSD:15:aarch64**.
Different major ABIs need distinct packages even when their embedded Go executable
is identical. No ABI override, wildcard ABI or dependency bypass is used. Native
pkg manifests identify the installed Git dependency but do not express a DEB-style
minimum constraint; Git 2.38+ remains a runtime prerequisite. See
[pkg create](https://man.freebsd.org/cgi/man.cgi?query=pkg-create&sektion=8).
FreeBSD 14.4 and 15.1 package jobs reuse the same two static Go binaries. The
running host chooses the package major ABI; no ABI override is accepted and
CURRENT is rejected. Both major branches require successful native qualification
before their packages can be published. See the [follow-up review](release-packaging-review.md).

## Integrity and qualification phases

`release.py` builds the six executables once and generates seven tarballs plus
`provenance.json`, `dependencies.json`, `sbom.cdx.json`, and initial checksums.
`--archives-only` is an explicit intermediate verification phase, never eligible
for publication. Native jobs consume those exact archives. The final job gathers
eight native packages and writes `distribution-inventory.json`, which hashes every
other distributed file except SHA256SUMS. SHA256SUMS hashes that inventory and all
other assets; it excludes itself. Per-target `build.json` associates the executable
with source provenance; the release SBOM associates all six target binary hashes.
No JSON schema migration or archive format version is introduced.

Final verification requires the complete inventory, exact native package paths,
permissions, documentation/licenses, byte-identical executable/manual payloads
and matching source associations. Libarchive bsdtar and ar are needed for native
payload inspection on the release verifier (not on the installing user's host).
Generation, static verification, manager installation and native execution are
separate results. A generated workflow is not evidence of a successful hosted run.

Release-only jobs add two Linux native package runners, four FreeBSD VMs, two macOS
archive/rebuild runners, and one lightweight consolidation job. Packaging uses no
new product compilation. Native lifecycle tests use explicitly nonpublishable
script fixtures for upgrade/downgrade/reinstall behavior, followed by execution of
the actual distributed binary. Ordinary PRs add shell/Python/Ruby policy checks
and installer fixtures; they do not generate native packages or start more VMs.
CI wall time has not yet been measured on GitHub; VM startup, package downloads
and cold offline rebuilds are expected to dominate the added release work.
All existing draft-upload, remote verification, approval and publication controls
remain in place. A failure in any package gate prevents final publication.

## Homebrew handoff

`homebrew-formula.py` accepts fully verified, publishable **stable** metadata and
checksums; it emits a binary-only `git-ez.rb` for four OS/CPU combinations. The
single stable formula never tracks alpha, beta or RC releases. A separate preview
formula is not introduced: archives/native packages already cover opt-in releases.
`homebrew.yml` runs only after successful stable publication (or a manual request
for an already published stable tag), downloads and verifies remote assets, checks
Ruby syntax, and runs brew install/test/uninstall on a disposable macOS runner.
The resulting formula artifact is available without any tap credentials.

The tap was not accessible with current credentials during local preparation.
The maintainer must create/approve `nico97118/homebrew-tap` separately, include the project LICENSE for the generated GPL-3.0-only formula, choose its
branch protections and add tap CI (`brew audit`, `brew install`, `brew test` on
intended systems). No remote repository or formula is created by local scripts.
For optional automated PRs, install a GitHub App on **only that tap**, grant
Contents write and Pull requests write, set `HOMEBREW_APP_CLIENT_ID` and the secret
`HOMEBREW_APP_PRIVATE_KEY`, then explicitly enable
`HOMEBREW_TAP_UPDATES_ENABLED=true`. The existing protected `release` environment
also guards that PR job. The MIT-licensed `actions/create-github-app-token` v3.3.0
is SHA-pinned and requests a short-lived, tap-scoped token; no personal credential
or broad workflow write token is required. `update-homebrew-tap.py` opens an
idempotent PR and refuses to displace a newer stable formula. It never merges it.
Without this configuration, download the formula artifact and submit a reviewed
PR manually. Dry-run release jobs also exercise a temporary local formula on Linux amd64/arm64
and macOS Intel/arm64 using local archives. This does not publish a prerelease
formula or require a public stable release. Those jobs must actually pass; static
branch tests alone do not qualify installations. Detailed setup is in
[Homebrew tap configuration](homebrew-tap.md).

## Exact asset inventory

Every format below belongs to the **same** release, together with Complete
Corresponding Source. The formula is a post-publication workflow artifact destined
for the tap, not a release asset. No already published alpha.1 asset is changed.

Stable `v0.1.0` (20 assets):

```text
git-ez_v0.1.0_linux_amd64.tar.gz
git-ez_v0.1.0_linux_arm64.tar.gz
git-ez_v0.1.0_darwin_amd64.tar.gz
git-ez_v0.1.0_darwin_arm64.tar.gz
git-ez_v0.1.0_freebsd_amd64.tar.gz
git-ez_v0.1.0_freebsd_arm64.tar.gz
git-ez_0.1.0_amd64.deb
git-ez_0.1.0_arm64.deb
git-ez-0.1.0-1.x86_64.rpm
git-ez-0.1.0-1.aarch64.rpm
git-ez-0.1.0-freebsd14-amd64.pkg
git-ez-0.1.0-freebsd14-arm64.pkg
git-ez-0.1.0-freebsd15-amd64.pkg
git-ez-0.1.0-freebsd15-arm64.pkg
git-ez_v0.1.0_source.tar.gz
SHA256SUMS
provenance.json
dependencies.json
sbom.cdx.json
distribution-inventory.json
```

Prerelease `v0.1.0-alpha.2` (20 assets; no tap update):

```text
git-ez_v0.1.0-alpha.2_linux_amd64.tar.gz
git-ez_v0.1.0-alpha.2_linux_arm64.tar.gz
git-ez_v0.1.0-alpha.2_darwin_amd64.tar.gz
git-ez_v0.1.0-alpha.2_darwin_arm64.tar.gz
git-ez_v0.1.0-alpha.2_freebsd_amd64.tar.gz
git-ez_v0.1.0-alpha.2_freebsd_arm64.tar.gz
git-ez_0.1.0.alpha.2_amd64.deb
git-ez_0.1.0.alpha.2_arm64.deb
git-ez-0.1.0.alpha.2-1.x86_64.rpm
git-ez-0.1.0.alpha.2-1.aarch64.rpm
git-ez-0.1.0alpha2-freebsd14-amd64.pkg
git-ez-0.1.0alpha2-freebsd14-arm64.pkg
git-ez-0.1.0alpha2-freebsd15-amd64.pkg
git-ez-0.1.0alpha2-freebsd15-arm64.pkg
git-ez_v0.1.0-alpha.2_source.tar.gz
SHA256SUMS
provenance.json
dependencies.json
sbom.cdx.json
distribution-inventory.json
```

## Nonpublishing qualification from a work branch

The existing `release.yml` is registered on `main` with `workflow_dispatch`.
Select the work branch as the **workflow ref**, not only as a source input. On
this branch the optional `revision` input defaults to that ref. The callable CI
workflow also comes from the selected workflow ref. To avoid testing scripts and
workflow definitions from different revisions, omit `revision` or explicitly pass
the same branch, as below.

After separately authorizing/pushing the local branch (no tag required):

```sh
gh workflow run release.yml --repo nico97118/git-ez --ref feature/release-packaging -f revision=feature/release-packaging
gh run list --repo nico97118/git-ez --workflow release.yml --branch feature/release-packaging --event workflow_dispatch --limit 5
gh run watch RUN_ID --repo nico97118/git-ez --exit-status
gh run download RUN_ID --repo nico97118/git-ez --name release-assets --dir /tmp/qualified-assets
python3 scripts/verify-release.py /tmp/qualified-assets
```

The destination must be empty. Download `package-evidence-*` artifacts as well
for the individual native results; the build job retains its archive/source
rebuild evidence separately. A successful asset upload alone does not replace a
successful complete qualification job.

Manual dispatch cannot run publication: both `publish` and the remote Homebrew
update entry require a tag **push** event. This holds even if the publication
variable is enabled and even if the selected source revision happens to be tagged.
Only artifact retention occurs; there is no draft/public release, tag creation,
repository creation, tap PR or merge on this path. Normal source write permission
is unnecessary for these qualification jobs (`contents: read`).

GitHub requires the workflow to exist on the default branch for manual dispatch;
this prerequisite was verified read-only. The work branch must also exist remotely.
At this review it was absent remotely, so push authorization and a maintainer
trigger remain outstanding. No remote workflow was launched from this local task.
See [GitHub's manual dispatch documentation](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow).
