# Homebrew tap and GitHub App setup

Preparation only: no repository or formula has been published by this work.
Maintainer approval is required before creating `nico97118/homebrew-tap`.
Homebrew is currently deferred. Leave repository variable `HOMEBREW_ENABLED` unset
or false: release qualification skips its four Homebrew checks and automatic
post-publication formula preparation. Set it to `true` only when resuming this
integration; `HOMEBREW_TAP_UPDATES_ENABLED` separately controls App-based tap PRs.

## Tap

1. Create the public `nico97118/homebrew-tap` repository only after approval. Add
   the project LICENSE for the GPL-3.0-only generated formula and a short README.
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
and qualifies its native macOS installation. With the enable variable false, it
only retains `homebrew-formula`; the maintainer can submit that file in a PR.

Enable `HOMEBREW_TAP_UPDATES_ENABLED=true` only after configuring the tap, App,
secrets, environment reviewers and tap checks. An update then requires environment
approval, creates/updates an idempotent PR, refuses to displace a newer stable
formula, and never merges automatically. Review the diff and checks before merge.
Prerelease publication and manual **release qualification** never invoke this job.
The separate Homebrew workflow can be retriggered for an already published stable:

```sh
gh workflow run homebrew.yml --repo nico97118/git-ez --ref vX.Y.Z -f tag=vX.Y.Z
```

When tap updates are enabled, the `release` environment must allow the selected
stable tag for this manual dispatch. The automatic path inherits `main` from
the release workflow. The tag input alone does not change the workflow ref.
This command neither creates nor pushes a tag.

Users can then use `brew install nico97118/tap/git-ez`, `brew update && brew upgrade
git-ez`, and `brew uninstall git-ez`. Announce these commands as available only
after the reviewed formula actually exists in the tap.
