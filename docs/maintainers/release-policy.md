# Release policy

A stable release is a recommended installation target. A prerelease is an
opt-in build for evaluation. This distinction also applies before 1.0.
See [release engineering](release-engineering.md) for the operator procedures.

## Development on main

Review the following before merging a release PR. The maintainer owns these
decisions. CI validates the release files and runs full qualification after merge.

- [ ] Check the branch, diff, version, comparison link and dated release notes.
      Wait for the previous publication and check that its changes are excluded.
- [ ] Confirm the first 1.0 release is intentional and has an explicit
      `Release-As` footer for 1.0.0 or a numbered prerelease of it.
- [ ] When promoting an RC to stable, compare against the published RC tag.
      Only the manifest and changelog may differ. Otherwise request another RC.

Published tags are immutable. Versions on a series increase in SemVer order.
A pending stable proposal can become a beta of the same version because that
stable has never shipped.

- Release Please continues the current channel unless explicitly redirected. Fixes can ship as
  patches on main. Features start a minor. Breaking changes start a minor
  before 1.0 and a major afterward. Even 0.99.0 can advance to 0.100.0.
- Before 1.0.0, review command syntax, exit codes, configuration and
  documented machine-readable output for compatibility and document migrations.
- Alpha, beta and RC are optional at every major. Choose them when testing
  would benefit users, especially before breaking changes. Published versions
  only advance. A beta can go straight to stable.
- Prereleases have no independent support lifetime. A new prerelease does
  not retire the current stable. Only stable versions go to Homebrew.
