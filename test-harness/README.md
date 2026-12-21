# Native E2E harness

The original unit and E2E Vitest suites provide the migration acceptance cases. Their test files, helpers, fixtures and Vitest configurations remain the source of truth. The two configurations here extend the corresponding frozen configurations and route the direct runtime imports to native adapters.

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

`unit` and `e2e` select individual full lanes. The root `pnpm test` runs Go unit tests and the frozen Vitest unit lane. `pnpm test:e2e` runs the frozen E2E lane. The native E2E runner temporarily generates both ignored paths required by the unchanged test helpers, `packages/cli/bin/cli.js` and `packages/cli/dist/commands.js`. These test-only files delegate to the Go candidate. The runner restores any preexisting launcher files and removes newly created files and empty directories after the tests.

The runner verifies the 88 frozen test inputs against `frozen.sha256` before and after execution. Each native suite also emits a JSON report and must match the complete baseline test identities and statuses. It checks the Go package identities with `go version -m`, records both executable hashes, and requires an execution trace for the native engine methods in each lane. The native bridge writes its own trace records. The generated CLI launcher records dispatch and runs the exact candidate executable with the original arguments, cwd, environment and stdio, using `process.execve` where supported. The runner checks both binary hashes again after the tests. Evidence is kept in a new ignored `test-harness/dist/run-*` directory. A nonzero test result, missing bridge operation, executable identity mismatch or missing CLI dispatch fails the run.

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

The relative imports match fully resolved source paths. The Vite guard rejects any package implementation entering the native test runtime from the original TypeScript package directories. The adapters carry only test-specific type declarations and transport code. The separate executable `test-harness/bridge` must call the actual Go package exports. TypeScript rule metadata and all behavioral results come from Go. Expected Go errors retain their native diagnostic messages. Native warnings are re-emitted through `console.warn` for the existing warning-spy assertions.

The protocol sends one JSON request per process with `protocol`, `method`, and named `params` on stdin. A valid response contains `protocol`, `ok`, `warnings`, and either `value` or a native error with `kind` and `message`. Named parameters preserve optional field omission, explicit JSON null and the original schema JSON. Rule filter sets are sent as arrays. JSON arrays remain ordered.

The bridge is a test-only target. Release builds should compile `./cmd/contractual`. The frozen tests exercise the native CLI directly through the generated launcher and exercise the package APIs through the separate process boundary. A missing executable or unknown method is a hard failure. The full parity gates require all implementation packages and the shipping CLI to be integrated.

Baseline acceptance at commit `9690dd2a5dd8680e692f1999afa134aae40756de` is 99 passing unit tests and 361 passing E2E tests with one existing explicit skip and zero failures. Verify those test identities and the frozen source hashes before claiming parity. The historical npm release-install tests under `e2e/` remain frozen for reference; native distribution is verified by the six-platform standalone archive smoke jobs.
