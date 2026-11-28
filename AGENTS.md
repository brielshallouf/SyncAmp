# AGENTS.md: rules for anyone changing SyncAmp (people and AI assistants)

Read this first. It is short on purpose. Tools such as Codex, Copilot and Claude Code read this file
automatically; if you are using a chat assistant that cannot see the repo, paste this file into the conversation.

## What SyncAmp is (and is not)
A **client-side companion for Syncrify backups**: it runs on each machine being backed up and watches that
machine's Syncrify client (status, overdue alerts, run on demand). It is **not** server software: it never
administers a Syncrify server. The only server call is the anonymous build-number probe.

Shape of the product: **one download per system** (Windows `SyncAmp-Setup.exe`; macOS `SyncAmp.app`; Linux one
tarball per CPU). The app has **its own window**: no browser, no URL, no sign-in.

## Rules that are enforced by tests (a violation turns the build red)
| Rule | Test |
|---|---|
| The background service links no GUI code (it runs as SYSTEM/root) | `internal/invariants` `TestServiceBinaryLinksNoGUILibraries` |
| Nothing opens a browser or URL | `TestNothingLaunchesABrowser` |
| Only `icacls`, `taskkill`, `reg`, the Syncrify client and `setfacl` are ever executed | `TestOnlyApprovedProgramsAreExecuted` |
| The only Syncrify-server call is `operation=gbn` | `TestOnlyTheBuildNumberProbeTalksToTheSyncrifyServer` |
| Defaults are safe (monitor mode, loopback API, risky options off) | `TestDefaultsAreSafe`, `internal/config` tests |
| Every API route requires the access key unless deliberately public | `internal/api` `TestEveryAPIRouteRequiresAuthUnlessDeliberatelyPublic` |
| The key is only sent to a listener that proves it holds the key | `internal/svcclient` `TestKeyIsNeverSentToAnImpostor` |
| The UI never builds markup from data (`innerHTML` etc.) | `TestUIDoesNotBuildMarkupFromData`, `internal/webui` |
| GitHub Actions are pinned to full commit SHAs | `TestWorkflowActionsArePinnedToCommits` |
| Go 1.27+ (nothing old) | `TestGoToolchainIsModern` |
| The release has exactly: Setup.exe, macOS zip, two Linux tarballs, SHA256SUMS | `TestPublishedSetIsTheIntendedOne` |
| README/docs only link to files that are really published, and their links/sections resolve | `TestDocsLinkOnlyToPublishedFiles`, `TestMarkdownRelativeLinksAndAnchorsResolve` |
| No workflow runs automatically (manual, or a deliberate `v*` tag) | `TestNoWorkflowRunsAutomatically` |
| Names of removed programs and menu items never reappear (the list lives in the test) | `TestNoStaleNames` |

If you genuinely need to change one of these rules, change the test **and** say why in the pull request. Do not
weaken or delete a test just to get green.

## Decisions the owner has made (do not reverse without asking)
- Language: **Go** (Rust was considered and rejected: no memory-safety gain worth a rewrite; a Rust/Tauri app shell is a possible *future* option only).
- The installer's "Let SyncAmp see my Syncrify profiles" option is **on by default**, with the trade-off stated in its text and in `doctor`.
- Default mode is **monitor** (the Syncrify client schedules itself). `scheduler` mode is opt-in.
- Modern, supported dependencies only; releases are checked with `govulncheck`.
- **Running tests is optional for now** (until the owner gives Codex a build environment). Writing and updating tests with each change is still expected; it is only *running* them that is not required. The test suite and the guardrails stay in the repo and are enforced whenever someone does run them.
- **No automatic builds.** CI and the rolling build are manual (`workflow_dispatch`); a release happens only when a version tag is pushed. Enforced by `TestNoWorkflowRunsAutomatically`.

## Feature requests
Requests arrive as GitHub issues (the *Feature request* form). Before building one:
1. **Scope check:** is it about the Syncrify client on this machine? Server administration is out of scope: say so and stop.
2. **Does it touch an owner decision or a rule above?** (one download per system, no browser, safe defaults, no automatic builds, etc.) If yes, do not implement it; write the conflict in the issue and ask the owner.
3. Otherwise: add tests first or alongside, keep the change small, update the docs, run `make check` if your environment can (otherwise say you could not), and link the issue in the pull request.

## Layout
`cmd/syncamp` service + CLI · `cmd/syncamp-app` desktop app · `internal/core` engine · `internal/api` local API ·
`internal/svcclient` the app's bridge · `internal/native` Windows window · `internal/webui` the UI ·
`internal/platform` all OS-specific code · `macos/` SwiftUI app · `installer/windows/` Inno Setup script and
smoke test · `tools/` packaging and screenshot scripts · `docs/` guides.

## How to work
1. **Running the checks is optional for now.** Some assistants (for example Codex) have no build environment until the owner sets one up, so you are *not* required to run tests. If your environment has Go, `make check` is still the best safety net: run it. If it does not, **say plainly that you did not run it**, and never claim tests pass when you did not run them. The GitHub workflows are manual only (the owner turned automatic builds off to save money); a person can run the `ci` workflow from the Actions tab before a release.
2. Change code, tests and docs **together**. A user-visible change updates `README.md` / `docs/GETTING-STARTED.md`; a release-file change updates `tools/package-release.sh` and the README table.
3. Prefer a small, focused change. Do not refactor unrelated code in the same change.
4. Never put secrets in config files, logs, test output or commit messages. Profiles and logs are untrusted input.
5. Say what you verified and what you did not. The README's "Status / limitations" lists what CI proves on a real Windows machine and what is still unverified; keep it honest.
6. UI screenshots are generated, not hand-made: `tools/screenshots/capture.sh`.

## Releasing
Nothing builds by itself. To publish a version: `git tag v0.1.1 && git push origin v0.1.1` (this runs the `release` workflow: tests, builds every platform, builds and smoke-tests the Windows installer, publishes the five files).
To refresh the rolling "nightly" pre-release or run the full checks without a release: GitHub → Actions → pick **nightly** or **ci** → **Run workflow** (the button appears once these workflow files are on `main`).
The README's download links currently point at the existing `nightly` pre-release, which stays as it was last built until someone refreshes it. After the first numbered release, switch them to `releases/latest/download/<file>`.

## Commands (when your environment has Go)
```
make check        # vet (linux/windows/darwin) + go test -race ./...
make cover        # coverage summary
make dist         # build every platform into dist/
make vuln         # govulncheck the shipped binaries
```
