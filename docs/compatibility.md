# Compatibility

## Requirements

Git-ez requires **Git 2.38+** and ships six CGO-disabled executables: Linux,
macOS and FreeBSD, each on amd64 and arm64. Choose the executable for your
OS and architecture. The installer uses your existing Git and operating system.
See [installation](installation.md) for distribution formats and setup.

## CLI and configuration contracts

Use the [manual](man/index.html) for command syntax and the
[configuration table](configuration.md#all-settings) for supported `ez.*`
keys, defaults and limits. Git applies its normal scopes and includes.
A local provider setting does not clear an inherited endpoint or key.
Use `git ez probe --offline` to check the effective destination.

[`git ez setup`](configuration.md#first-setup) writes repository settings by
default. Spell out `--global` to edit user defaults. Cancellation or end of
input before saving returns 130. A successful save returns 0 unless the
user chooses a live probe, in which case its exit status applies.
A successful save alone confirms neither authentication nor model compatibility.
Use native `git config` for scripts. The prompts can change.

For scripts, spell out long options. Abbreviations can become ambiguous
when new options are added. Attach optional arguments as `--log=5`,
`--gpg-sign=KEY` or `-SKEY`. A bare `--log` or `-S` leaves the next word
as the target, including in `git ez merge -yS topic`.

Conflict resolution defaults to interactive
review and `--ui=auto`. Pass `--assume-yes` (`-y`) for automatic approval.
`--quiet` only changes reporting. It does not approve proposals.

- Usage errors, invalid configuration and unmet startup conditions normally
  return 2. A stopped automatic integration returns 1. An interrupted
  interactive resolution returns 130. Native continuation preserves Git's
  exit status while Git retains control.
- Git keeps its own output streams. Human messages, colors and progress
  can change. Use `--run-id-file` and [audit JSON](audit/execution-summary.md#json-output)
  to follow a specific integration. Diagnostics go to stderr.
- A [live probe](usage.md#test-the-provider) can produce a failure report
  with exit 1. An [offline check](usage.md#check-settings-offline) can
  succeed without a key. Neither tests resolution quality.

### JSON for automation

Request `--format=json` explicitly. Read one object from stdout and handle
the exit status separately. Check the version for each report before
reading its fields. Allow additional fields and ignore JSON key order.

| Command | Contract |
| --- | --- |
| `probe --offline` | [Configuration check v1](probe-offline-v1.schema.json) |
| `probe` | [Live compatibility report v1](probe-live-v1.schema.json) |
| `audit list` | [Run list v1](audit/run-list-v1.schema.json) |
| `audit ID show` | [Execution report v2](audit/execution-report-v2.schema.json) with [summary v1](audit/execution-summary-v1.schema.json) |
| `audit ID conflicts [NUMBER-OR-ID]` | [Conflict view v2](audit/conflict-view-v2.schema.json) |

Use a fresh `--run-id-file` path for each operation. Keep its exit status
even if no ID is published. With the full ID, `audit ID show` returning 0
means the report was read successfully. Check
`execution_summary.outcome.exit_code` for the original result.
A missing metric or a null value does not imply zero.

### Compatibility and migrations

The [release policy](maintainers/release-policy.md#development-on-main)
applies to documented commands, options, defaults, exit codes, output
streams and configuration keys, including their types, limits and precedence.
Prompts, completion internals and the on-disk journal are implementation
details. Use the published reports for automation.

Each JSON contract has its own version. Within a version, producers can
add optional fields. Removing or renaming a required field, changing its
type, nullability or meaning, or emitting values outside a documented
enumeration requires a new version. Stop on unsupported versions.

- [Live probe migration](usage.md#test-the-provider) — handle exit 2 before
  parsing stdout. Older live JSON has no `schema_version`. Both live and
  offline reports now use version 1 with different schemas.
- [Audit migration](audit/execution-summary.md#read-the-report-in-ci) —
  export old reports before upgrading from v1. A v2 report with an
  incomplete or contradictory outcome is rejected even in an archive.

## Git behavior

Git-ez delegates integration to native Git and uses its configuration, hooks
and signing. Use a recent Git release. Repository formats and extensions need
to be supported by the installed Git executable.

### Signoff and cryptographic signatures

Continuing a conflicted `rebase --signoff` on older Git versions can omit the
requested `Signed-off-by` trailer. Use Git 2.46 or newer when the replay must
retain that trailer. Git-ez does not reject `--signoff`, edit messages, amend
commits or repair rebase metadata to compensate.

[Git 2.46.0 release notes](https://github.com/git/git/blob/v2.46.0/Documentation/RelNotes/2.46.0.txt)
identify the upstream correction. Stock 2.38.0, 2.38.5 and 2.43.0 lose the trailer
in the qualified conflict case; 2.46.0, 2.51.0 and 2.54.0 preserve it. Maintenance releases
and vendor backports have not been exhaustively bisected.

A signoff trailer is text, not a GPG or SSH cryptographic signature. Regression
tests verify real SSH signatures with explicit and configured keys, explicit
signing disable, signing failures, target signature checks and retained empty
commits. Successful GPG signing is outside that test coverage.

### Rebase and cherry-pick options

Git-ez maps rebase `--empty stop` to native `--empty=ask` for compatibility
with Git 2.38 and 2.43. Recent Git may warn that `ask` is deprecated.
Autosquash requests interactive rebase explicitly. Git-ez does not expose
the newer native cherry-pick `--empty` option.

## Platforms and qualification

The release build uses the Go SDK pinned in [`.go-version`](../.go-version).
Build flags explicitly use
`GOAMD64=v1`, `GOARM64=v8.0` and `CGO_ENABLED=0`.

| Target | Upstream/runtime expectation | Qualification limit |
|---|---|---|
| Linux amd64 | Go's Linux kernel floor is 3.2; x86-64 v1 baseline, no AVX requirement. Static ELF, no glibc dependency from git-ez. | Such an old kernel is not certified by current tests. Native Git and host tools have their own requirements. |
| Linux arm64 | ARMv8.0-A, using the Linux arm64 kernel ABI; the general Go Linux floor does not imply that every architecture existed on kernel 3.2. Static ELF. | Current Linux arm64 execution does not certify old kernels, embedded configurations or user-space emulators. |
| FreeBSD amd64 / arm64 | Go's port matrix lists 12-STABLE and later branches. Native syscall/kernel ABI and standard system facilities are required; ELF is statically linked. | No oldest FreeBSD release is yet certified for git-ez. Upstream Go port support is not a claim of git-ez qualification or continued FreeBSD security support. Prefer maintained releases. |
| macOS amd64 / arm64 | Go 1.27 requires **macOS 13 Ventura or later**; amd64 v1 / ARMv8.0 CPU baselines. System libraries remain runtime prerequisites even with CGO disabled. | The minimum macOS release has not been exercised. A binary built on a newer host is not evidence of execution on macOS 13. |

Sources: [Go minimum requirements](https://go.dev/wiki/MinimumRequirements),
[Go 1.27 release notes](https://go.dev/doc/go1.27),
[Go on FreeBSD](https://go.dev/wiki/FreeBSD). Upstream floors can change with an
SDK update and must be reviewed before changing `.go-version`.

The platform requirements above describe what the binaries expect at runtime.
Native qualification records actual execution on a particular OS, architecture
and Git version. Cross-compilation and archive inspection establish that an asset
can be built; a version floor from Go is not a git-ez certification.

The native integration layer relies on Git, Unix process facilities and
filesystem permissions. Agent shell commands and user validation commands
require the tools used by the target repository. Consult
[CI organization](maintainers/ci.md) for the test matrix and
[qualification](maintainers/qualification.md) for the acceptance checks and open gaps.

FreeBSD native packages target the FreeBSD 14 and 15 ABIs. Check
[FreeBSD's support table](https://www.freebsd.org/security/#sup) for maintained
versions and [GitHub Releases](https://github.com/nico97118/git-ez/releases)
for available assets. A FreeBSD CURRENT run helps diagnose forward compatibility.
See [release engineering](maintainers/release-engineering.md) for distribution gates.
