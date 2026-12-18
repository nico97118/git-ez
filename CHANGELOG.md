# Changelog

Release Please generates new entries from Conventional Commits.

## [0.3.0](https://github.com/nico97118/git-ez/compare/v0.3.1...v0.3.0) (2026-12-18)


### ⚠ BREAKING CHANGES

* **review:** Revisions retain tracked changes as well as additions. Review the complete resulting proposal before accepting. Audit consumers should compare paths and patches across reviews instead of reading inherited_paths.
* **cli:** remove --check when continuing a merge, cherry-pick or revert. Run any manual validation separately before continuing. Rebase continuation still checks proposals at later conflicts.
* **check:** --check no longer runs after integration or without a proposal. Use git ez rebase main && make test to test a completed rebase. Execution report and conflict view v2 remove final_validation. Read execution_summary.validation for counts and detail.reviews[].validation for individual results. Read v1 reports with the original executable.
* **cli:** The --repo option has been removed. Replace git ez merge main --repo DIR with git -C DIR ez merge main. Relative file arguments now resolve from DIR. Use absolute paths to keep files in the original directory.
* **audit:** Detailed audits require jsonl-v2. Use the git-ez version that produced a jsonl-v1 directory or archive to inspect it. Existing files are left untouched.
* **audit:** Detailed audit readers require schema 4 with layout jsonl-v1. Existing files are left untouched.
* **cli:** Move the run ID before show, inspect or export. Use a full ID or a unique prefix of at least eight characters.
* **cli:** Use git ez audit inspect instead of git ez audit show --verbose. Use git ez audit for the selector and audit list for the text table.
* **cli:** Remove --interactive and require --assume-yes for automatic conflict resolution. Pass --check a single shell command string.

### Features

