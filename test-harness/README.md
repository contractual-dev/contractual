# Native test harness

Use Node 24, pnpm 9.15.4 and the project's Go toolchain. Run these commands from the repository root.

```sh
pnpm install --frozen-lockfile
pnpm test
pnpm test:e2e
```

- `pnpm test` runs the Go tests and Vitest unit tests.
- `pnpm test:e2e` runs all five Playwright projects without a browser. Use Linux with strace, Docker and the pinned registry image described below. Run them separately when comparing results to the inherited suite.

## Regression and acceptance

| Command | What it verifies |
| --- | --- |
| `pnpm test:e2e --project=regression` | 358 executable cases trace back to 362 inherited IDs. Some workspace scenarios combine several IDs. R02-03 runs again, and R11O-02 and R11O-03 assert the corrected response behavior. |
| `pnpm test:e2e --project=compatibility` | Four [OpenAPI acceptance cases](../acceptance/features/openapi-compatibility.feature) verify the exit status, finding, severity, counts and bump for request and response type edits. |

The [scenario guide](../acceptance/README.md) explains the tags. Report these two projects separately. For a historical comparison, the baseline is commit `341235a`. A matching pass count cannot establish identical behavior.

Use `node test-harness/run.mjs unit` for Vitest, `node test-harness/run.mjs e2e` for every Playwright project or `node test-harness/run.mjs all` for both. The runner returns a nonzero exit code if discovery or either test runner fails.

Playwright runs independent scenarios and example rows in parallel with up to four workers. Each scenario runs its steps in order. Use one harness invocation per checkout and set the worker count there, for example `pnpm test:e2e --workers=2` or `pnpm test:e2e --project=review --workers=4`. Use `--workers=1` for a serial run.

## Offline project status and workspace setup

On Linux with `strace` installed, the `project-status` project runs 19 cases across [project status](../acceptance/features/project-status.feature), [workspace setup](../acceptance/features/workspace-setup.feature) and [contract context](../acceptance/features/contract-context.feature). Setup covers interactive and unattended initialization, adding local contracts and listing contracts with or without an npm manifest.

```sh
pnpm test:e2e --project=project-status
```

CI runs this project with the other Playwright projects against the same native CLI. Each scenario uses its own checkout and runs the binary directly without Node or npm on its path. The tests monitor network attempts and save command output and system call traces under `acceptance/dist/results/<test>/`.

## Next-beta acceptance tests

The [features](../acceptance/features) describe both current and planned behavior. List the full suite to compare the registered scenarios and example rows with the reviewed features. This checks discovery only. The steps are checked when their tests run.

```sh
CONTRACTUAL_CHECK_FEATURES=1 pnpm exec playwright test --config acceptance/playwright.config.ts --list
```

Use these commands for targeted reruns. CI checks the complete suite and fails on missing behavior.

| Command | Scope |
| --- | --- |
| `pnpm test:e2e --project=review` | Local maintenance, review, changesets, prereleases, CLI compatibility and Git approval history |
| `pnpm test:e2e --project=registry` | Package files, native npm use, discovery, publication, concurrency and recovery |
| `go test ./internal/...` | Available in-memory decisions |
| `go test ./internal/workspace -run TestVersionDrift` | Detect drift against the current workspace inspector |
| `go test -tags beta_integration ./internal/...` | Run the [Go decision tests](../internal/ACCEPTANCE.md), including removal, sync and synthetic ambiguous approval IDs. |

Use Linux with Git, `strace`, npm and Docker for the full Playwright runs. Cache the local registry image first with `docker pull verdaccio/verdaccio@sha256:7b067a47ae51fb9dff3dcdce60ec0a2cbd7650c208cb4b9f6d37cb1b09b39d43`. Each disposable registry registers its four test identities through Verdaccio, which stores salted bcrypt hashes. The npm clients receive tokens from that registry. No GitHub account or public npm token is needed.

The lost-response recovery scenario starts with a changeset plan and applies it before approving the resulting Git tree. Its fixture passes verified PR numbers and full landed commits to the apply process in `CONTRACTUAL_VERIFIED_SOURCES`, keyed by local contract name. This input is provisional. It supplies attribution only and grants no approval or registry access. The retry must recover the same proposal and associations from Git without that input.

