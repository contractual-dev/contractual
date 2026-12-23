# Native verification harness

Run the original 99 Vitest units and 362 inherited [Gherkin scenarios](../acceptance/features) against native candidates. Playwright-BDD selects only `@regression`. The baseline includes 225 CLI cases (246 invocations), 133 bridge cases (165 calls across nine native methods) and four fixture or workflow policy checks. Only the CLI group counts as end-to-end coverage. The 259 proposed beta examples are outside this suite.

## Run both lanes

From the repository root, install the pinned test dependencies and run the native harness. By default, it builds the CLI and test bridge in an isolated ignored evidence directory from the current checkout.

```sh
pnpm install --frozen-lockfile
node test-harness/run.mjs all
```

To test explicitly built candidates (as CI does), supply both absolute executable paths:

```sh
mkdir -p test-harness/dist
CGO_ENABLED=0 go build -mod=readonly -trimpath -o test-harness/dist/contractual ./cmd/contractual
CGO_ENABLED=0 go build -mod=readonly -trimpath -o test-harness/dist/testbridge ./test-harness/bridge
export CONTRACTUAL_NATIVE_CLI="$PWD/test-harness/dist/contractual"
export CONTRACTUAL_NATIVE_TEST_BRIDGE="$PWD/test-harness/dist/testbridge"
node test-harness/run.mjs all
```

`unit` and `e2e` select individual full lanes. The root `pnpm test` runs Go unit tests and the frozen Vitest unit lane. `pnpm test:e2e` generates Playwright tests from the inherited scenarios and runs them without a browser. The runner temporarily creates both ignored paths used by the [CLI helpers](../acceptance/support/helpers.ts), `packages/cli/bin/cli.js` and `packages/cli/dist/commands.js`. These test-only files delegate to the Go candidate. The runner restores any preexisting launcher files and removes newly created files and empty directories after the tests.

## Following a regression

Find the inherited ID in the [case inventory](e2e-inventory.json), then search for its tag in [features](../acceptance/features). Playwright-BDD matches the English sentences directly to [step definitions](../acceptance/steps). For example, [R02-01](../acceptance/features/lint-documents.feature#L4) arranges Petstore and checks its [lint report](../acceptance/steps/lint-documents.ts). It shares the [command and exit checks](../acceptance/steps/commands.ts) with other CLI scenarios. Each scenario has its own [workspace or bridge state](../acceptance/support/bdd.ts). The [reporter](../acceptance/fixtures/assertion-reporter.ts) requires an assertion on each outcome, including each subsequent `And`.

## Evidence and guardrails

The runner checks [106 frozen inputs](frozen.sha256) before and after execution. These cover 35 original fixtures, four unit test files and their Vitest configuration, 28 regression features, the step definitions, supporting fixtures, reporter, Playwright configuration and [case inventory](e2e-inventory.json). [CI](../.github/workflows/ci.yml) pins the manifest digest and compares the original fixtures, units and configuration with commit `62253211e17c5a84735339e2c9a64411703c6012`.

Each Playwright result must have one unique inherited ID and exactly one attempt. The inventory maps each ID to its original file and full Vitest test name. The runner combines those identities with **observed** statuses and checks the resulting digest against the original Vitest digest. Only [R02-03](../acceptance/features/lint-documents.feature#L49) may stay skipped. Missing, duplicate or extra cases, retries and changed outcomes fail verification.

The runner checks the Go package identities with `go version -m`, records both executable hashes, and requires an execution trace for the native engine methods in each lane. The native bridge writes its own trace records. The generated CLI launcher records dispatch and runs the exact candidate executable with the original arguments, cwd, environment and stdio, using `process.execve` where supported. The runner checks both binary hashes again after the tests. Evidence is kept in a new ignored `test-harness/dist/run-*` directory. A nonzero test result, missing bridge operation, executable identity mismatch or missing CLI dispatch fails the run.

## Direct import mapping

| Legacy runtime import                                     | Adapter                          |
| --------------------------------------------------------- | -------------------------------- |
| `@contractual/differs.core` (exact package name)          | `adapters/core.ts`               |
| `packages/differs.openapi/src/differ.js`, `structural.js` | `adapters/openapi.ts`            |
| `packages/differs.json-schema/src/compare.js`             | `adapters/json-schema-differ.ts` |
| `packages/governance/linters/json-schema-ajv.js`          | `adapters/json-schema-linter.ts` |
| `packages/governance/linters/json-schema-rules.js`        | `adapters/json-schema-rules.ts`  |
| `packages/cli/src/config/loader.js`                       | `adapters/config.ts`             |
| `packages/changesets/versioning/spec-updater.js`          | `adapters/changesets.ts`         |

Vitest resolves the original unit imports by their full paths. Its Vite guard rejects package implementations from the original TypeScript directories. Playwright-BDD steps import the corresponding adapters directly. The adapters carry only test-specific type declarations and transport code. The separate executable `test-harness/bridge` must call the actual Go package exports. TypeScript rule metadata and all behavioral results come from Go. Expected Go errors retain their native diagnostic messages. Native warnings are re-emitted through `console.warn` for the existing warning checks.

The protocol sends one JSON request per process with `protocol`, `method`, and named `params` on stdin. A valid response contains `protocol`, `ok`, `warnings`, and either `value` or a native error with `kind` and `message`. Named parameters preserve optional field omission, explicit JSON null and the original schema JSON. Rule filter sets are sent as arrays. JSON arrays remain ordered.

The bridge is a test-only target. Release builds should compile `./cmd/contractual`. The frozen tests exercise the native CLI directly through the generated launcher and exercise the package APIs through the separate process boundary. A missing executable or unknown method is a hard failure. The full parity gates require all implementation packages and the shipping CLI to be integrated.

## Reproduce the pre-migration baseline

Use a separate checkout at [`6225321`](https://github.com/contractual-dev/contractual/tree/62253211e17c5a84735339e2c9a64411703c6012/tests/e2e) with Node 24 and pnpm 9.15.4. Run `pnpm install --frozen-lockfile` and `node test-harness/run.mjs all` there. That revision runs the original Vitest suites. Expect 99 passing units and 361 passing regressions with one existing skip. Compare the JSON reports by original filename, full test name and outcome using the case inventory above.
