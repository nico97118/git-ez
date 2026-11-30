# Release packaging qualification

This is the initial 2026-11-29 evidence record. The current FreeBSD 14/15 matrix,
20-asset inventory and follow-up results are in the
[targeted review](release-packaging-review.md). Counts and limits below describe
the original snapshot, not the current release policy.

Status: implementation prepared on `feature/release-packaging`; **not yet fully
qualified for publication**. No tag, remote branch, release, tap repository or
formula was published by this work. No engine/resolver/LLM behavior was changed.

## Decisions and evidence boundaries

The existing Python release scripts, six CGO-disabled builds, Complete
Corresponding Source, checksums and protected draft-publication flow are retained.
The archive's POSIX installer is the sole installation implementation. The online
script verifies/downloads/extracts then delegates; its exit status is propagated.
The uninstaller removes only identified regular binary/manual files, checks both
before deleting either, and preserves shared directories and user data.

Native Linux packaging uses pinned MIT-licensed nFPM 2.49.0. FreeBSD uses native
pkg create for ABI major 15 on each architecture. Configurations are in
`scripts/packaging/`. No format recompiles or strips the distributed executable.
The full verifier compares hashes, file paths, permissions, source directions,
license texts and documents between native payloads and tarballs.

The lowercase renames are `source.txt`, `build.json`, `dependencies.json`,
`sbom.cdx.json`, `provenance.json` and the additional `source-manifest.json`.
README.md, LICENSE, NOTICE, SECURITY.md and SHA256SUMS retain conventional names.
The old online copy/install implementation was removed; no old archive fallback,
duplicate metadata names or archive-format version was added. Existing published
assets are untouched. Exact stable/prerelease inventories, version mappings and
checksum DAG are in [release engineering](release-engineering.md).

Homebrew uses one stable formula, four binary archive selections, declared Git,
licenses/attributions, a manual and a minimal functional test. Prereleases do not
update it. The tap returned 404 with the available connection; its creation,
permissions and publication require maintainer action. The disabled-by-default
GitHub App PR automation uses a tap-scoped short-lived token and never merges.

## Local results

The host is macOS arm64 with Go 1.27.4. Linux arm64 runs inside Docker's Linux VM;
containers execute arm64 binaries, not amd64 emulation. Cross-compilation of all
six targets is distinct from native execution.

- First snapshot: six binary tarballs plus complete source built successfully;
  both DEBs and both RPMs generated. Linux binary SHA-256 equality was checked for
  both formats and both architectures.
- Installer fixture suite passes, including the real shared offline installer,
  user/custom prefixes, invocation from another working directory, repeated
  installation, upgrade/downgrade, repeated removal, preservation of sentinels,
  ambiguous file refusal, archive rejection, delegation options/exit status and
  temporary cleanup. Platform discovery/transport use fixtures, not real GitHub.
- Debian arm64 and Fedora arm64: native version ordering passes for alpha.1,
  alpha.2, alpha.10, beta.1, rc.1, stable and next patch. Separate scripted package
  lifecycle tests pass install/upgrade/stable/downgrade/reinstall/removal.
- Actual final DEB/RPM arm64 binaries pass direct/Git version and help, manual discovery
  and native removal with user-data preservation. All package-owned files are checked
  absent after removal; modes and architecture/dependency metadata are checked.
- Actual offline system-prefix install/reinstall/removal passes under `/usr/local`
  inside a Debian container with Docker networking disabled.
- Repackaging both architectures twice with the same nFPM version produces four
  byte-identical DEB/RPM files; no binary is recompiled.
- Full release verification deliberately refuses the incomplete local inventory
  because the two FreeBSD packages are absent. The FreeBSD generator refuses the
  macOS host rather than relabelling or overriding an ABI.
- Initial Ubuntu minimal image testing failed manual discovery because `/usr/bin/man`
  was a minimization message. Debian slim initially excluded manual payloads through
  its dpkg configuration. The corrected Debian test image removes that exclusion;
  it passes with real man-db. These failures were environmental and were retained
  before retrying; production packages were not weakened to accommodate them.
- Python compile checks, POSIX shell syntax, actionlint, Ruby syntax and all four
  Homebrew URL/checksum branch tests pass. Static formula tests are not brew-native
  installation evidence.
- go vet, go mod verify and the complete CGO-disabled Go suite pass. Initial
  sandboxed full-suite execution failed local HTTP fixture binds (`operation not
  permitted`); rerunning with loopback permission passed. The native race suite also passes (longest reported package: agent, 343.8 s).
- The final functional-code snapshot passes archive/native Linux integrity checks and all eight
  release-tampering regressions. The macOS arm64 archive installs, discovers its
  manual through Git, uninstalls, and rebuilds byte-identically from the complete
  source with empty caches and dependency networking disabled.

## Remaining gates and limitations

- FreeBSD 15 packages have not been generated or installed locally: the available
  local host is not a released FreeBSD 15 environment. Both native CI VM jobs must
  pass before publication; FreeBSD 14/CURRENT pkg support is not claimed.
- Native amd64 package installation and macOS Intel archive qualification await
  hosted CI. Definitions do not establish successful runs.
