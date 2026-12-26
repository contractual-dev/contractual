# Native test harness

Use Node 24, pnpm 9.15.4 and the project's Go toolchain. Run these commands from the repository root.

```sh
pnpm install --frozen-lockfile
pnpm test
pnpm test:e2e
```

- `pnpm test` runs the Go tests and Vitest unit tests.
- `pnpm test:e2e` generates Playwright tests from the [Gherkin features](../acceptance/features) tagged `@regression` and runs them without a browser. The suite includes CLI scenarios, calls to Go packages through the test bridge and checks of fixtures and workflow policy.

Use `node test-harness/run.mjs unit` for Vitest, `node test-harness/run.mjs e2e` for Playwright regressions or `node test-harness/run.mjs all` for both. The runner returns a nonzero exit code if generation or either test runner fails.

## Offline project status and workspace setup

On Linux with `strace` installed, the `project-status` project runs [project status](../acceptance/features/project-status.feature) and [workspace setup](../acceptance/features/workspace-setup.feature) together. Setup covers interactive and unattended initialization, adding local contracts and listing contracts with or without an npm manifest.

```sh
pnpm test:e2e --project=project-status
```

CI runs this command after the unit tests and regressions against the same native CLI. Each scenario uses its own checkout and runs the binary directly without Node or npm on its path. The tests monitor network attempts and save command output and system call traces under `acceptance/dist/results/<test>/`.

## Writing tests

Vitest discovers unit tests under `packages/` using the [project configuration](../vitest.config.ts). The [native import mapping](config.ts) resolves runtime imports to [test adapters](adapters) that call the Go test bridge.

Playwright-BDD matches each sentence directly to a [step definition](../acceptance/steps). For example, the [lint scenarios](../acceptance/features/lint-documents.feature) use [lint checks](../acceptance/steps/lint-documents.ts) alongside shared [commands and exit checks](../acceptance/steps/commands.ts). Each scenario has its own [workspace or bridge state](../acceptance/support/bdd.ts). Put the assertion for each outcome in the corresponding step. The [reporter](../acceptance/fixtures/assertion-reporter.ts) checks each `Then` and its following `And` or `But` steps for Playwright assertions.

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
