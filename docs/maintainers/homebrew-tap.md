# Homebrew tap and GitHub App setup

The public [tap repository](https://github.com/nico97118/homebrew-tap)
accepts a reviewed formula PR for each published stable version. Until the first
formula lands, use release archives or native packages.
Set `HOMEBREW_ENABLED=true` to qualify the local archives on Linux and
macOS and prepare a formula after automatic stable publication.
`HOMEBREW_TAP_UPDATES_ENABLED` separately controls the tap PR.

## Tap

1. Keep the GPL-3.0-only license and the installation instructions in the tap.
2. Keep the package name `git-ez` and the formula at `Formula/git-ez.rb`. The
   generator installs the official binary/manual and preserves LICENSE, NOTICE,
   third-party terms, inventories and Complete Corresponding Source directions.
3. Protect the default branch with reviewed PRs. Configure tap tests (`brew audit`,
   install, `brew test`, uninstall) for the intended Linux/macOS architectures.
   When enabled, the source release workflow tests local archives on four disposable runners;
   the tap tests additionally exercise published URLs/checksums.
4. Keep a single **stable-only** formula. Alpha, beta and RC releases use the
   official archives/native packages. There is no alpha or preview formula.

## GitHub App

Create an App owned by the maintainer account; it needs no external service or
webhook receiver. Disable webhooks if unused. Request repository permissions:

- Contents: read/write (create/update a formula branch).
- Pull requests: read/write (open an update PR).
- Metadata: read (GitHub's required baseline).

Grant no administration, workflow write or organization permission. Install the
App on **only `nico97118/homebrew-tap`**, not all repositories. Generate a private
key and configure the source repository `nico97118/git-ez`:

- Repository variable `HOMEBREW_APP_CLIENT_ID`: the App client ID.
- Protected `release` environment secret `HOMEBREW_APP_PRIVATE_KEY`: PEM key.
- Repository variable `HOMEBREW_TAP_UPDATES_ENABLED`: leave false until reviewed.

The `tap-pr` job selects the protected `release` environment and requests a
short-lived installation token scoped to `homebrew-tap`, Contents write and Pull
requests write. The private key is not exposed to compilation or qualification
jobs. No personal access token is needed. Rotate/revoke the App key through
GitHub settings; never commit it or include it in artifacts.

## Enable and operate

After a stable release has passed protected publication and remote verification,
`homebrew.yml` downloads/verifies its published assets, generates the formula,
and qualifies its native macOS installation. With tap updates disabled it retains
`homebrew-formula` for manual submission.

Enable `HOMEBREW_TAP_UPDATES_ENABLED=true` only after configuring the tap, App,
environment secret and tap checks. Any reviewers configured on `release`
must approve the job. The tap checkout uses its default branch. The bot
pushes a `git-ez-vX.Y.Z` branch and opens a PR with GitHub CLI. A retry
reuses a matching branch and PR. It stops on a conflicting formula or
a newer installed version. Review and merge the PR in the tap.
Prerelease publication and manual **release qualification** never invoke this job.
The separate Homebrew workflow can be retriggered for an already published stable:

```sh
gh workflow run homebrew.yml --repo nico97118/git-ez --ref vX.Y.Z -f tag=vX.Y.Z
```

Automatic publication dispatches the same standalone workflow on the published
tag. Check **Prepare stable Homebrew update** separately from **Main CI**.
The dispatch job uses `actions: write` without checking out code. Only the tap
job reads the App key. When tap updates are enabled, the `release` environment
must allow the selected stable tag for both automatic and manual runs.
This command neither creates nor pushes a tag.

Users can then use `brew install nico97118/tap/git-ez`, `brew update && brew upgrade
git-ez`, and `brew uninstall git-ez`. Announce these commands as available only
after the reviewed formula actually exists in the tap.
