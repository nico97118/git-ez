# CI and release engineering proposal

This proposal covers the Go project at `nico97118/git-ez`. It adapts ReSprint's
release PR, exact-commit qualification and draft release workflow to the native
test and package matrix already maintained for git-ez.

## Continuous integration

| Event | Checks |
| --- | --- |
| Pull request targeting `main` | Keep the current named required checks, complete native Go suites, race detection where supported, installed CLI checks, Git 2.38 compatibility and all six production builds. Keep native macOS ARM here. |
| Ordinary push to `main` | Validate workflows, build Linux amd64 and run a CLI startup smoke test on the landed commit. |
| Authorized release candidate | Run the complete native suite on the exact landed SHA, including native macOS Intel. Qualify the distributed packages and archives on their target platforms. |
| Manual CI or release qualification | Select the workflow and a full source SHA. Keep the same checks as the automatic path being reproduced. |

Cancel superseded runs for the same PR. Keep push and release runs independent so
a subsequent merge cannot cancel evidence for a candidate. Keep the required
check names during migration and verify them against a real PR, including a PR
opened by Release Please. Retain Go's package-level parallelism and the existing
native timeouts until representative runs justify a change.

In [the baseline run](https://github.com/nico97118/git-ez/actions/runs/46421244435),
macOS ARM took 17m45s, FreeBSD 11m13s, Git 2.38 compatibility 6m57s, and the six
production compilations 6m21s. Record queue time, setup and test durations
separately. For runner failures, retry the affected qualification on the same
source SHA. Diagnose failed assertions using the retained native logs. Keep Intel
compilation in routine CI and require native Intel execution for publication.

## Versions and release PRs

Start with `main`, SemVer tags prefixed with `v`, and the published
`v0.1.0-alpha.2` as the bootstrap baseline. Select the next prerelease explicitly.
Before activation, test the chosen prerelease progression and the treatment of
breaking changes during the 0.x series. Preserve existing tags and release history.

Require Conventional Commit PR titles and linear history. Use squash by default
and support rebase merges. Release Please reads the landed commit message, so
retain `BREAKING CHANGE:` and `Release-As:` footers there when applicable. Check
the final message in the squash and rebase acceptance cases.

Run Release Please in PR-only mode with `skip-github-release: true`. Review the
bot's permissions and verify that the chosen identity triggers required CI.
Keep `CHANGELOG.md` and its curated `Unreleased` entries as the source for public
notes. Prototype how the release PR moves those entries into the versioned
section, leaves a fresh `Unreleased` section and updates comparison links.
Verify that generated commit summaries do not duplicate the curated notes.
Ensure the section date reflects actual publication if the draft waits for review.

## From merge to verified draft

1. After successful push CI, match the exact landed SHA to a merged Release
   Please PR into `main`. Verify same-repository bot branch identity, pending
   release label and the single version transition in the manifest. Apply the
   same checks to manual recovery. Permit one staging run at a time per version.
2. Build the candidate once from that SHA using the existing packaging scripts.
   Extend the release builder to take the validated candidate version before a
   public tag exists. Carry version, commit, repository, source archive reference
   and checksums through qualification. Keep development snapshots ineligible
   for publication.
3. Qualify normal and race suites wherever supported, the Git 2.38 minimum,
   native Linux and macOS archives, Debian and RPM installation, and FreeBSD
   14/15 packages on both architectures. Retain the package and corresponding
   source artifacts from the same build. Reuse an existing successful result only
   when it proves the same check for the same source and, where applicable, the
   same artifact digest.
4. After qualification and approval to create the tag, use the protected release
   environment to create or resume the draft. Require the tag to resolve to the
   qualified SHA, upload missing assets, download them again and verify the
   manifest. Fail on a competing tag or changed asset bytes. Keep artifact builds
   read-only and restrict release write credentials to the protected job.
5. Publish the verified draft after explicit approval and without rebuilding.
   Update the stable Homebrew tap only after a stable release is public, using a
   tap PR. Drafts and prereleases do not advance the stable formula.

The automatic merge trigger replaces tag pushes as the normal entry point.
Retire the old tag trigger when the new path is enabled so the tag created by
staging cannot start a second release. Keep a documented manual recovery path
that requires the same evidence and approval as the automatic path.

## Delivery and acceptance

1. Land the CI split and verify required checks on a real PR and an ordinary
   merge. Record durations and confirm that a second push does not cancel the
   earlier push run.
2. Add the Conventional Commit check, Release Please configuration and SemVer
   fixtures with automatic staging disabled. Verify bot PR CI, changelog
   reconciliation and exact merge detection for squash and rebase.
3. Add candidate build, qualification and draft recovery tests. Exercise an
   ordinary merge, a release PR merge and a negative manifest-only change in
   Actions. Rehearse native job recovery and a partial upload without moving a
   tag or replacing assets. Compare the qualified package inventory with the
   current release pipeline.
4. Review the Actions evidence before enabling automatic staging and authorizing
   the first tag. Keep publication behind a separate maintainer decision.