- Actual Homebrew install/test/uninstall awaits a published stable release; Linux
  and Intel Homebrew native qualification also require tap CI. No tap is announced
  as currently available.
- Native package prerelease conversion currently admits alpha.N, beta.N and rc.N,
  plus nonpublishable local dev/snapshot builds. Arbitrary other SemVer prerelease
  identifiers fail explicitly; a general SemVer-to-pkg encoding is not supplied.
- FreeBSD manifests cannot encode Git >=2.38 as a range; they retain a native Git
  dependency and runtime checking. pkg/OS inputs remain mutable under the existing
  VM supply-chain policy; no hermetic pkg reproducibility claim is made.
- GitHub release workflow duration is unmeasured. Release-only cost adds two Linux
  package runners, two FreeBSD VM jobs, two macOS archive/rebuild jobs and a small
  consolidation job. Ordinary PRs add only policy/shell/installer tests; no native
  packaging matrix is added there. Production binaries still build only once.
- Configure the protected release environment as documented; keep publication
  disabled until review and all native gates pass. Create the tap only with
  maintainer authorization, configure its GitHub App and protections, then enable
  its optional update-PR variable. No personal token is needed.

These unresolved gates mean this report does not declare the complete requested
qualification finished. Packaging-only evidence does not close the project's
separate semantic-model or full platform acceptance gates. Real model requests: 0.

## Generated local assets

Snapshot version: `0.0.0-snapshot.8e873b3fca40`; source tree: `8e873b3fca40d1d3add2f52071c9844882d62828`.
These assets identify the recorded staged tree, are explicitly nonpublishable,
and are not a tagged release. There are 16 local files, versus 18 in a complete
release: both FreeBSD pkg files remain ungenerated here.

| Asset (target encoded in name) | Bytes |
|---|---:|
| `SHA256SUMS` | 1,632 |
| `dependencies.json` | 24,724 |
| `distribution-inventory.json` | 1,639 |
| `git-ez-0.0.0~snapshot.8e873b3fca40-1.aarch64.rpm` | 7,105,369 |
| `git-ez-0.0.0~snapshot.8e873b3fca40-1.x86_64.rpm` | 7,815,421 |
| `git-ez_0.0.0-snapshot.8e873b3fca40_darwin_amd64.tar.gz` | 7,680,108 |
| `git-ez_0.0.0-snapshot.8e873b3fca40_darwin_arm64.tar.gz` | 7,113,297 |
| `git-ez_0.0.0-snapshot.8e873b3fca40_freebsd_amd64.tar.gz` | 7,443,625 |
| `git-ez_0.0.0-snapshot.8e873b3fca40_freebsd_arm64.tar.gz` | 6,723,071 |
| `git-ez_0.0.0-snapshot.8e873b3fca40_linux_amd64.tar.gz` | 7,469,667 |
| `git-ez_0.0.0-snapshot.8e873b3fca40_linux_arm64.tar.gz` | 6,747,990 |
| `git-ez_0.0.0-snapshot.8e873b3fca40_source.tar.gz` | 36,331,572 |
| `git-ez_0.0.0~snapshot.8e873b3fca40_amd64.deb` | 7,578,338 |
| `git-ez_0.0.0~snapshot.8e873b3fca40_arm64.deb` | 6,893,682 |
| `provenance.json` | 659 |
| `sbom.cdx.json` | 17,614 |

The checksum file covers all 15 other local assets. The source tree and checksums
identify the tested snapshot; it is not a tagged release. The six tarballs include
both executable installers with mode 0755. Linux amd64 payloads were built and
inspected only; native Linux execution here is arm64. FreeBSD executables were
cross-compiled only. Real-model requests and paid-service calls: **0**.

## Commands run

- `gofmt -l cmd internal scripts` (no output), `go vet ./...`, `go mod verify`.
- `CGO_ENABLED=0 go test ./...`, then `CGO_ENABLED=1 go test -race ./...`, using
  local loopback permission for deterministic HTTP fixtures.
- POSIX `sh -n`, Python compileall, actionlint, `test-packaging.py`,
  `test-homebrew.py` (Ruby syntax, stable-only policy and four target branches),
  `test-native-integrity.py` (unexpected native symlink refusal).
- `release.py --snapshot` (runs build.py for six targets), `package-native.py
  --format linux`, repeated Linux packaging for byte reproducibility,
  `finalize-release.py`, `verify-release.py --archives-only`, `test-release.py`.
- `check-package.py` on macOS arm64: actual install/manual/uninstall plus offline
  empty-cache source rebuild, matching the distributed binary byte for byte.
- Debian/Fedora arm64 isolated container runs of `test-packaging.py --native`,
  `check-package-lifecycle.py`, `check-native-package.py`; Debian also runs
  `check-offline-system.py` without Docker networking.

Local private JSON/log evidence is retained under ignored
`assessment/release-packaging/`; normal builds/tests do not consume it. Neither
hosted GitHub CI, remote publication, actual FreeBSD 15 package generation nor
Homebrew-native installation is recorded as passed.
