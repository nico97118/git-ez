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
- Review the [public contracts](../compatibility.md#compatibility-and-migrations)
  even before 1.0.0. Document incompatible changes and migration steps in the
  affected guide and the `BREAKING CHANGE:` footer.
- Alpha, beta and RC are optional at every major. Choose them when testing
  would benefit users, especially before breaking changes. Published versions
  only advance. A beta can go straight to stable.
- Prereleases have no independent support lifetime. A new prerelease does
  not retire the current stable. Only stable versions go to Homebrew.

## Support and maintenance

The latest stable series is current. Before 1.0, interfaces may change on
any minor and support is best effort. The next stable retires the previous
0.x series immediately, even at 1.0.0. Compatible stable minors also replace
their predecessors after 1.0.

When a stable major replaces a stable major numbered 1 or higher, the
last minor of the previous major receives six months of transition support
from the new major's stable publication date. Subsequent minors do not
restart that period. Limit this overlap to one previous series. Resolve
any overlapping transition before another major release. There is no LTS
or guaranteed response time.

| Series | Eligible fixes |
|---|---|
| Current | Compatible fixes, regressions and security updates |
| Transition | Security and critical fixes such as data loss or repository corruption |
| End of life | No routine updates |

## Patch work

Land the fix and regression test on `main` first. Release directly from
`main` when it contains only compatible fixes. If newer work cannot ship
with the fix, or a previous series needs it, create `release/X.Y`
from the latest published stable tag of that series, then backport the fix
with `git cherry-pick -x` on a topic branch and open a PR against the
maintenance branch. Review compatibility and run tests on that branch.
An urgent or series-specific fix can start there. Port it to `main` in
a separate PR if applicable. Never merge an entire maintenance branch into
`main`. Handle security reports [privately](../../SECURITY.md).

Manual [version requests](release-engineering.md#promoting-a-release) and
proposal refreshes can target maintenance branches. The current pipeline
only qualifies publication from `main`. Do not use it to publish a maintenance
branch or redirect the default installation channels to an older series.