* **agent:** announce context compression in the terminal ([c63be4d](https://github.com/nico97118/git-ez/commit/c63be4d89f1fb541f00fc7b3edf81e9cb5f23f24))
* **agent:** extend context-rejection classifier to more provider wordings ([42e6ec3](https://github.com/nico97118/git-ez/commit/42e6ec38a097502e85aa766f1763c6a622b5b739))
* **agent:** recover from provider context-length rejections ([5703960](https://github.com/nico97118/git-ez/commit/57039606034760ee1f9e61e9656d39cf1f8836a3))
* **agent:** tailor prompts to the active Git operation ([776a113](https://github.com/nico97118/git-ez/commit/776a1130bf7a888593906a8e4ee6302b5a047ec8))
* **agent:** treat an empty-body 400 or 413 as a context rejection ([22ac921](https://github.com/nico97118/git-ez/commit/22ac9215eea05ccdeb5abfc6e0f6f6b3831a2fed))
* **audit:** align audit listings in the terminal ([dfcafb3](https://github.com/nico97118/git-ez/commit/dfcafb3ff3fcab81ca729a03cad1ff2db325634e))
* **audit:** archive completed runs before publishing the local report ([0bf356a](https://github.com/nico97118/git-ez/commit/0bf356af39e56f32297817924186f48f8b486280))
* **audit:** compact session evidence into shared logs ([a8fdaa1](https://github.com/nico97118/git-ez/commit/a8fdaa10e78e5b883b2733447ec666307ae3619c))
* **audit:** correlate model actions with conflict attempts ([1b37a46](https://github.com/nico97118/git-ez/commit/1b37a4672ae286fe6a12455dc92d30d95deafa24))
* **audit:** enable run-wide JSONL storage for assisted commands ([3abe026](https://github.com/nico97118/git-ez/commit/3abe026c9b483cf74410db224a14542313aadda7))
* **audit:** export and inspect compressed audit archives ([b727551](https://github.com/nico97118/git-ez/commit/b727551af3a49dbac891e8e52da6520a3830258f))
* **audit:** expose run and conflict views in text and JSON ([754de34](https://github.com/nico97118/git-ez/commit/754de34202c24efeef4a6414499b9e26abe7fce8))
* **audit:** navigate runs and conflicts interactively ([4bceef8](https://github.com/nico97118/git-ez/commit/4bceef8507174f1a6f2b3e2843d97e8ffcd0432b))
* **audit:** preserve observed conflicts and selected resolution patches ([172cf17](https://github.com/nico97118/git-ez/commit/172cf17b75b839274ad6b5bbcefe35ae6a4ca2bd))
* **audit:** publish consolidated per-operation reports ([11a9f60](https://github.com/nico97118/git-ez/commit/11a9f60079fc4805a9c8e9c29cdc326690ef07ed))
* **audit:** read and verify ZIP evidence without extracting the archive ([3edd0da](https://github.com/nico97118/git-ez/commit/3edd0da008353cfc325517a14839b31a6af050f4))
* **audit:** read shared logs and legacy evidence per attempt ([28d6841](https://github.com/nico97118/git-ez/commit/28d68414e10193e818e4572aeff493963a9cfd60))
* **audit:** record per-conflict model assessments ([877faf6](https://github.com/nico97118/git-ez/commit/877faf69dbc246bbd81bfc8ba9049034916352e5))
* **audit:** verify staged resolutions and record integration outcomes ([cfcdb31](https://github.com/nico97118/git-ez/commit/cfcdb312704e157c3405943b08989ce6f2cb3f8c))
* **check:** validate conflict proposals before staging in both modes ([6d32b09](https://github.com/nico97118/git-ez/commit/6d32b09210b1bc1b31f5925de265c13d4d1d02e5))
* **cli:** add Bash and Zsh completion ([ca3510d](https://github.com/nico97118/git-ez/commit/ca3510d56999e1b882865a916faff1fdf8eea0ec))
* **cli:** add Fish completion ([b600eaa](https://github.com/nico97118/git-ez/commit/b600eaa5a645a77c756473e0806e5045e92def3d))
* **cli:** add opt-in rich terminal prompts ([401244b](https://github.com/nico97118/git-ez/commit/401244bd114f0e94bfb2d026f09d918be98c5b72))
* **cli:** browse audits in an interactive terminal selector ([b805c81](https://github.com/nico97118/git-ez/commit/b805c81e9ce74dc9f68e22276e8047c33c23b7ab))
* **cli:** edit proposed files from rich review ([9735000](https://github.com/nico97118/git-ez/commit/9735000b8007b7ef226edb16343d75d308f9facc))
* **cli:** introduce run-first audit command grammar ([684e6fa](https://github.com/nico97118/git-ez/commit/684e6fa3b7c59021499c2eb3317a71065422137b))
* **cli:** organize proposal review around files and actions ([049e423](https://github.com/nico97118/git-ez/commit/049e4230bdeec4c41e15a54def704d52793d8710))
* **cli:** reduce default resolution progress output ([3ecf83e](https://github.com/nico97118/git-ez/commit/3ecf83e4bf9d4f1b3257aff9dbc573761ab563db))
* **cli:** review conflicts by default and accept shell checks ([53dc74f](https://github.com/nico97118/git-ez/commit/53dc74f2e668f665f3b7cc2b7ce1d667be66e154))
* **cli:** separate audit summaries from journal inspection ([0ee05a5](https://github.com/nico97118/git-ez/commit/0ee05a50c5803f71b53506425334606334ce3d9e))
* **cli:** show rebase progress during proposal review ([baa2abc](https://github.com/nico97118/git-ez/commit/baa2abcd2824c3021ad4c3f027a6636de9b9bba1))
* **cli:** simplify plain proposal review ([4735588](https://github.com/nico97118/git-ez/commit/47355884383318585510ed816094c00fbb9d2d72))
* **cli:** view both sides of a conflict from rich review ([ca0d214](https://github.com/nico97118/git-ez/commit/ca0d2145a4a2c8c8eed58d8eb5d17e2d0d7793f4))
* **config:** raise the default model context capacity to 65536 ([74302f7](https://github.com/nico97118/git-ez/commit/74302f7aa0365ce0d9a06a24c97cc8d0261a2642))
* **interactive:** guide conflict resolution before proposal review ([6d75c0d](https://github.com/nico97118/git-ez/commit/6d75c0dacbf8f3b80b22248889e5eaf179af7409))
* **man:** embed the manual page and report its discoverability at install ([52d4ff9](https://github.com/nico97118/git-ez/commit/52d4ff912b64b5f97d3401316557b1eef144c228))
* **merge:** record conflicts and resolutions separately ([e6b1590](https://github.com/nico97118/git-ez/commit/e6b1590815c4b0b54144762ef107a28756b91956))
* **presentation:** jump across parts from the slide selector ([a017dc2](https://github.com/nico97118/git-ez/commit/a017dc20de1f8483e1e3b062f6a19651afda65dc))
* record automatic conflict resolution in commit trailers ([2cb277e](https://github.com/nico97118/git-ez/commit/2cb277e7c0964c3375eb7280635b2074fafb88f1))
* resolve existing Git conflicts on demand ([26c48eb](https://github.com/nico97118/git-ez/commit/26c48ebd216670c78e0febe7ac72a118caea9954))
* resolve revert and stash pop conflicts ([b206872](https://github.com/nico97118/git-ez/commit/b206872b0a18fcb91fb95a525f525b8492aa9e46))
* resolve revert and stash pop conflicts ([#28](https://github.com/nico97118/git-ez/issues/28)) ([b206872](https://github.com/nico97118/git-ez/commit/b206872b0a18fcb91fb95a525f525b8492aa9e46))
* **resolver:** align preliminary analysis with human arbitration ([0e90c9a](https://github.com/nico97118/git-ez/commit/0e90c9aadb1736ca3b349ceb06bf21cd05dbcc76))
* **resolver:** resume interactive resolution after human arbitration ([c0aa5a1](https://github.com/nico97118/git-ez/commit/c0aa5a183a6388f3451d49197ae872d11fc4eec1))
* **resolver:** stop assistance for human arbitration ([832a0de](https://github.com/nico97118/git-ez/commit/832a0de002e9951d8bba34c1153695b5cd1133a8))
* **revert:** resolve conflicts and continue reverts ([8f5c5fb](https://github.com/nico97118/git-ez/commit/8f5c5fbcf2f560f26ca3c2703ea76fc18532b5d2))
* **review:** open check logs on demand ([229f69c](https://github.com/nico97118/git-ez/commit/229f69cb05740edef3798b6fc1ea2cb44bf2edf8))
* **review:** open the full diff first in rich review ([eadb229](https://github.com/nico97118/git-ez/commit/eadb229618e493f0cd142305a3719dfe91ad2635))
* **review:** revise conflict proposals in place ([1b70af3](https://github.com/nico97118/git-ez/commit/1b70af381ebb54d71ba1989e0344b826f633a166))
* **review:** share an adaptive theme across rich prompts ([cecea1b](https://github.com/nico97118/git-ez/commit/cecea1b323714b3a21521b55f6afa073a79616e9))
* **review:** show model and confidence together ([7b5dbd9](https://github.com/nico97118/git-ez/commit/7b5dbd9479de2b8ee750fde7571013b96fa717af))
* **review:** streamline plain proposal review ([35cdb49](https://github.com/nico97118/git-ez/commit/35cdb499cd5e225541c4885a58c806ff5dc9c3a8))
* **review:** summarize revisions after editor changes ([1429a17](https://github.com/nico97118/git-ez/commit/1429a171753a5bac0088f30a282ebd4549301900))
* **stash:** resolve conflicts from stash pop ([dbd7a7b](https://github.com/nico97118/git-ez/commit/dbd7a7b9393ff5c510e8b7517d2a51db35536efc))
* **terminal:** clarify integration outcomes and audit lookup ([877d382](https://github.com/nico97118/git-ez/commit/877d382fdc55c82ea81b316cbfc8fd425b08d796))
* **terminal:** condense operation results and audit links ([3fd8a18](https://github.com/nico97118/git-ez/commit/3fd8a1885292cf3946f0af9356935d7ade15aca2))
* **terminal:** describe interactive model and tool activity ([873cec5](https://github.com/nico97118/git-ez/commit/873cec55ce5f4c3ed1b29673c98af97c895769dc))
* **terminal:** keep an actionable interactive activity log ([cf9d2e8](https://github.com/nico97118/git-ez/commit/cf9d2e8299a983867d3136a82b3e42f4f3de9f8f))
* **terminal:** show cumulative model token usage ([c439842](https://github.com/nico97118/git-ez/commit/c43984210ed5b13dc3d8b557ead237f5617a9867))
* **terminal:** show detailed progress during automatic resolution ([7c3acbe](https://github.com/nico97118/git-ez/commit/7c3acbeb65b73381979eaf567d1fbd08f5f60818))
* **terminal:** unify interactive decision menus ([41d1081](https://github.com/nico97118/git-ez/commit/41d1081b95a044d5f30bdf297c396d8221895b80))
* **terminal:** unify styling across human-readable commands ([62307a5](https://github.com/nico97118/git-ez/commit/62307a5758ff39f2bf37f0ad5861e0db924b4452))


### Bug Fixes

* **agent:** declare arbitration kinds in tool schemas ([50b6100](https://github.com/nico97118/git-ez/commit/50b610055cc0d1053e546e23825e5fdecace138c))
* **agent:** honor arbitration at the tool budget limit ([43f397f](https://github.com/nico97118/git-ez/commit/43f397f2ff06d5dab7eae1c96a7cc3a67e18aa37))
* **agent:** let models recover from unknown tool calls ([e8318f1](https://github.com/nico97118/git-ez/commit/e8318f1605aad25608cd3306ae76b6defcd60467))
* **agent:** lower the compression threshold after context rejection ([234981a](https://github.com/nico97118/git-ez/commit/234981acd7f59bd3e2bd6449262429e78b2e8c18))
* **agent:** retain user authority for arbitration decisions ([90a5abf](https://github.com/nico97118/git-ez/commit/90a5abf4f944188331487247e60aa3a5c78831f2))
* **audit:** derive command success independently of Git completion ([88bdd40](https://github.com/nico97118/git-ez/commit/88bdd400682054293f4621fa94de927bbe39a00e))
* **audit:** distinguish human revisions from model proposals ([ada7e79](https://github.com/nico97118/git-ez/commit/ada7e79cf31982f1b7f34e2aa77646ea9e24c387))
* **audit:** isolate detailed audits per worktree ([381a556](https://github.com/nico97118/git-ez/commit/381a55690ac1740ea34f6ee5710025acfacfeee0))
* **audit:** keep the previous manifest if an update exceeds 16 MiB ([5da542f](https://github.com/nico97118/git-ez/commit/5da542f271d98fee84e843cd8e2508a97c9bd5e8))
* **audit:** list native execution reports ([d267cb3](https://github.com/nico97118/git-ez/commit/d267cb3158614954241d3e6ae3f42a21369267d0))
* **audit:** open archives under /tmp and /var on macOS ([df11cde](https://github.com/nico97118/git-ez/commit/df11cde40c6b685bef87646ae8fc94ac281a95f2))
* **audit:** preserve confidence scores and exact retry feedback ([3e6be77](https://github.com/nico97118/git-ez/commit/3e6be776a21fedb20fe530a64ef3936a1ec985be))
* bind interactive validation to the checked proposal ([d1c88a2](https://github.com/nico97118/git-ez/commit/d1c88a222d9292a7d3d114afa08e9c818c23a8f6))
* bound model provider response bodies ([47cc756](https://github.com/nico97118/git-ez/commit/47cc756bf1e0609c4d2badef8d4ec0a868f74f6d))
* **build:** pin the patched Go SDK and tidy module checksums ([e12895d](https://github.com/nico97118/git-ez/commit/e12895d8d2d8efac031353e1f0cd2ad736d37141))
* **cli:** follow Git color settings for proposal diffs ([1a0af45](https://github.com/nico97118/git-ez/commit/1a0af451a1c1ae024bbea72944e4c2f241a8819d))
* **cli:** identify release and development builds ([9be029b](https://github.com/nico97118/git-ez/commit/9be029b5b1d1825fd71b9da4d9cd54a1894542f9))
* **cli:** keep proposal review open after a display failure ([49e1327](https://github.com/nico97118/git-ez/commit/49e1327b592dd99d6a215d20f8ff0d4036479c4b))
* **cli:** preserve UI and conflict recording in continuation hints ([ab72305](https://github.com/nico97118/git-ez/commit/ab723050e414bd86d6630f2589183d69847de9e5))
* **cli:** report missing worktrees before loading model settings ([5f5ac1c](https://github.com/nico97118/git-ez/commit/5f5ac1ccd7f55ff3656be085ce4d282d4dd58b61))
* **cli:** reserve --continue --check for later rebase conflicts ([f0678d0](https://github.com/nico97118/git-ez/commit/f0678d0d70cbe5f561e5fbdf5a21b404ac3ba43a))
* **cli:** target the active worktree in recovery and audit commands ([90de156](https://github.com/nico97118/git-ez/commit/90de1568a2b5623bc8a7e895e45342a301d70e6a))
* **completion:** suggest audit IDs from the worktree selected by git -C ([fa382dc](https://github.com/nico97118/git-ez/commit/fa382dc9ae9fcb85216f0492df42d43316282f84))
* discover assisted changes independently of index hints ([b353526](https://github.com/nico97118/git-ez/commit/b3535265af92a158d28133612ec18897fee2f405))
* **docs:** improve the mobile showcase and presentation ([bba5d46](https://github.com/nico97118/git-ez/commit/bba5d465ce2e9eb0620f49b742f2b10b6c1755e8))
* **docs:** preserve the cursor column in terminal playback ([45fdccb](https://github.com/nico97118/git-ez/commit/45fdccb0030760b2d9deb22789260804ac56c357))
* **engine:** include supporting file deletions before staging ([d037540](https://github.com/nico97118/git-ez/commit/d037540b960aa7a9be7a86dda9d65d90a4ffdfb1))
* **engine:** keep the selected model consistent throughout a run ([bc8e9a6](https://github.com/nico97118/git-ez/commit/bc8e9a67819c939a874022bcd3213fbd779b347b))
* **engine:** preserve repository state when assistance stops ([e2e0527](https://github.com/nico97118/git-ez/commit/e2e05271041cc41f5b94c33c3b0435452c564b77))
* **engine:** preserve review errors when audit saving fails ([fbefe96](https://github.com/nico97118/git-ez/commit/fbefe96f5e722e5b80af03567ec9a014fb48fd73))
* **engine:** retain the arbitration diagnostic on cancellation ([d741fa3](https://github.com/nico97118/git-ez/commit/d741fa373cf179fba343cea96a726d620a0f87c9))
* **engine:** separate proposal checks from final validation ([80c2971](https://github.com/nico97118/git-ez/commit/80c29715b7363b9456f8424d258abfced2241a18))
* **engine:** unify proposal attempts and preserve failures during audit writes ([a930438](https://github.com/nico97118/git-ez/commit/a930438a9c67803b510618301d8e518937e0d954))
* **engine:** verify the approved index and Git state before continuation ([bdb7e8f](https://github.com/nico97118/git-ez/commit/bdb7e8f1818c54cc38e2b39a9d8b40ba68bcb111))
* **git:** preserve whitespace in repository paths ([824df7b](https://github.com/nico97118/git-ez/commit/824df7b33e90d4028c9ecbd6f0e164183676ad46))
* **git:** resolve the native AUTO_MERGE ref exactly ([1e33b8c](https://github.com/nico97118/git-ez/commit/1e33b8c02d53b99c253c88c20e465977191db446))
* **homebrew:** let brew infer the stable version from archive URLs ([04bfffb](https://github.com/nico97118/git-ez/commit/04bfffb7be77fad50df56d27df2295947bed1e64))
* honor Git conflict marker widths ([083a391](https://github.com/nico97118/git-ez/commit/083a391c53677de6731e0ab667053cdd8c83f38a))
* **merge:** preserve long resolution messages and report finalization failures ([5072d3b](https://github.com/nico97118/git-ez/commit/5072d3b9a3d3a4cfc53e598c9a22c17b50b85465))
* **merge:** verify conflict evidence before recording a continuation ([9ed84eb](https://github.com/nico97118/git-ez/commit/9ed84eb363ac1241b0917af354e291bf6a71c967))
* preflight local checks before native continuation ([b30692e](https://github.com/nico97118/git-ez/commit/b30692e95060d7e02e885da9afe675e32ce71158))
* **presentation:** translate the full rebase introduction on slide 14 ([c779496](https://github.com/nico97118/git-ez/commit/c7794961cc74ad0031008cfbff82726daf8ed837))
* preserve clean gitlinks integrated before conflict resolution ([6882bf2](https://github.com/nico97118/git-ez/commit/6882bf21fc2c5af6f245041ca0f298ec9581f5a2))
* preserve unrelated submodules during interactive review ([12ca7d3](https://github.com/nico97118/git-ez/commit/12ca7d39282e43a5e63f28302d6889e87fdc5d9f))
* **proposal:** share file checks and respect supporting file marker widths ([e4a46c9](https://github.com/nico97118/git-ez/commit/e4a46c9237d94d1f08f27f0b732f5ade39cb1f22))
* **release:** dispatch Homebrew independently on the published tag ([d2de732](https://github.com/nico97118/git-ez/commit/d2de7328aa6e71efe5085a69911d14c6aac59892))
* **release:** explicitly mark stable publications as latest ([6d74871](https://github.com/nico97118/git-ez/commit/6d748711cde5b27bca2c077caa2d7903d78e682a))
* **release:** preserve prerelease package asset names ([cd58118](https://github.com/nico97118/git-ez/commit/cd5811816cb2e0ae760a50d5e7c9fae2b00600c0))
* **review:** allow explicit approval after a failed check ([452dff1](https://github.com/nico97118/git-ez/commit/452dff111b358ebac88276a83683749d56a17972))
* **review:** allow explicit approval below the confidence threshold ([9242993](https://github.com/nico97118/git-ez/commit/924299398dc8f866a6e29fe6556bf02315f68bdf))
* **review:** flag new files left unchanged after a rejected proposal ([eb5d272](https://github.com/nico97118/git-ez/commit/eb5d2720539b33f0d2171d31898cc934030b68bf))
* **review:** show check results before approval ([4f28125](https://github.com/nico97118/git-ez/commit/4f281252793a9d77977bd0dac5662e45190a3505))
* **terminal:** keep redirected prompts on separate lines ([ab21780](https://github.com/nico97118/git-ez/commit/ab2178079f4a71270801da06509997af7f1570a6))
* **terminal:** separate interactive review sections ([77273d4](https://github.com/nico97118/git-ez/commit/77273d40b722575a7930ecafc516fffdda86783a))
* validate completed rebases from native interactive stops ([5711f99](https://github.com/nico97118/git-ez/commit/5711f992c01b5386666ab5df5d57bec3eb9f8698))
* **validation:** report proposal and final checks separately ([fd6db40](https://github.com/nico97118/git-ez/commit/fd6db40da303abfca74e57e98627b75c13911813))
* verify staged proposals in both resolution modes ([add8d52](https://github.com/nico97118/git-ez/commit/add8d5237882a2f8135823eeda9ddfbb98671fcc))


### Performance Improvements

* **audit:** deduplicate repeated messages in session journals ([e825b3c](https://github.com/nico97118/git-ez/commit/e825b3cd10843f7e4cb387e4b4435c96c196436a))
* **audit:** publish conflicts without duplicating review metadata ([634e8a5](https://github.com/nico97118/git-ez/commit/634e8a5616771b8b8b4a06a43bc5e9066527865e))
* **audit:** retain verified proposal diffs and report storage usage ([6c25db5](https://github.com/nico97118/git-ez/commit/6c25db5a305fe48e23dba6ce224f77958b1c3e19))


### Miscellaneous Chores

* **release:** request 0.3.0 ([f8bc2b3](https://github.com/nico97118/git-ez/commit/f8bc2b3649094deb1535b3f03538373aab990834))


### Code Refactoring

* **audit:** require the shared JSONL layout for detailed evidence ([6e8f515](https://github.com/nico97118/git-ez/commit/6e8f51500f5ce7788f368e7c3844c71ddb342c72))
* **cli:** use git -C to select another worktree ([573fc13](https://github.com/nico97118/git-ez/commit/573fc133baae29dc5bfd8bb6109e5b15ac3a1a36))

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
