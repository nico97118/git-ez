# Changelog

Release Please generates new entries from Conventional Commits.

## [0.5.1](https://github.com/nico97118/git-ez/compare/v0.5.0...v0.5.1) (2026-12-21)


### Bug Fixes

* **cli:** identify invalid revisions in Git diagnostics and audits ([87d95be](https://github.com/nico97118/git-ez/commit/87d95be136e5c951f243d9a578a88f3e1dd28f85))
* **cli:** report a missing command handler directly ([08129bf](https://github.com/nico97118/git-ez/commit/08129bf0dccd29bd05228b66ce3d92f5be4b84ee))

## [0.5.0](https://github.com/nico97118/git-ez/compare/v0.4.0...v0.5.0) (2026-12-20)


### ⚠ BREAKING CHANGES

* **probe:** Live probes now return 2 with empty stdout for invalid provider URLs, CA bundles and native Ollama options that previously produced a failed report with exit 1. Check the exit status before parsing stdout.

### Features

* **cli:** explain provider failures and suggest what to check ([4ce9a15](https://github.com/nico97118/git-ez/commit/4ce9a15229368cf106234da44b9b765c427e596f))
* **config:** guide first-time users from a missing model to a local check ([c17e7b9](https://github.com/nico97118/git-ez/commit/c17e7b9af3fe59638518b3450427a7f1bd8d360f))
* **probe:** inspect effective model settings without contacting a provider ([fb1cb7d](https://github.com/nico97118/git-ez/commit/fb1cb7dba08eae0ed3b882d5ece8874c18a019de))
* **probe:** publish the live JSON report as schema version 1 ([1b61202](https://github.com/nico97118/git-ez/commit/1b6120296a9a522eeef13be93bf89e1373d4b242))
* **probe:** suggest a next step for each failed compatibility check ([f7bcbd5](https://github.com/nico97118/git-ez/commit/f7bcbd5fd06fda7bc9085f81f645e84253482cbf))
* **setup:** guide repository configuration and support --global ([6ab0032](https://github.com/nico97118/git-ez/commit/6ab0032a20b9385ab365b1c1e0ea06cf930fc9e1))


### Bug Fixes

* **agent:** classify provider timeouts and Ollama HTTP failures ([377a64c](https://github.com/nico97118/git-ez/commit/377a64c2b109cab771b2df4a9af03417cfff17e3))
* **agent:** distinguish model and tool request limits ([87f2422](https://github.com/nico97118/git-ez/commit/87f242240dd582ad8246a59daddcd9026c612455))
* **agent:** distinguish truncated replies from context and response size limits ([ff11153](https://github.com/nico97118/git-ez/commit/ff1115308a28b4f6ce9c6cd73651f26249068c5a))
* **audit:** reject incomplete or contradictory execution outcomes ([7437b2b](https://github.com/nico97118/git-ez/commit/7437b2be2751358d1ff724cc5138acc525d7c19a))
* **cli:** explain Git preconditions before starting an integration ([f932ba1](https://github.com/nico97118/git-ez/commit/f932ba125ff40b1952cb36971a3619e76f9fcb62))
* **cli:** explain malformed replies and incomplete conflict resolutions ([a3e603b](https://github.com/nico97118/git-ez/commit/a3e603b4d1fbd63a5edab15df1de2cb59e5f8348))
* **cli:** guide failed continuations using the observed index ([0811e9d](https://github.com/nico97118/git-ez/commit/0811e9d0264cfb485e64aa4cdd201950e0a3ca07))
* **cli:** preserve revision arguments after optional flags ([1559878](https://github.com/nico97118/git-ez/commit/15598781c91316dd41909f66a8ab53b60bf35794))
* **cli:** report staged resolutions and retained stash conflicts accurately ([25138bf](https://github.com/nico97118/git-ez/commit/25138bf3306d69773990e6444ca727d417809c97))
* **cli:** suggest native continuation only for an identified Git operation ([10f198a](https://github.com/nico97118/git-ez/commit/10f198a39604a3133adaf8895a73350bbe9f7d4e))
* **config:** reject unusable provider ports before connecting ([4c2fa67](https://github.com/nico97118/git-ez/commit/4c2fa6795011827c6cc202ea27851d0b636d0d5a))
* **engine:** recheck staged entries and Git state before continuation ([f2bf6ba](https://github.com/nico97118/git-ez/commit/f2bf6baf26f178564f02522e9848ede99dbcdccb))
* **engine:** reject concurrent index changes before requesting a proposal ([eec911a](https://github.com/nico97118/git-ez/commit/eec911aee6f078c9e5514828fdb35a5ff3f5fe52))
* **probe:** reject invalid provider settings before live checks ([06f283b](https://github.com/nico97118/git-ez/commit/06f283ba8508c89d3164ebee36535ee22751e09b))
* **rebase:** keep the observed replay position through conflict admission ([f02e598](https://github.com/nico97118/git-ez/commit/f02e59881e4810d35786d2d1ff09e7ac21f14f2a))
* **rebase:** require a verified replay position before resuming assistance ([90ef6f9](https://github.com/nico97118/git-ez/commit/90ef6f92cbb2df90b861f8a8ae08ce56368271bb))
* **staging:** let Git release its index lock on interruption ([95dafbe](https://github.com/nico97118/git-ez/commit/95dafbe51b86f079827d33da25589d1588a354c5))

## [0.4.0](https://github.com/nico97118/git-ez/compare/v0.3.2...v0.4.0) (2026-12-19)


### Features

* **audit:** browse conflicts by default on compatible terminals ([f243d1c](https://github.com/nico97118/git-ez/commit/f243d1cfbb73968b9cc81a6f1dc30988577174a7))
* **audit:** show saved patches with review diff colors ([77662d5](https://github.com/nico97118/git-ez/commit/77662d5ed38d473115d048f069e0d418667ce55d))
* **demos:** let users try the recorded rebase in a live terminal ([cbf67e2](https://github.com/nico97118/git-ez/commit/cbf67e2faed3a71df3e877be8d0fabeda67e7fcb))
* **review:** clarify what Enter does after conflict analysis ([81d3e87](https://github.com/nico97118/git-ez/commit/81d3e87a58d16b0ea4552f8e9d96473861af5020))
* **review:** default to rich menus on capable terminals ([8a19537](https://github.com/nico97118/git-ez/commit/8a195378c64791f2f0321acdc14550c0be95ed55))
* **review:** explain ours and theirs during rebase arbitration ([eb2b565](https://github.com/nico97118/git-ez/commit/eb2b565894a29b96cba981473ccd33e170d01b46))
* **review:** highlight only the active menu choice in cyan ([2b7caf6](https://github.com/nico97118/git-ez/commit/2b7caf63f1ff3c98cc224cad6510dc13ab4685d7))
* **review:** show check results and the full approval scope ([40302d2](https://github.com/nico97118/git-ez/commit/40302d2c42a232d8d6b82438bc83d940b6e2ea3b))
* **review:** show the retry budget after a failed check ([ec10e32](https://github.com/nico97118/git-ez/commit/ec10e3282c975ff4f48ee86b79e3389ae6dd8344))


### Bug Fixes

* **cli:** show the operation error before the audit hint ([c133eb0](https://github.com/nico97118/git-ez/commit/c133eb03da7c0ede67771d90a0ed0d4d4bc1d277))
* **review:** keep check logs visible until dismissed ([d618b92](https://github.com/nico97118/git-ez/commit/d618b9261aa48679e9fce9d040a448b7249ca0ad))

## [0.3.2](https://github.com/nico97118/git-ez/compare/v0.3.1...v0.3.2) (2026-12-19)


### Bug Fixes

* **proposal:** identify residual conflict markers by line and symbol ([5824ab2](https://github.com/nico97118/git-ez/commit/5824ab2e924f4ce9f4fe4c9d7fb9e0130e129907))
* **proposal:** reject only newly added Git conflict separators ([e43886e](https://github.com/nico97118/git-ez/commit/e43886efdf27f35d7bb24e8f545292f19eb1c992))
* **rebase:** keep Git metadata independent of ez.maxFileBytes ([0a65ba4](https://github.com/nico97118/git-ez/commit/0a65ba41b37fe1f841a0659f8c311880cbbd3301))
* **resolution:** enforce a configurable 32 MiB file limit before staging ([38873ad](https://github.com/nico97118/git-ez/commit/38873ad4a7c243a7937dc6f9414d5783c0084b7d))

## [0.3.1](https://github.com/nico97118/git-ez/compare/v0.3.0...v0.3.1) (2026-12-18)


### Bug Fixes

* **homebrew:** let brew infer the stable version from archive URLs ([04bfffb](https://github.com/nico97118/git-ez/commit/04bfffb7be77fad50df56d27df2295947bed1e64))
* **release:** dispatch Homebrew independently on the published tag ([d2de732](https://github.com/nico97118/git-ez/commit/d2de7328aa6e71efe5085a69911d14c6aac59892))
* **release:** explicitly mark stable publications as latest ([6d74871](https://github.com/nico97118/git-ez/commit/6d748711cde5b27bca2c077caa2d7903d78e682a))

## [0.3.0](https://github.com/nico97118/git-ez/compare/v0.2.0-alpha.1...v0.3.0) (2026-12-18)


### ⚠ BREAKING CHANGES

* **review:** Revisions retain tracked changes as well as additions. Review the complete resulting proposal before accepting. Audit consumers should compare paths and patches across reviews instead of reading inherited_paths.
* **cli:** remove --check when continuing a merge, cherry-pick or revert. Run any manual validation separately before continuing. Rebase continuation still checks proposals at later conflicts.
* **check:** --check no longer runs after integration or without a proposal. Use git ez rebase main && make test to test a completed rebase. Execution report and conflict view v2 remove final_validation. Read execution_summary.validation for counts and detail.reviews[].validation for individual results. Read v1 reports with the original executable.
* **cli:** The --repo option has been removed. Replace git ez merge main --repo DIR with git -C DIR ez merge main. Relative file arguments now resolve from DIR. Use absolute paths to keep files in the original directory.
* **audit:** Detailed audits require jsonl-v2. Use the git-ez version that produced a jsonl-v1 directory or archive to inspect it. Existing files are left untouched.
* **audit:** Detailed audit readers require schema 4 with layout jsonl-v1. Existing files are left untouched.
* **cli:** Move the run ID before show, inspect or export. Use a full ID or a unique prefix of at least eight characters.

### Features

* **agent:** tailor prompts to the active Git operation ([776a113](https://github.com/nico97118/git-ez/commit/776a1130bf7a888593906a8e4ee6302b5a047ec8))
* **audit:** archive completed runs before publishing the local report ([0bf356a](https://github.com/nico97118/git-ez/commit/0bf356af39e56f32297817924186f48f8b486280))
* **audit:** correlate model actions with conflict attempts ([1b37a46](https://github.com/nico97118/git-ez/commit/1b37a4672ae286fe6a12455dc92d30d95deafa24))
* **audit:** enable run-wide JSONL storage for assisted commands ([3abe026](https://github.com/nico97118/git-ez/commit/3abe026c9b483cf74410db224a14542313aadda7))
* **audit:** expose run and conflict views in text and JSON ([754de34](https://github.com/nico97118/git-ez/commit/754de34202c24efeef4a6414499b9e26abe7fce8))
* **audit:** navigate runs and conflicts interactively ([4bceef8](https://github.com/nico97118/git-ez/commit/4bceef8507174f1a6f2b3e2843d97e8ffcd0432b))
* **audit:** preserve observed conflicts and selected resolution patches ([172cf17](https://github.com/nico97118/git-ez/commit/172cf17b75b839274ad6b5bbcefe35ae6a4ca2bd))
* **audit:** read and verify ZIP evidence without extracting the archive ([3edd0da](https://github.com/nico97118/git-ez/commit/3edd0da008353cfc325517a14839b31a6af050f4))
* **audit:** read shared logs and legacy evidence per attempt ([28d6841](https://github.com/nico97118/git-ez/commit/28d68414e10193e818e4572aeff493963a9cfd60))
* **audit:** record per-conflict model assessments ([877faf6](https://github.com/nico97118/git-ez/commit/877faf69dbc246bbd81bfc8ba9049034916352e5))
* **audit:** verify staged resolutions and record integration outcomes ([cfcdb31](https://github.com/nico97118/git-ez/commit/cfcdb312704e157c3405943b08989ce6f2cb3f8c))
* **check:** validate conflict proposals before staging in both modes ([6d32b09](https://github.com/nico97118/git-ez/commit/6d32b09210b1bc1b31f5925de265c13d4d1d02e5))
* **cli:** introduce run-first audit command grammar ([684e6fa](https://github.com/nico97118/git-ez/commit/684e6fa3b7c59021499c2eb3317a71065422137b))
* **cli:** reduce default resolution progress output ([3ecf83e](https://github.com/nico97118/git-ez/commit/3ecf83e4bf9d4f1b3257aff9dbc573761ab563db))
* **merge:** record conflicts and resolutions separately ([e6b1590](https://github.com/nico97118/git-ez/commit/e6b1590815c4b0b54144762ef107a28756b91956))
* resolve revert and stash pop conflicts ([b206872](https://github.com/nico97118/git-ez/commit/b206872b0a18fcb91fb95a525f525b8492aa9e46))
* resolve revert and stash pop conflicts ([#28](https://github.com/nico97118/git-ez/issues/28)) ([b206872](https://github.com/nico97118/git-ez/commit/b206872b0a18fcb91fb95a525f525b8492aa9e46))
* **revert:** resolve conflicts and continue reverts ([8f5c5fb](https://github.com/nico97118/git-ez/commit/8f5c5fbcf2f560f26ca3c2703ea76fc18532b5d2))
* **review:** open check logs on demand ([229f69c](https://github.com/nico97118/git-ez/commit/229f69cb05740edef3798b6fc1ea2cb44bf2edf8))
* **review:** open the full diff first in rich review ([eadb229](https://github.com/nico97118/git-ez/commit/eadb229618e493f0cd142305a3719dfe91ad2635))
* **review:** revise conflict proposals in place ([1b70af3](https://github.com/nico97118/git-ez/commit/1b70af381ebb54d71ba1989e0344b826f633a166))
* **review:** share an adaptive theme across rich prompts ([cecea1b](https://github.com/nico97118/git-ez/commit/cecea1b323714b3a21521b55f6afa073a79616e9))
* **review:** show model and confidence together ([7b5dbd9](https://github.com/nico97118/git-ez/commit/7b5dbd9479de2b8ee750fde7571013b96fa717af))
* **review:** streamline plain proposal review ([35cdb49](https://github.com/nico97118/git-ez/commit/35cdb499cd5e225541c4885a58c806ff5dc9c3a8))
* **review:** summarize revisions after editor changes ([1429a17](https://github.com/nico97118/git-ez/commit/1429a171753a5bac0088f30a282ebd4549301900))
* **stash:** resolve conflicts from stash pop ([dbd7a7b](https://github.com/nico97118/git-ez/commit/dbd7a7b9393ff5c510e8b7517d2a51db35536efc))
* **terminal:** condense operation results and audit links ([3fd8a18](https://github.com/nico97118/git-ez/commit/3fd8a1885292cf3946f0af9356935d7ade15aca2))


### Bug Fixes

* **agent:** let models recover from unknown tool calls ([e8318f1](https://github.com/nico97118/git-ez/commit/e8318f1605aad25608cd3306ae76b6defcd60467))
* **agent:** lower the compression threshold after context rejection ([234981a](https://github.com/nico97118/git-ez/commit/234981acd7f59bd3e2bd6449262429e78b2e8c18))
* **audit:** derive command success independently of Git completion ([88bdd40](https://github.com/nico97118/git-ez/commit/88bdd400682054293f4621fa94de927bbe39a00e))
* **audit:** distinguish human revisions from model proposals ([ada7e79](https://github.com/nico97118/git-ez/commit/ada7e79cf31982f1b7f34e2aa77646ea9e24c387))
* **audit:** keep the previous manifest if an update exceeds 16 MiB ([5da542f](https://github.com/nico97118/git-ez/commit/5da542f271d98fee84e843cd8e2508a97c9bd5e8))
* **audit:** open archives under /tmp and /var on macOS ([df11cde](https://github.com/nico97118/git-ez/commit/df11cde40c6b685bef87646ae8fc94ac281a95f2))
* **audit:** preserve confidence scores and exact retry feedback ([3e6be77](https://github.com/nico97118/git-ez/commit/3e6be776a21fedb20fe530a64ef3936a1ec985be))
* **cli:** preserve UI and conflict recording in continuation hints ([ab72305](https://github.com/nico97118/git-ez/commit/ab723050e414bd86d6630f2589183d69847de9e5))
* **cli:** report missing worktrees before loading model settings ([5f5ac1c](https://github.com/nico97118/git-ez/commit/5f5ac1ccd7f55ff3656be085ce4d282d4dd58b61))
* **cli:** reserve --continue --check for later rebase conflicts ([f0678d0](https://github.com/nico97118/git-ez/commit/f0678d0d70cbe5f561e5fbdf5a21b404ac3ba43a))
* **cli:** target the active worktree in recovery and audit commands ([90de156](https://github.com/nico97118/git-ez/commit/90de1568a2b5623bc8a7e895e45342a301d70e6a))
* **completion:** suggest audit IDs from the worktree selected by git -C ([fa382dc](https://github.com/nico97118/git-ez/commit/fa382dc9ae9fcb85216f0492df42d43316282f84))
* **docs:** preserve the cursor column in terminal playback ([45fdccb](https://github.com/nico97118/git-ez/commit/45fdccb0030760b2d9deb22789260804ac56c357))
* **engine:** include supporting file deletions before staging ([d037540](https://github.com/nico97118/git-ez/commit/d037540b960aa7a9be7a86dda9d65d90a4ffdfb1))
* **engine:** keep the selected model consistent throughout a run ([bc8e9a6](https://github.com/nico97118/git-ez/commit/bc8e9a67819c939a874022bcd3213fbd779b347b))
* **engine:** separate proposal checks from final validation ([80c2971](https://github.com/nico97118/git-ez/commit/80c29715b7363b9456f8424d258abfced2241a18))
* **engine:** unify proposal attempts and preserve failures during audit writes ([a930438](https://github.com/nico97118/git-ez/commit/a930438a9c67803b510618301d8e518937e0d954))
* **engine:** verify the approved index and Git state before continuation ([bdb7e8f](https://github.com/nico97118/git-ez/commit/bdb7e8f1818c54cc38e2b39a9d8b40ba68bcb111))
* **git:** preserve whitespace in repository paths ([824df7b](https://github.com/nico97118/git-ez/commit/824df7b33e90d4028c9ecbd6f0e164183676ad46))
* **git:** resolve the native AUTO_MERGE ref exactly ([1e33b8c](https://github.com/nico97118/git-ez/commit/1e33b8c02d53b99c253c88c20e465977191db446))
* **merge:** preserve long resolution messages and report finalization failures ([5072d3b](https://github.com/nico97118/git-ez/commit/5072d3b9a3d3a4cfc53e598c9a22c17b50b85465))
* **merge:** verify conflict evidence before recording a continuation ([9ed84eb](https://github.com/nico97118/git-ez/commit/9ed84eb363ac1241b0917af354e291bf6a71c967))
* **presentation:** translate the full rebase introduction on slide 14 ([c779496](https://github.com/nico97118/git-ez/commit/c7794961cc74ad0031008cfbff82726daf8ed837))
* **proposal:** share file checks and respect supporting file marker widths ([e4a46c9](https://github.com/nico97118/git-ez/commit/e4a46c9237d94d1f08f27f0b732f5ade39cb1f22))
* **review:** allow explicit approval after a failed check ([452dff1](https://github.com/nico97118/git-ez/commit/452dff111b358ebac88276a83683749d56a17972))
* **review:** allow explicit approval below the confidence threshold ([9242993](https://github.com/nico97118/git-ez/commit/924299398dc8f866a6e29fe6556bf02315f68bdf))
* **review:** flag new files left unchanged after a rejected proposal ([eb5d272](https://github.com/nico97118/git-ez/commit/eb5d2720539b33f0d2171d31898cc934030b68bf))
* **review:** show check results before approval ([4f28125](https://github.com/nico97118/git-ez/commit/4f281252793a9d77977bd0dac5662e45190a3505))
* **validation:** report proposal and final checks separately ([fd6db40](https://github.com/nico97118/git-ez/commit/fd6db40da303abfca74e57e98627b75c13911813))


### Performance Improvements

* **audit:** deduplicate repeated messages in session journals ([e825b3c](https://github.com/nico97118/git-ez/commit/e825b3cd10843f7e4cb387e4b4435c96c196436a))
* **audit:** publish conflicts without duplicating review metadata ([634e8a5](https://github.com/nico97118/git-ez/commit/634e8a5616771b8b8b4a06a43bc5e9066527865e))
* **audit:** retain verified proposal diffs and report storage usage ([6c25db5](https://github.com/nico97118/git-ez/commit/6c25db5a305fe48e23dba6ce224f77958b1c3e19))


### Miscellaneous Chores

* **release:** request 0.3.0 ([f8bc2b3](https://github.com/nico97118/git-ez/commit/f8bc2b3649094deb1535b3f03538373aab990834))


### Code Refactoring

* **audit:** require the shared JSONL layout for detailed evidence ([6e8f515](https://github.com/nico97118/git-ez/commit/6e8f51500f5ce7788f368e7c3844c71ddb342c72))
* **cli:** use git -C to select another worktree ([573fc13](https://github.com/nico97118/git-ez/commit/573fc133baae29dc5bfd8bb6109e5b15ac3a1a36))

## [Development notes through 2026-12-14](https://github.com/nico97118/git-ez/compare/v0.2.0-alpha.1...013d52be03ca6caf4c342ab58a8a6cc75272a51e)

These notes cover work after v0.2.0-alpha.1 up to the switch to generated
entries. They preserve the original editorial descriptions.

### Added

- Promote a published alpha, beta or release candidate through a reviewed release PR without manually creating an empty commit.
- List worktree audits as versioned JSON with full execution IDs, conflict counts and journal availability using `git ez audit list --format=json`.
- Explore conflicts from the audit selector with `c` or open `audit conflicts --ui=rich` directly.
- Read assisted conflicts, selected diffs and tool timelines with `audit conflicts [number-or-id]` in text or JSON.
- Link tool activity to individual reviews and reuse repeated messages in local session logs.
- Review optional per-file model strategies, reasons, confidence and risks.
- Compare verified index entries with committed blobs and warn near audit export limits.
- Inspect the original conflict and selected changes together in assisted audits.
- Resolve conflicts from `git ez revert COMMIT` and resume a manually resolved
  revert with `git ez revert --continue`.
- Review and stage conflict resolutions from `git ez stash pop` while keeping
  the stash entry available for inspection.
- Use `merge --record-conflict` to keep the raw conflicted merge and its
  resolution in separate commits for review. Both commits are signed when Git
  signs the native merge.

### Changed

- Require the stable release to match its release candidate except for the version manifest and changelog.
- Require `cmd/git-ez/release-version.json` for release staging and recovery.
- Read individual conflicts directly from audit archives without extracting them.
- Archive finalized assisted runs as `report.json` and `evidence.audit`. The local `audit_path` points to the verified archive when published.
- Consolidate completed conflict stops into shared JSONL logs and store diffs in `conflicts/`.
- Require the `jsonl-v1` layout for detailed audits in directories and archives. Earlier manifests without this layout are unsupported.
- Place the run ID before the audit command, e.g. `git ez audit <id> show`. All local audit commands accept unique ID prefixes of at least eight characters.
- Reduce audit storage after each conflict stop by keeping verified diffs in place of full proposal copies when safe.
- Distinguish human edits from the model assessment of the preceding proposal.
- Tailor model analysis and resolution instructions to the Git operation in
  progress, including the meaning of each conflict side.
- Warn when model confidence is below the automatic acceptance threshold.
  Interactive review still allows explicit approval. With `--assume-yes`,
  low-confidence proposals are blocked.
- Show the user check command and result in interactive review, including in
  quiet mode. State when no check was requested.
- Allow explicit approval after a failed user check in interactive review.
  Show a warning and the failure diagnostics before approval.
- Show a short check failure excerpt and open retained output with `l` in review.
- Focus the full diff in rich review. Tab preselects acceptance, or revision
  after a check or confidence warning. Add direct shortcuts for review actions.
- Show a compact review update with the edited file, revision and fresh check result.
- Summarize Git completion and final check status together, with one audit
  command. Show timings and token totals in verbose mode.
- Show the model name and its reported confidence on one line in proposal review.
- Put check results and failure excerpts first in plain review, with a compact
  action prompt when returning from the pager.
- Keep analysis, proposal and check progress concise. Show per-phase model
  details and completed model tool actions in verbose mode.
- Use the same focus and heading styles in rich forms and proposal review.
  Adapt the accent to the terminal background and keep focus visible with `NO_COLOR`.

### Fixed

- Start new prerelease series at `alpha.1` so the first build can be packaged and promoted.
- Retain the original resolution error when saving failed proposal evidence also fails.
- Report successful standalone resolution consistently without an unknown failure in the audit.
- Keep the final check marked as not reached when review stops after a proposal check.
- Reject unresolved short conflict markers in supporting files using their Git attributes.
- Include deletions of previously clean tracked files in automatically accepted resolutions.
- Preserve trailing whitespace when locating worktrees and relative CA bundles.
- Preserve the cursor column during line feeds in website terminal recordings.

- Keep short excerpts from both output streams when the final check fails.
- Ignore branches and tags named `AUTO_MERGE` when detecting a native
  resolution reused by Git rerere.
- Require native conflict evidence when resuming with `--record-conflict`.
  Preserve large merge messages and identify the native merge commit if
  recording the conflict and resolution fails.
- Preserve unstaged changes and untracked files allowed by Git when recording
  a merge conflict and its resolution.
- Let low-confidence model proposals reach interactive review through the
  Genkit adapter. The engine still enforces the threshold for automatic acceptance.

## [0.2.0-alpha.1] - 2026-12-11

### Security

- Build release binaries with Go 1.27.5 to include its standard-library security fixes.

### Fixed

- Preserve editor cleanup errors when saving the proposal audit also fails.
- Report proposal diff and conflict view errors and return to the review menu
  when it is safe to continue.

### Added

- Select a saved audit from an interactive terminal list and open its report
  in Git’s pager. Press `q` to leave the selector.

- In rich review, press `c` on a conflicted file to compare each side with
  the Git conflict base in your pager.

- Show the replay step, commit subject, and proposal revision when reviewing
  a rebase conflict.

- In rich review, press `e` to edit the selected file in Git’s editor. Saving
  a change updates the proposed diff and reruns the configured checks.

- Use `--ui=rich` for enhanced conflict review prompts on compatible terminals or
  `--ui=plain` for text prompts, including when continuing an operation.

- Stop assistance when the model reports that it needs a human decision,
  including with `--assume-yes`.
- Answer blocking questions during interactive resolution and keep those
  decisions as user instructions when revising the same conflict proposal.
- Use the same arbitration prompt when preliminary analysis needs a human
  decision, even if it cannot propose a strategy yet.

### Changed

- Use `git ez audit show` for execution summaries and `git ez audit inspect`
  for detailed assistance journals. The audit selector opens the summary with
  Enter and the journal with `i`. `git ez audit list` prints the execution table.
- Replace `git ez audit show --verbose` with `git ez audit inspect`.

- Return to the same selected audit after closing the report pager.

- Show the model summary and its self-reported confidence in plain review.

- In plain review, list the proposed files and line counts. Open the complete
  diff or the context for all conflicts on demand.

- Use Git’s color settings for captured proposal diffs, including when a pager is active.

- Show the model-reported confidence as a percentage in the rich review action menu.

- In rich review, highlight the selected action and failed checks, and keep
  arbitration options next to their consequences. Show line additions in green
  and deletions in red in the proposal summary.

- In rich review, focus the proposal actions first. Tab switches between the
  actions and the file list. Closing the diff pager returns to the same file.

- Leave the working tree and index in their current state when assistance stops
  or fails, including partial edits and any entries Git has already staged.
  Interactive revisions still restart from the original tracked conflict state.
  The audit reports a staging failure if checks fail after Git writes the index.

### Fixed

- Restore the terminal and exit when rich conflict review is interrupted by SIGINT.

- Tell the model which arbitration kinds are accepted so a blocking question
  can reach the user during analysis or resolution.
- Honor a human arbitration request after the resolver exhausts its tool budget.
- Retain the arbitration diagnostic if the user interrupts the same attempt.

### Removed

- Remove the option to delegate a blocking analysis question to the model.

## [0.1.0-alpha.4] - 2026-12-07

### Added

- Show the cumulative model token usage in the interactive spinner on a TTY,
  and announce the total tokens used (input and output) in the final summary
  of each assisted operation, so the context cost of a resolution is visible
  at a glance.
- Read the manual page from any installation with `git ez man`, which prints
  the embedded page in roff format. View it with `git ez man | man -l -` when
  the man search path does not cover the installation prefix.
- Recover from providers that reject a model request as longer than their
  context: git-ez compresses the conversation natively and resends it from the
  last completed turn, up to two times. When recovery is exhausted, the error
  reports the last reported input size and the `ez.modelContextTokens` value
  to lower, and the in-progress merge, rebase, or cherry-pick remains in place
  to resume.
- Announce context compression in the terminal when the conversation is
  summarized to fit the model context, so the action is visible in default
  interactive mode, not only in the audit log.
- Recognize more provider wordings for context-length rejections, including
  TGI, LiteLLM, Bedrock, DeepInfra, Novita, Z.ai, Tencent and gateway
  payload-size 413 errors, and never classify throttle or output-cap
  messages, so requests these providers reject as too long are compressed
  and resent instead of failing opaquely.
- Treat a provider rejection returned with an empty error body as a
  context-length rejection for HTTP 400 and 413, so gateways that drop the
  body of an oversized request still trigger the bounded compression and
  resend.

### Changed

- Raise the default `ez.modelContextTokens` from 32768 to 65536 so
  large-context models are not compressed earlier than necessary. The setting
  stays optional; set it explicitly for smaller models, and context-length
  recovery still corrects a too-high declaration.
- Add fullscreen projection to the conference presentation and keep speaker
  notes out of the audience view.
- Jump to any slide from the presentation selector, grouped by part.
- The installer reports whether `man git-ez` can already find the manual and
  shows the `MANPATH` hint only when the man search path does not cover the
  installed manual.

### Fixed

- Keep slide numbers continuous across parts in the presentation selector.

## [0.1.0-alpha.3] - 2026-12-05

### Added

- Add a bilingual project website with terminal demos and a standalone
  42-slide conference presentation.

- Complete Git-Ez commands and options in Bash and Zsh with scripts generated
  by `git ez completion`.
- Generate Git-Ez completion for Fish 4.0.2 or newer with `git ez completion fish`.

- Highlight interactive review, proposed diffs, validation, audit reports,
  provider probe and help in capable terminals. Set `NO_COLOR` for plain text.

- Export a finalized audit as a compressed `.audit` file and inspect it
  outside the original repository.

- Query a final JSON report at `ez/audits/<id>/report.json` for each integration,
  including native successes. Use `--run-id-file` to identify the exact report
  in CI.

- In interactive mode, review a conflict analysis and optionally give guidance
  before generating the first resolution proposal for each conflict set.

- Resolve and stage existing conflicts with `git ez resolve`, then review the
  staged changes and continue the operation with native Git.

- Record automatic conflict resolutions and the model used in a commit trailer.
  Set `ez.commitTrailer=false` to disable it.

### Changed

- Keep audit events, repeated analysis attempts and tool evidence in shared
  files. Command output is retained in up to two files per agent session, with
  byte ranges in the event log for scripts and exported audits.

- Pass validation as one shell command, for example `--check 'go test ./...'`.
  Git-Ez runs it with `/bin/sh -c` and accepts Git-Ez options after it.

- Review assisted conflict resolutions by default. Scripts that apply eligible
  proposals automatically must pass `--assume-yes` (`-y`). The former
  `--interactive` option has been removed.

- Separate the proposed diff, model summary, and validation in interactive
  reviews with whitespace and styled headings.

- During assisted resolution, show the model and phase, display request waits on a
  temporary terminal line, and keep a transcript of completed tool actions.

- Report Git completion and final validation separately, and show a command
  to open the exact published audit.

- Use consistent interactive menus and explain unavailable acceptance next to
  the available actions.

- Align audit list columns in the terminal while keeping full audit IDs.

- Include native execution reports in the current worktree’s audit list.

- Keep detailed audits under `ez/audits` in the worktree’s Git directory.

- Open the latest report for the current worktree with `git ez audit` or
  `git ez audit show`. Use `--repo` to select another worktree.

- Show the current rebase commit in guided conflict analysis and present context,
  strategy, uncertainty, and actions in separate terminal blocks.

- Source builds report the declared release version and identify untagged or modified Git checkouts in `--version`.
- Use `nico97118/git-ez` for GitHub releases and installation.
- Run native macOS release qualification on Apple silicon. Intel Mac archives
  remain available with build and static archive verification.

### Fixed

- Keep interactive prompts on separate lines when terminal input or output
  is redirected.

- Validate local check settings before native continuation and allow standalone checks without a valid model configuration.
- Preserve clean submodule entries already integrated by Git while resolving unrelated conflicts.
- Run a requested final check when native rebase continuation completes after an interactive stop.
- Stop interactive review when a validation command changes the proposal it checked.
- Include edits hidden by index hints in assisted proposals and show proposed contents for files omitted by the Git diff.
- Preserve unrelated symbolic links already integrated by Git during assisted resolution.
- Stop with a clear error when a model provider returns more than 16 MiB of response data.
- Allow interactive conflict resolution when the repository contains unrelated, clean submodules.
- Verify automatically staged resolutions before continuing Git, including executable modes and deletions.
- Keep prerelease Debian and RPM filenames consistent with their checksums after
  upload to GitHub Releases.
- Reject unresolved conflict markers when a file uses a shorter Git conflict marker width.

## [0.1.0-alpha.2] - 2026-11-30

This prerelease adds native Debian, RPM and FreeBSD packages to the existing
binary archives and Complete Corresponding Source. Download native packages
from the GitHub release. Homebrew distribution starts with a stable release.

### Added

- Standalone offline installers and uninstallers in all six binary archives.
- Release preparation for Debian, RPM and FreeBSD 14/15 packages using the same
  precompiled binaries, with native installation qualification gates.
- Stable-only binary Homebrew formula generation and an opt-in tap update PR workflow.

### Changed

- Run native macOS Intel tests during release qualification, using macOS ARM for
  routine CI while retaining all six production compilation targets.
- The online installer delegates installation to the downloaded archive installer.
- Structured release metadata uses lowercase names: `source.txt`, `build.json`,
  `dependencies.json`, `sbom.cdx.json`, `provenance.json`, `source-manifest.json`.
  The new installer cannot install the old v0.1.0-alpha.1 archive format;
  `--version` is supported starting with the first release adopting the new format.

### Fixed

- Resolve macOS installation-prefix aliases only when the corresponding system
  symlink actually exists and points to the expected private directory.
- Refuse replacement or removal of unrelated manuals whose title merely starts
  with `GIT-EZ`.
- Manual release qualification defaults to the selected workflow branch rather
  than silently packaging `main`.

## [0.1.0-alpha.1] - 2026-11-29

First public prerelease of the standalone Go implementation of git-ez.

### Added

- Native Git merge, rebase and cherry-pick orchestration, including continuation
  and model-assisted proposals for eligible text conflicts.
- Interactive proposal review with acceptance, rejection and revision feedback.
- Proposal verification and optional user-supplied validation commands before
  accepting assisted changes.
- Ollama and OpenAI-compatible providers, including OpenRouter configuration,
  with a compatibility probe.
- Local LLM-focused audit records, offline inspection and execution summaries
  with explicit availability of model usage metrics.
- Checkout locking, managed process cancellation and restoration of rejected
  proposals when process cleanup is confirmed.
- Installation script, manual and binary archives for Linux, macOS and FreeBSD
  on amd64 and arm64; corresponding source, checksums and dependency inventories.

### Requirements and limitations

- Git 2.38 or newer is required.
- This is an experimental alpha. Model-generated resolutions can be incorrect;
  review proposals and use project-specific validation.
- Native qualification and minimum-OS coverage vary by platform. Cross-compilation
  alone does not establish native execution or production readiness.

[0.2.0-alpha.1]: https://github.com/nico97118/git-ez/releases/tag/v0.2.0-alpha.1
[0.1.0-alpha.4]: https://github.com/nico97118/git-ez/releases/tag/v0.1.0-alpha.4
[0.1.0-alpha.3]: https://github.com/nico97118/git-ez/releases/tag/v0.1.0-alpha.3
[0.1.0-alpha.2]: https://github.com/nico97118/git-ez/releases/tag/v0.1.0-alpha.2
[0.1.0-alpha.1]: https://github.com/nico97118/git-ez/releases/tag/v0.1.0-alpha.1
