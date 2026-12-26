# Native test harness

Use Node 24, pnpm 9.15.4 and the project's Go toolchain. Run these commands from the repository root.

```sh
pnpm install --frozen-lockfile
pnpm test
pnpm test:e2e
```

- `pnpm test` runs the Go tests and Vitest unit tests.
- `pnpm test:e2e` runs the regression and OpenAPI compatibility projects without a browser. Both run in CI. Run them separately when comparing results to the inherited suite.

## Regression and acceptance

| Command | What it verifies |
| --- | --- |
| `pnpm test:e2e --project=regression` | The 362 inherited case IDs, including the original R02-03 skip. R11O-02 and R11O-03 now assert the corrected response behavior. |
| `pnpm test:e2e --project=compatibility` | Four [OpenAPI acceptance cases](../acceptance/features/openapi-compatibility.feature) verify the exit status, finding, severity, counts and bump for request and response type edits. |

The [scenario guide](../acceptance/README.md) explains the tags. Report these two projects separately. For a historical comparison, the baseline is commit `341235a`. A matching pass count cannot establish identical behavior.

Use `node test-harness/run.mjs unit` for Vitest, `node test-harness/run.mjs e2e` for both default Playwright projects or `node test-harness/run.mjs all` for both. The runner returns a nonzero exit code if generation or either test runner fails.

Playwright runs independent scenarios and example rows in parallel with up to four workers. Each scenario runs its steps in order. Use one harness invocation per checkout and set the worker count there, for example `pnpm test:e2e --workers=2` or `pnpm test:e2e --project=review --workers=4`. Use `--workers=1` for a serial run.

## Offline project status and workspace setup

On Linux with `strace` installed, the `project-status` project runs [project status](../acceptance/features/project-status.feature) and [workspace setup](../acceptance/features/workspace-setup.feature) together. Setup covers interactive and unattended initialization, adding local contracts and listing contracts with or without an npm manifest.

```sh
pnpm test:e2e --project=project-status
```

CI runs this command after the unit tests and regressions against the same native CLI. Each scenario uses its own checkout and runs the binary directly without Node or npm on its path. The tests monitor network attempts and save command output and system call traces under `acceptance/dist/results/<test>/`.

## Next-beta acceptance tests

The remaining `@acceptance` [features](../acceptance/features) include planned behavior. Generate all Playwright tests to check for missing step definitions. This checks bindings only.

```sh
pnpm exec bddgen --config acceptance/playwright.config.ts
```

Run these commands separately. The new projects exercise behavior still under development and return a nonzero exit when it is missing.

| Command | Scope |
| --- | --- |
| `pnpm test:e2e --project=review` | Local maintenance, review, changesets, prereleases, CLI compatibility and Git approval history |
| `pnpm test:e2e --project=registry` | Package files, native npm use, discovery, publication, concurrency and recovery |
| `go test ./internal/...` | Available in-memory decisions |
| `go test -tags beta_drift ./internal/workspace -run TestVersionDrift` | Detect drift against the current workspace inspector |
| `go test -tags beta_integration ./internal/...` | Test-first calls to the proposed [Go decision functions](../internal/ACCEPTANCE.md). Compilation requires the corresponding product APIs. |

Use Linux with Git, `strace`, npm and Docker for the full Playwright runs. Cache the local registry image first with `docker pull verdaccio/verdaccio:6.10.3`. Each disposable registry registers its four test identities through Verdaccio, which stores salted bcrypt hashes. The npm clients receive tokens from that registry. No GitHub account or public npm token is needed.

The lost-response recovery scenario starts with a changeset plan and applies it before approving the resulting Git tree. Its fixture passes verified PR numbers and full landed commits to the apply process in `CONTRACTUAL_VERIFIED_SOURCES`, keyed by local contract name. This input is provisional. It supplies attribution only and grants no approval or registry access. The retry must recover the same proposal and associations from Git without that input.

Under `--project=registry`, the J4 two-package publication, archive inspection and optional handoff share one worker so they can reuse the same isolated publication and installation. If the receiver is missing, H1 runs separately and reports its failure without discarding the shared evidence. Other registry scenarios run in parallel. Any checkpoint can start the journey. If the worker loses the original evidence, report the dependent check as blocked instead of publishing again.

Two cases need additional inputs. A missing input leaves the affected observation unverified.

* `CONTRACTUAL_AMBIGUOUS_HISTORY` points to a self-contained Git bundle with a `main` branch. Two distinct first-parent introductions of `.contractual/release.json` must have the same three words and seven-character display prefix. The test checks that the complete approvals are distinct.
* `CONTRACTUAL_NATIVE_HANDOFF` points to a trusted local receiver for the optional GitHub archive transfer. The proposed test interface runs it without arguments in a fresh clone with `payments-api-2.4.0.tgz` at the root. It must report the release ID, full commit, SHA-256 and acceptance in JSON, and reject missing or changed bytes. The receiver interface remains provisional.

Keep the result of a failed prerequisite separate from a failed product assertion. For example, an unsupported release command gives no evidence about what happens after an interrupted upload. A passing generation check does not establish that any command ran.

## Writing tests

Vitest discovers unit tests under `packages/` using the [project configuration](../vitest.config.ts). The [native import mapping](config.ts) resolves runtime imports to [test adapters](adapters) that call the Go test bridge.

Group decisions under `Rule`. Use a short `Background` for shared setup, a `Scenario` or `Example` for one decision, and a `Scenario Outline` with `Examples` when the same steps cover different inputs. Use `But` for an exception and `*` for parallel observations under a single outcome. A Doc String can supply an input document. A Data Table can list the expected results of one command.

Playwright-BDD matches each sentence directly to a [step definition](../acceptance/steps). For example, the [lint scenarios](../acceptance/features/lint-documents.feature) use [lint checks](../acceptance/steps/lint-documents.ts) alongside shared [commands and exit checks](../acceptance/steps/commands.ts). Each scenario has its own [workspace or bridge state](../acceptance/support/bdd.ts). Put the assertion for each outcome in the corresponding step. The [reporter](../acceptance/fixtures/assertion-reporter.ts) checks each `Then` and its following `And`, `But` or `*` steps for Playwright assertions.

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