Run `pnpm test:e2e --project=registry --grep '@observer|@T1\b|@T2\b'` to check the [recovery cases](../acceptance/features/release-recovery.feature). The independent `@observer` case uses npm and Verdaccio without Contractual. It challenges missing reads and denied writes. T1 and T2 replay the CLI and print one redacted JSON record each. The same records are Playwright attachments in the run's `e2e-tests.json`. Each phase distinguishes submissions at the proxy, forwarded requests, successful registry responses and replies finished by the proxy. The independent reader records absence or the SHA-256 of the Orders archive.

`cliSha256` always identifies the tested executable. Go can omit VCS metadata in a linked worktree. In that case `cliCommit` and `cliModified` are `null`. Attribute the binary to a source revision only when Go reports that revision and `cliModified` is `false`. Check `harnessCommit` and `harnessModified` separately for the test checkout.

Under `--project=registry`, the J4 two-package publication, archive inspection and optional handoff share one worker so they can reuse the same isolated publication and installation. H1 uses the native release verifier in a fresh clone by default. Other registry scenarios run in parallel. Any checkpoint can start the journey. If the worker loses the original evidence, report the dependent check as blocked instead of publishing again.

The C19 ambiguity example creates two real approvals with the same three words.
In its isolated checkout the test bridge supplies two fixed synthetic commit IDs
at the Git adapter boundary. The shipping CLI must inspect one approval successfully,
list the two distinct records, then reject the ambiguous selector for both inspection
and publication without making a network request. No production switch enables
this fixture.

The following environment variables configure additional fixtures.

* `CONTRACTUAL_AMBIGUOUS_HISTORY` optionally replaces the synthetic IDs with a self-contained Git bundle with a `main` branch. Two distinct first-parent introductions of `.contractual/release.json` must have the same three words and seven-character display prefix. The test checks that the complete approvals are distinct.
* `CONTRACTUAL_NATIVE_HANDOFF` can override the default `contractual release verify <archive> --format json` with a trusted local receiver for archive transfer. The proposed test interface runs it without arguments in a fresh clone with `payments-api-2.4.0.tgz` at the root. It must report the release ID, full commit, SHA-256 and acceptance in JSON, and reject missing or changed bytes. The receiver interface remains provisional.

Keep the result of a failed prerequisite separate from a failed product assertion. For example, an unsupported release command gives no evidence about what happens after an interrupted upload. A passing discovery check does not establish that any command ran.

## Writing tests

Vitest discovers unit tests under `packages/` using the [project configuration](../vitest.config.ts). The [native import mapping](config.ts) resolves runtime imports to [test adapters](adapters) that call the Go test bridge.

Pair each non-integration feature with a Playwright spec of the same base name, such as [the status feature](../acceptance/features/workspace-version-status.feature) and [its spec](../acceptance/regression/workspace-version-status.spec.ts). Write one native `test()` per scenario or example, with the step callbacks inside the test. Use `Rule` for nested groups and `Background` for per-test setup. Shared behavior belongs in ordinary functions and fixtures.

The [mapper](../acceptance/mapper/README.md) reads the feature, supplies tags and example values, and checks each step's keyword, text and order. Keep assertions inside the corresponding outcome callback. The [reporter](../acceptance/fixtures/assertion-reporter.ts) checks each `Then` and its following `And`, `But` or `*` steps for Playwright assertions.

The runner builds the CLI and the test-only bridge from the current checkout. The [CLI helpers](../acceptance/support/helpers.ts) use temporary launchers in `packages/cli/bin/cli.js` and `packages/cli/dist/commands.js`. The runner restores those paths when the suite finishes. Run one harness invocation at a time per checkout.

## Testing existing binaries

Supply absolute paths to both Go executables to use an existing build. For example, CI builds the two targets separately before running the harness.

```sh
mkdir -p test-harness/dist
CGO_ENABLED=0 go build -mod=readonly -trimpath -o test-harness/dist/contractual ./cmd/contractual
CGO_ENABLED=0 go build -mod=readonly -trimpath -o test-harness/dist/testbridge ./test-harness/bridge
export CONTRACTUAL_NATIVE_CLI="$PWD/test-harness/dist/contractual"
export CONTRACTUAL_NATIVE_TEST_BRIDGE="$PWD/test-harness/dist/testbridge"
node test-harness/run.mjs all
```

The runner verifies each executable's Go package and checks that both binaries remain unchanged during the run. It prints the path to an ignored `test-harness/dist/run-*` directory containing build information in `provenance.json`, CLI arguments and bridge method names in `trace.jsonl`, and JSON reports for the selected suites.
