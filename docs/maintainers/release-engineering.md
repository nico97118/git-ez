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

## From Release Please to publication

See [CI triggers](ci.md#workflow-triggers) for when each workflow runs and
[release policy](release-policy.md) for channel rules, support and backports.

1. Review the [release checklist](release-policy.md#development-on-main).
   CI checks the two changed files, manifest format and latest changelog entry.
   Release Please can overwrite manual edits. Merge the proposal in one commit.
2. After **Main CI** passes, Release Please creates a draft with the PR
   notes and applies `autorelease: tagged`. This label records draft creation.
   GitHub creates the remote Git tag only on publication. Subsequent pushes
   can already open or update the next proposal.
3. **Release engineering** uses the draft ID, tag and SHA from Release Please.
   The build checks the tag against the manifest at that SHA.
   Packaging and [full native qualification](ci.md#release-gates-and-hosted-validation)
   run in parallel on the landed commit with read-only tokens and no PR build cache.
4. Only then can the job in the `release` environment upload the qualified
   files to that ID. It checks the source on `main`, validates the draft and
   compares its notes with the committed changelog. It adds the GPL source
   notice once and compares every file, including
   `SHA256SUMS`, with GitHub's SHA-256 digests before publication.

### Proposals during qualification

A PR opened before the previous tag exists is provisional. Release Please
can include changes or a `Release-As` footer from the pending draft. Wait for
the published tag and post-publication refresh before merging. Review the
updated notes even if the PR checks pass.
For example, after tagging `v0.3.0`, a lone fix can change a provisional
`0.4.0` proposal to `0.3.1`. If no releasable commits remain, Release Please
can leave an obsolete PR open. Close it instead of merging or rerunning
its old checks. The next releasable change can start a fresh PR.

### Versioning matrix

Release Please makes one proposal from commits since the published tag.

| Published | Fix, perf or revert | Feature | Breaking change |
|---|---|---|---|
| `0.2.0` | `0.2.1` | `0.3.0` | `0.3.0` |
| `0.2.0-alpha.1` | `0.2.0-alpha.2` | `0.2.0-alpha.2` | `0.2.0-alpha.2` |
| `1.0.0-beta.1` | `1.0.0-beta.2` | `1.0.0-beta.2` | `1.0.0-beta.2` |
| `1.2.0` | `1.2.1` | `1.3.0` | `2.0.0` |
| `1.3.0-beta.2` | `1.3.0-beta.3` | `1.3.0-beta.3` | `2.0.0-beta.2` |
| `1.2.1-rc.1` | `1.2.1-rc.2` | `1.3.0-rc.1` | `2.0.0-rc.1` |

The [single Release Please configuration](../../release-please-config.json)
uses `versioning: prerelease` without a default `prerelease-type`. This keeps
stable versions stable and increments an active prerelease. Release Please
marks all 0.x drafts as prereleases on GitHub. Staging clears that flag for
unsuffixed tags before manual or automatic publication. Release Please
17.6.0 can carry the channel and counter into a new series, as shown above.
Ordinary `docs`, `ci`, `refactor`, `build`, `test` and `chore` commits alone
do not trigger a proposal. A breaking change or an explicit version can.

For the [first major](release-policy.md#development-on-main), include a
footer such as `Release-As: 1.0.0` or `Release-As: 1.0.0-beta.1` after a
blank line in the landed commit.

### Promoting a release

In **Actions → Release preparation → Run workflow**, choose the target
branch under **Use workflow from**. That branch must contain this workflow.
Leave `version` blank to refresh the release PR. To request a specific
version, enter it without the `v` tag prefix. No pending PR is required.

Use `MAJOR.MINOR.PATCH`, optionally followed by `-alpha.N`, `-beta.N` or
`-rc.N` with a positive counter. git-ez accepts this subset of SemVer
without leading zeros or build metadata. The version must be newer than
the version on the selected branch. Tags are shared across branches, so
the requested tag must be unused.

1. Merge the `release-request/…` PR, preserving its `Release-As` trailer.
   Its empty commit lets you promote an unchanged beta. You can also put
   the trailer in an ordinary PR.
2. On `main`, Release Please refreshes the release PR automatically. On
   another branch, run the workflow again on that branch with `version`
   blank. Review the release PR before merging. Only `main` starts
   automatic qualification and publication.

For example, request a patch on an existing maintenance branch and then
refresh the proposal after the request PR has merged.

```sh
gh workflow run release-please.yml --ref release/1.2 -f version=1.2.4
# After merging the request into release/1.2
gh workflow run release-please.yml --ref release/1.2
```

| Published | Enter in `version` | Result |
|---|---|---|
| `0.3.0` | `0.4.0-beta.1` | Start a beta for the next minor |
| `0.4.0-beta.1` | `0.4.0` | Promote the beta to stable |
| `0.4.0` | `1.0.0-rc.1` | Start the first major explicitly |
| `1.0.0-rc.1` | `1.0.0-rc.2` | Qualify changes since the first RC |

The last `Release-As` since publication pins the exact version even after
breaking changes. Land a newer footer to change it. After publication,
regular versioning resumes. Check [RC integrity](release-policy.md#development-on-main)
before requesting stable.

### Activation and recovery

Allow GitHub Actions to create PRs. Keep default permissions read-only.
Set `RELEASE_PLEASE_ENABLED=true` and run **Release preparation** on `main`.
Approve checks on the bot PR if prompted. Require **Conventional PR title**
alongside the existing checks. Use squash or rebase for linear history.

Allow `main` in the `release` environment and configure reviewers if needed.
This protects the upload and automatic publication job. Maintainers with
write access can publish an unfinished draft in the UI. Wait for successful
qualification, the source notice and all verified assets before publishing.
Set the repository variable `RELEASE_MODE` before merging the workflow
change. It replaces `RELEASE_STAGING_ENABLED` and `RELEASE_PUBLICATION_ENABLED`.

| Value | After a release PR lands on main |
|---|---|
| `disabled` or unset | Run Main CI without starting release engineering. |
| `draft` | Create a draft, qualify and upload for manual publication. |
| `automatic` | Create a draft, qualify, upload, verify and publish. |

Start with `draft` to check GitHub digests and approval rules. After manual
stable publication, [dispatch Homebrew](homebrew-tap.md#enable-and-operate).

- **Qualification failed** — Leave the draft unpublished. Retry failed jobs
  for a runner failure. For a software defect, review the fix and reconcile
  the manifest and changelog before abandoning the draft. Never retarget it.
- **Publication failed** — Use **Re-run failed jobs** to reuse the qualified
  assets for up to 30 days. Wait for any missing GitHub digest. A retry
  uploads only missing files and never moves a tag or replaces an asset.
  Published releases are checked read-only.
- **Artifacts expired** — Keep the draft unpublished. A manual qualification
  at its exact SHA can rebuild the files for inspection. Recovery after the
  retry window is manual. Verify the source, GPL notice and every digest
  before publishing, or abandon the draft and reconcile the release files.
- **Next PR missing** — Check for releasable commits since the latest
  tag and confirm `RELEASE_PLEASE_ENABLED=true`. Manual publication triggers
  `release.published`. Automated publication calls **Release preparation**
  directly because `GITHUB_TOKEN` suppresses that event. Retry preparation
  on `main` without republishing.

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

FreeBSD packaging uses the pinned MIT-licensed
[FreeBSD VM action](https://github.com/vmactions/freebsd-vm) on Linux.
The VM image and pkg repository can change. Ordinary CI disables copyback.
Release jobs copy back packages and qualification evidence. See
[CI coverage](ci.md#jobs-and-meaningful-steps) and the
[runner inventory](https://github.com/actions/runner-images).

## Homebrew handoff

The [tap workflow](homebrew-tap.md) consumes verified stable assets.
The generated formula is a workflow artifact, separate from the release.

## Exact asset inventory

Stable releases and prereleases each ship 20 files. Check `SHA256SUMS` for
the exact filenames and [package policy](#package-policy-and-build-tools)
for the native version formats.

| Files | Contents |
|---|---|
| 7 archives | Linux, macOS and FreeBSD for amd64 and arm64, plus Complete Corresponding Source |
| 8 packages | Two DEBs, two RPMs and four FreeBSD packages across both supported ABIs |
| 5 metadata files | `SHA256SUMS`, `provenance.json`, `dependencies.json`, `sbom.cdx.json`, `distribution-inventory.json` |

## Nonpublishing qualification from a work branch

Run **Release engineering** on the work branch. Optionally enter a full
commit SHA in `revision`. Manual runs build and test without creating a
tag, draft or tap PR.

```sh
gh workflow run release.yml --repo nico97118/git-ez --ref WORK_BRANCH -f revision=FULL_SHA
gh run watch RUN_ID --repo nico97118/git-ez --exit-status
gh run download RUN_ID --repo nico97118/git-ez --name release-assets --dir /tmp/qualified-assets
python3 scripts/verify-release.py /tmp/qualified-assets
```

Download the `package-evidence-*` artifacts for the individual native results.
Asset consolidation and the complete native qualification must both succeed.
