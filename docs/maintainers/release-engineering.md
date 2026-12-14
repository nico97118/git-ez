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
exactly one SemVer `vMAJOR.MINOR.PATCH[-prerelease]` tag selects a release version.
Release engineering can also pass `--candidate-tag` with the full source SHA
and matching manifest version before the tag exists.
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
Native CI uses Linux amd64/arm64 and FreeBSD amd64. Releases also use Apple silicon. Separate quality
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

## From Release Please to publication

All actions are pinned by commit SHA. PR and qualification builds use read-only
tokens and do not receive release credentials. Release qualification uses the
exact landed source commit, without restoring PR Go caches. The release workflow
takes artifacts only from its own build and qualification jobs.

1. Use Conventional Commit PR titles and squash by default. Rebase is also
   supported. Preserve `BREAKING CHANGE:` and `Release-As:` in the landed
   commit message when applicable. Release Please uses SemVer and creates only
   the release PR. The bootstrap is `v0.1.0-alpha.2`. New series start at
   `alpha.1` automatically. See the [versioning matrix](#versioning-matrix)
   for automatic increments and [Promote release](#promoting-a-release)
   for channel changes.
2. Review the manifest and curated changelog in the bot's release PR.
   Release Please proposes the version. The same workflow moves the existing
   Keep a Changelog entries from `Unreleased` into that version's section and
   updates the links. It preserves the editorial text and the released history.
   For a manual repair, run
   `python3 scripts/release_candidate.py --prepare-changelog YYYY-MM-DD`
   on the release branch before merging. The release PR contains only the
   version manifest `cmd/git-ez/release-version.json` and `CHANGELOG.md`.
   Both staging and recovery require this manifest at the selected SHA and
   reject a tree that also contains the obsolete root manifest.
3. Merge the PR. With staging enabled, **Main CI** looks up the merged bot PR
   after the Linux smoke test. A match calls **Release engineering** in the
   same run. It rechecks the exact merge SHA, bot identity, labels, file list,
   manifest and changelog. The successful `Landed commit smoke` job for a push
   of this SHA to `main` is the prerequisite. Keep that job name in sync with
   `scripts/release_candidate.py`. Waiting for the entire caller would deadlock.
4. Packaging and native qualification run in parallel, including macOS ARM
   tests and archive checks. Intel macOS uses compilation and static checks.
   When both paths succeed, the `stage` job uses `release-staging` to create the tag and fill
   the draft. It verifies the tag target, compares existing assets before
   uploading missing files and verifies the downloaded checksum inventory.
5. Review the draft, its target, release notes, assets and prerelease flag.
   With `RELEASE_PUBLICATION_ENABLED` unset or false, publish the reviewed
   draft manually in GitHub Releases. This path needs no `release` deployment
   and does not trigger the automatic Homebrew update. With publication enabled,
   the `publish` job uses the `release` environment to reverify and publish
   that draft. Prereleases stay outside the stable Homebrew path.
   If publication moves to another date, correct the changelog date on `main`.

### Versioning matrix

Release Please considers the commits that landed on `main` since the last
release. With squash merges, the final squash message determines the type.
The bot groups changes into one proposal and uses the highest applicable
increment. For example, two fixes and a feature after `0.2.0` produce a
single proposal for `0.3.0-alpha.1`.

| Current version | Patch (`fix`, `perf`, `revert`) | Feature (`feat`) | Breaking change (`!` or `BREAKING CHANGE:`) |
|---|---|---|---|
| `0.2.0` | `0.2.1-alpha.1` | `0.3.0-alpha.1` | `0.3.0-alpha.1` |
| `0.2.0-alpha.1` | `0.2.0-alpha.2` | `0.2.0-alpha.2` | `0.2.0-alpha.2` |
| `0.2.0-beta.1` | `0.2.0-beta.2` | `0.2.0-beta.2` | `0.2.0-beta.2` |
| `0.2.0-rc.2` | `0.2.0-rc.3` | `0.2.0-rc.3` | `0.2.0-rc.3` |
| `0.2.1-alpha.1` | `0.2.1-alpha.2` | `0.3.0-alpha.1` | `0.3.0-alpha.1` |
| `1.2.0` | `1.2.1-alpha.1` | `1.3.0-alpha.1` | `2.0.0-alpha.1` |

These examples use Release Please 17.6.0 with the repository's
[configuration](../../release-please-config.json). The prerelease strategy
uses the configured suffix verbatim after a stable version. The numeric
suffix in `alpha.1` is required by native packaging and manual promotion.
Before 1.0, breaking changes request a minor increment. During a prerelease
with a nonzero patch number, a feature can move the proposal to a new minor
series, as shown above. Check the proposed version before merging.

Ordinary `docs`, `ci`, `refactor`, `build`, `test` and `chore` commits alone
do not trigger a release. Scope alone does not change this rule. For example,
`fix(deps)` triggers a patch and `chore(deps)` normally does not. A breaking
change marker can make an otherwise ignored commit eligible. A landed
`Release-As:` footer overrides automatic version selection. Use the manual
workflow below for routine channel changes.

### Promoting a release

In **Actions → Promote release → Run workflow**, select `main` and choose the
next channel. The workflow reads the published version from the manifest.
It needs no empty commit, version input or `Release-As:` footer.

| Published version | Select | Proposed version |
|---|---|---|
| `0.2.0-alpha.12` | `beta` | `0.2.0-beta.1` |
| `0.2.0-beta.3` | `rc` | `0.2.0-rc.1` |
| `0.2.0-rc.2` | `stable` | `0.2.0` |

Only adjacent transitions in the same version series are allowed. The source
tag must be on main and the target tag must be unused. Beta and RC include
the current changes on main. Stable requires the published RC tree to match
main except for `CHANGELOG.md` and `cmd/git-ez/release-version.json`. This
includes CI and documentation files. If anything else changed, qualify another
RC first. The PR check and release qualification repeat the comparison.

Review the PR linked in the workflow summary. It contains one bot commit
updating the manifest and dated changelog. When `Unreleased` is empty,
the release notes link to the promoted version. Merging the PR starts the
usual qualification and rebuilds artifacts with the selected version.
The workflow itself never tags, merges or publishes.

**Existing release PRs.** The workflow reuses the Release Please branch
and replaces a generated increment such as `alpha.2` with the selected
promotion. It checks the bot, pending label, generated file contents and
expected branch SHA before replacing the branch head with a lease. An
existing PR keeps its number and receives a new title and description.
Review the new diff and checks again. Hand-edited release files, unrelated
changes or a different pending series require maintainer review.

**Recovery.** Release Please and promotions share a concurrency group.
Automatic updates pause while the bot PR contains the promotion marker.
If main advances, rerun the same selection to regenerate the proposal.
To abandon it, close the PR and dispatch **Release Please** on main.
If GitHub requests approval for checks on a bot PR, approve the runs
after reviewing the changes.

### Activation and recovery

Environment names alone do not enforce approvals. Configure required reviewers
and restrict `release-staging` to `main` before automating draft creation.
For automated publication, configure reviewers on `release` and allow `main`
there too. A tags-only rule blocks this job because creating a tag does not
change the workflow ref. The optional Homebrew tap PR also uses `release`.
See [Homebrew setup](homebrew-tap.md) for manual tag dispatch.

Keep the existing required CI checks and add **Conventional PR title** after
verifying it runs on Release Please PRs. Keep squash and rebase enabled and
disable merge commits when configuring linear history.

Allow GitHub Actions to create pull requests in the repository settings.
Release Please uses the repository's `GITHUB_TOKEN` and creates the PR as
`github-actions[bot]`. Keep default workflow permissions read-only. The bot job
requests the write permissions it needs. Enable `RELEASE_PLEASE_ENABLED` and
dispatch Release Please on `main`. Approve the required workflow runs on the bot
PR if GitHub puts them in an approval-required state. Enable
`RELEASE_STAGING_ENABLED` only after a nonpublishing qualification rehearsal and
review of the environment settings. With staging disabled, a manual dispatch
with `stage=true` rehearses candidate selection and qualification without
creating a tag or draft. `RELEASE_PUBLICATION_ENABLED` enables the
separate publication job. Verify the environment rules before enabling it.
Release Please pauses while the version in the manifest has yet to be published.
Publishing the current version resumes preparation without waiting for another
push. A manual publication triggers `release.published`, including for prereleases.
Automated publication uses `GITHUB_TOKEN`, which suppresses downstream release
events, so the successful `publish` job is followed by a direct call to the
same Release Please workflow. Homebrew runs independently for stable tags only.

Both paths read the manifest from `main`, ignore unrelated tags and confirm
publication through the releases API. Pushes and manual dispatches share the
same concurrency group and publication check. If the refresh fails, dispatch
**Release Please** on `main` to retry without republishing the release.
A new PR requires releasable changes since the published version.

For runner failures, rerun failed jobs in the same qualification run. For an
incomplete draft, rerun staging in that same run to reuse the original build
and its provenance. Release assets are retained for 30 days. A new
`workflow_dispatch` with `stage=true` on `main` rechecks the merged PR and the successful
smoke job and starts a fresh qualification. Use it when no draft assets need to be
reused. If previously uploaded files differ from a fresh build, the workflow
fails before uploading missing files. It does not replace assets or move tags.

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
before their packages can be published. Use the job results and evidence
artifacts for the exact release candidate.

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

Release-only jobs add two Linux native package runners, four FreeBSD VMs, one macOS ARM
archive/rebuild runner, and one lightweight consolidation job. Packaging uses no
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
and macOS arm64 using local archives. The formula still selects the Intel archive
on Intel Macs. This does not publish a prerelease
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

Select the workflow ref and pass its full source commit SHA. Leave `stage`
unset or false. This path retains artifacts and qualification evidence without
creating a tag, draft, or tap PR.

```sh
gh workflow run release.yml --repo nico97118/git-ez --ref WORK_BRANCH -f revision=FULL_SHA
gh run watch RUN_ID --repo nico97118/git-ez --exit-status
gh run download RUN_ID --repo nico97118/git-ez --name release-assets --dir /tmp/qualified-assets
python3 scripts/verify-release.py /tmp/qualified-assets
```

Download the `package-evidence-*` artifacts for the individual native results.
Asset consolidation and the complete native qualification must both succeed.
