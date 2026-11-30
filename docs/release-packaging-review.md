# Release packaging follow-up review

Review date: 2026-11-30. Branch: `feature/release-packaging`. This follows the
[initial qualification report](release-packaging-qualification.md), whose local
asset sizes/results remain a historical snapshot. The branch was subsequently
pushed with maintainer authorization. No release, tag, tap repository or published
formula was created by this follow-up. No engine, resolver,
provider, harness, runtime dependency or Go module file was changed.

## Final hosted qualification: passed

[Run 46396100335](https://github.com/nico97118/git-ez-go/actions/runs/46396100335)
passed on its first attempt for commit
`8759f1832d689395aaf806e6ca6810624dd7c251`, using `workflow_dispatch` on
`feature/release-packaging`. This supersedes the pending hosted results and
blockers recorded in the historical sections below.

- All six production compilation targets and complete native normal/race suites
  passed, including macOS Intel and Git 2.38 compatibility.
- Archive/source generation, integrity/tamper checks, offline reconstruction,
  Linux amd64/arm64 DEB/RPM qualification, macOS ARM/Intel archive qualification,
  and FreeBSD 14.4/15.1 amd64/arm64 native package jobs passed.
- Consolidation and verification of the complete 20-asset inventory passed.
- The four Homebrew installation checks were explicitly skipped as requested;
  Homebrew remains deferred, disabled by default and unavailable via a published tap.
- Publication and tap-update jobs were skipped. No public tag or release was needed.

Routine push/PR CI uses macOS ARM while retaining all six compilation targets.
Release qualification additionally runs the complete macOS Intel suite with a
20-minute normal-test per-package deadline. No engine or test assertion change
was needed. The earlier timeout and packaging failures remain documented below;
they are not counted as successful attempts.

The archive/native-package scope has no remaining hosted qualification blocker
for this commit. Publishing a release, merging the branch and activating Homebrew
remain separate maintainer decisions. This hosted result does not establish
compatibility with every older OS minor or change the documented OS support limits.

## Review findings and corrections

| Area | Finding | Correction / evidence |
|---|---|---|
| Installer/removal safety | A manual titled `GIT-EZ-OTHER` matched the old title-prefix heuristic. | Require the exact quoted or unquoted `GIT-EZ` title token. The fixture now proves both online replacement and independent uninstallation refuse the foreign manual before changing either file. |
| Manual qualification | Dispatching the work-branch workflow without an input silently selected `main` as source. | The optional revision defaults to the selected workflow ref. Documentation selects the work branch for the workflow itself, keeping workflow/CI definitions and source aligned. |
| ABI coherence | A single implicit FreeBSD major could not identify four native packages. | Supported majors are explicit (14/15); the running RELEASE/STABLE kernel selects generation, CURRENT is refused, filenames include the major, and both pkg manifests must identify the expected ABI and package version. |
| Evidence permissions | New Homebrew tests could not write into a directory created as root by a Linux container. | Create the evidence directory as the runner user before starting containers. Root-owned result files remain readable; subsequent user tests can create their own results. |
| Evidence retention | The build job's native archive/source-rebuild JSON was only in runner temporary storage. | Retain `package-evidence-build` explicitly, with missing evidence treated as an error. |
| Homebrew qualification | Testing only published URLs required a public stable release before any native formula test. | Existing four Linux/macOS release jobs also test the same formula renderer using local file URLs and a disposable local tap. No alpha formula, remote tap or publication is needed. |

The remote installer still checks HTTPS downloads, checksums and regular-file-only
archive structure before delegating. Its truncation guard, private temporary
storage, cleanup, option forwarding and return-code propagation are unchanged.
There remains exactly one standalone installation implementation. Neither script
changes shell/Git configuration, credentials or audits, elevates privileges, nor
recursively removes installation directories. Binary identification by its version
response and manual identification by its title remain documented conventions,
not cryptographic ownership proofs. Use trusted prefixes: POSIX shell checks do
not promise protection against hostile concurrent replacement of parent paths.
The manual/binary renames remain two file publications, not a multi-file transaction.
No receipt database, uninstall command in Go or recovery framework was added.

The small uninstaller can be freshly downloaded into a private temporary file and
run with `sh`, then discarded. The [concrete online-removal instructions](installation.md#removal-after-online-installation-with-no-retained-files)
need neither the original archive nor an old local script. They stop on download
failure and do not execute a potentially truncated pipe directly.

Complete Corresponding Source remains a separate asset with equivalent access in
the same release. All formats retain legal texts, Python reference attribution,
source directions, dependency inventories and SBOMs. Native payload verification
compares the binary, manual and legal/documentary files with their tarball. Adding
an ABI does not change source licensing or introduce another source bundle.
The checksum/inventory graph is unchanged and acyclic. No compatibility fallback
or duplicate historical metadata names were introduced.

## FreeBSD 14/15 decision

Implement the extension: four package/qualification VM jobs, one for each of
`14/amd64`, `14/arm64`, `15/amd64`, `15/arm64`. They reuse the **same two**
`freebsd_amd64` and `freebsd_arm64` tarballs built once by the original build job.
`pkg create` packages files only; no Go SDK, recompilation or strip is added to
these jobs. Each VM uses its own native Git dependency and package ABI. No ABI,
OSVERSION or dependency override is used, and CURRENT is explicitly excluded.

The pinned Go 1.27.4 linker records FreeBSD OSVERSION `1203000` (12.3-RELEASE).
Both existing and freshly cross-built FreeBSD executables were inspected and have
that ELF note. Builds disable CGO and use the existing CPU baselines. Together with
[Go's FreeBSD port documentation](https://go.dev/wiki/FreeBSD), these observations
support the inference that the same binaries can run on 14 and 15; they are **not
native execution proof**. Qualification must install the actual same binaries,
run direct/Git version and help/manual checks, and perform conflict-free merge,
rebase and cherry-pick in a real temporary repository. The required model settings
are local fixtures with an unreachable loopback endpoint; an unexpected need for
assistance fails instead of reaching a real model.

The selected package hosts are **14.4-RELEASE and 15.1-RELEASE**, on both CPUs.
As checked on the [FreeBSD support table](https://www.freebsd.org/security/#sup),
14.4 and 14.5 overlap until 2026-12-31. Building on the oldest maintained minor per
major follows the [FreeBSD package-build policy](https://www.freebsd.org/portmgr/policies_eol/)
and avoids claiming that a newer-minor package is installable on an older host.
The explicit native proof is for 14.4 and 15.1; later minors in those majors are
expected to retain compatibility, not individually certified by these four jobs.
Earlier minor versions are not certified. Advance the 14.x host to 14.5 when 14.4
retires; review this before actual publication. The existing pinned VM action
provides both architectures for these releases.

Additional cost over the first implementation: **two VM jobs and two pkg assets**,
with no extra production compilation and no new ordinary-PR VM job. Aggregate
FreeBSD qualification time is roughly twice the two-job matrix if individual job
times are comparable; parallel wall time depends on runner availability. Each job
retains its existing 50-minute timeout (an upper bound, not a measured runtime).
Maintenance adds one major ABI and its two result sets, plus minor/image/EOL review.
No generic packaging abstraction or second compilation pipeline was introduced.
Homebrew native tests reuse the four existing Linux/macOS package/archive jobs;
bottle downloads/install/test add time, with no additional runner job. Hosted
wall time and cost remain unmeasured until dispatch.

## Available qualification results

| Check | Result / boundary |
|---|---|
| `gofmt`, `go vet ./...`, `go mod verify` | PASS; no Go module/engine changes retained. |
| `CGO_ENABLED=0 go test ./...` | PASS; unchanged packages may use Go's normal cache, installer fixtures reran. |
| `CGO_ENABLED=1 go test -race ./...` | PASS; installer fixture package 53.7 s. |
| `scripts/build.py` | PASS for all six targets with `v0.0.0-rc.1`; 31 linked external modules per target. Compilation is not native execution. |
| Shell syntax, Python compileall, actionlint | PASS. |
| Package/version policy tests | PASS, including explicit 14/15 names, native-host selection and CURRENT refusal; no generic prerelease conversion added. |
| Native integrity / four-ABI static fixtures | PASS: synthetic complete 20-file inventory accepted; wrong ABI, wrong binary, missing pkg and unsafe native symlink rejected. These synthetic pkg containers are not genuine native package-generation results. |
| Homebrew static/preparation | PASS for stable-only policy, Ruby syntax and four target branches. Local-archive fixture preparation reports `native_install: false`; it is not brew installation evidence. |
| Common native Git smoke procedure | PASS in a disposable Debian arm64 container without Docker networking, using the previously generated real DEB. Includes installed version/help/manual, conflict-free merge/rebase/cherry-pick, removal and user sentinel preservation. No claim of new FreeBSD execution follows from that result. |
| Prior DEB/RPM arm64 and macOS arm64 archive results | See the initial report; these remain separate dated evidence and were not relabelled as new FreeBSD or Homebrew qualifications. |
| Actual four FreeBSD package jobs, Linux amd64, macOS Intel and native Homebrew | PENDING hosted dispatch; no successful remote run is claimed. |

Initial local checks exposed missing standard-library source/header files in the
temporary SDK. Matching SDK files were restored and the six-target build rerun
successfully. A sandbox module-cache stat write warning did not change the build
status. `build.py` also added graph-only go.sum entries; those generated additions
were discarded, preserving the original module files. The first native Git smoke
attempt failed because model configuration is required even for native-only work;
the test setup was corrected locally as described above. The engine was not changed.
Real model calls and paid model-service calls: **0**.

Private build, ELF-note, native container and preparation evidence is in ignored
`assessment/release-packaging-followup/`. Normal builds/tests do not consume it.

## Inventory, permissions and remote handoff

A complete stable or prerelease release now contains **20 assets**: six binary
tarballs, two DEBs, two RPMs, four ABI-specific pkg files, one Complete Corresponding
Source tarball, SHA256SUMS, provenance.json, dependencies.json, sbom.cdx.json and
distribution-inventory.json. The [two exhaustive inventories](release-engineering.md#exact-asset-inventory)
contain exact stable and alpha names. The formula remains a separate
post-publication workflow artifact, not an extra public release asset.

GitHub actions remain SHA-pinned. Generation and native qualification have only
`contents: read`, no model/App secrets and no persisted checkout credentials.
The protected tag-publication job alone has source-repository `contents: write`.
The tap App requests only tap Contents/Pull requests write after verified stable
publication, using the protected environment; it never merges. The
[tap/App setup instructions](homebrew-tap.md) prepare this configuration without
creating a repository. Stable-only and alpha.N/beta.N/rc.N policies are retained.

The workflow already exists on remote `main` with manual dispatch (verified via
read-only GitHub API). The work branch was absent remotely at this review.
Follow the [dispatch instructions](release-engineering.md#nonpublishing-qualification-from-a-work-branch)
after explicit approval to push that branch. Use `--ref feature/release-packaging`
so its workflow and reusable CI definitions are actually exercised. Manual dispatch
is excluded from both tag publication and the remote Homebrew update path even if
a source revision is tagged or publication variables are enabled.

Remaining blockers: authorization/push of the work branch and an actual successful
full GitHub qualification run; review native results for all four FreeBSD ABIs,
Linux amd64, macOS Intel and all four Homebrew targets. The tap/App still require
separate maintainer setup/approval before publication. No merge, tag, public/draft
release or remote tap update has been performed. This report does not declare
those pending native results passed.

## First hosted attempt after push authorization

The maintainer subsequently authorized the branch push and nonpublishing test.
Commit `9e4053d` was pushed, triggering [ordinary CI](https://github.com/nico97118/git-ez-go/actions/runs/46367719966),
and [release qualification](https://github.com/nico97118/git-ez-go/actions/runs/46367754006)
was manually dispatched with the same source SHA and work-branch workflow ref.
The referenced reusable workflow SHAs were confirmed against that commit.

Linux normal/race suites exposed a fixture/platform bug: when Darwin was simulated
on Linux, `/tmp` was unconditionally rewritten to `/private/tmp` although Linux
has no corresponding system alias. Prefix normalization now resolves an alias
only when the actual symlink exists and resolves to the expected private path.
The ordinary platform-mapping fixtures reproduce the Linux case; a new native
macOS regression verifies installation and removal through a real system alias.
The complete installer fixture suite passed in an isolated Linux arm64 container
with networking disabled, and the native macOS mapping/alias checks passed locally.
This preserves rejection of unexpected symlinks without requiring a macOS filesystem
layout on another OS. No engine change or relaxation of a failed assertion was made.

These first hosted failures are retained as evidence; they are not reported as
successful qualifications. Subsequent runs must qualify the corrected commit.
The initial asset-generation job separately passed archive integrity and the
Linux amd64 offline source rebuild before reaching its native-package inventory
checks. No publication, tag or remote tap update was performed.

The same first hosted build subsequently rejected the lifecycle fixtures as unsafe:
the fixture renamer retained original PAX `path` headers for long license paths,
which overrode the new root directory when reading the archive. Fixture generation
now copies the member and regenerates PAX path/size fields after changing them.
The strict native-input archive validator is retained. This issue affects test
fixture preparation, not the already verified production archives.

## Hosted candidate 100cbc4

The corrected ordinary push CI passed on all configured platforms. Its Git 2.38.0
normal suite initially hit a 1.2-second local HTTP fixture timeout; a targeted
retry of that job passed without engine or assertion changes. The initial log is
retained. The release-only [candidate run](https://github.com/nico97118/git-ez-go/actions/runs/46383387262)
then passed production archive/source generation, integrity rejection cases,
Linux amd64 offline reconstruction, Linux amd64/arm64 DEB/RPM lifecycle tests,
and the genuine FreeBSD 14.4/15.1 amd64 package jobs.

The native Homebrew test exposed an incorrect help assertion: it expected `Usage:`
although the real CLI prints `usage: git ez`. The formula test now checks the
actual CLI text. This does not change the executable or relax its version/hash
checks. Qualification must be repeated on the candidate containing this correction;
no Homebrew or remaining arm64 result is inferred from partial successes above.
Native package tests remain release-only; push/PR CI retains existing compilation
checks and small policy/installer fixtures without building release packages.

## Hosted candidate f3b84a3 and deferred Homebrew

[Run 46385872297](https://github.com/nico97118/git-ez-go/actions/runs/46385872297)
passed generation, archive/source integrity, the offline Linux amd64 rebuild,
DEB/RPM native lifecycle qualification on both Linux architectures, all four
FreeBSD 14.4/15.1 amd64/arm64 package qualifications, both macOS archive checks,
and final consolidation/verification of the 20 assets. All four native Homebrew
checks also passed before the maintainer deferred that integration. Publication
and the remote tap update were skipped.

The overall run failed in the unchanged general Go suite on macOS Intel:
`internal/agent` exhausted its package-wide 15-minute timeout. The test active
when the deadline expired had run for only 21 seconds. The subsequent race suite
passed the same package in 888.552 seconds, close to the normal-suite limit.
A failed-job-only retry was requested without changing engine code, assertions
or timeouts; its outcome remains pending. The initial failure log is retained
in ignored local qualification evidence. This is not a successful overall run.

At the maintainer's request, Homebrew release checks and automatic formula
preparation now require `HOMEBREW_ENABLED=true`. It is disabled by default while
the tap is unprepared; its absence does not block archive/native-package releases.
The stable-only generator, separate manual workflow and tap/App setup instructions
remain preparatory. No additional formula or remote repository is created.
