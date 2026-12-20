# Native E2E harness

The legacy unit and E2E Vitest suites provide the migration acceptance cases. Their test files, helpers, fixtures and Vitest configurations remain the source of truth. The two configurations here extend the corresponding legacy configurations and route the direct runtime imports to native adapters.

## Run both lanes

From the repository root, install the pinned pnpm dependencies and build the real native executables. The CLI package and bridge package must be available in the candidate checkout.

```sh
pnpm install --frozen-lockfile
mkdir -p native/e2e/dist
go build -o native/e2e/dist/contractual ./cmd/contractual
go build -o native/e2e/dist/testbridge ./native/e2e/bridge
export CONTRACTUAL_NATIVE_CLI="$PWD/native/e2e/dist/contractual"
export CONTRACTUAL_NATIVE_TEST_BRIDGE="$PWD/native/e2e/dist/testbridge"
node native/e2e/run.mjs all
```

`unit` and `e2e` select individual full lanes. Run the legacy `pnpm build`, `pnpm lint`, `pnpm test`, and `pnpm test:e2e` separately. The native E2E runner temporarily generates the ignored `packages/cli/dist/commands.js` imported by the frozen Node CLI launcher. It restores any existing legacy file afterward. Use separate CI jobs or sequential execution in a checkout because a concurrent legacy build can change that path.

The runner verifies the 88 frozen test inputs against `frozen.sha256` before and after execution. Each native suite also emits a JSON report and must match the complete baseline test identities and statuses. It checks the Go package identities with `go version -m`, records both executable hashes, and requires an execution trace for the native engine methods in each lane. The native bridge writes its own trace records. The generated CLI launcher records dispatch and runs the exact candidate executable with the original arguments, cwd, environment and stdio, using `process.execve` where supported. The runner checks both binary hashes again after the tests. Evidence is kept in a new ignored `native/e2e/dist/run-*` directory. A nonzero test result, missing bridge operation, executable identity mismatch or missing CLI dispatch fails the run.

## Direct import mapping

| Legacy runtime import | Adapter |
|---|---|
| `@contractual/differs.core` (exact package name) | `adapters/core.ts` |
| `packages/differs.openapi/src/differ.js`, `structural.js` | `adapters/openapi.ts` |
| `packages/differs.json-schema/src/compare.js` | `adapters/json-schema-differ.ts` |
| `packages/governance/linters/json-schema-ajv.js` | `adapters/json-schema-linter.ts` |
| `packages/governance/linters/json-schema-rules.js` | `adapters/json-schema-rules.ts` |
| `packages/cli/src/config/loader.js` | `adapters/config.ts` |
| `packages/changesets/versioning/spec-updater.js` | `adapters/changesets.ts` |

The relative imports match fully resolved source paths. The Vite guard rejects any legacy package implementation entering the native test runtime. The adapters carry only type declarations and transport code. The separate executable `native/e2e/bridge` must call the actual Go package exports. TypeScript rule metadata and all behavioral results come from Go. Expected Go errors retain their native diagnostic messages. Native warnings are re-emitted through `console.warn` for the existing warning-spy assertions.

The protocol sends one JSON request per process with `protocol`, `method`, and named `params` on stdin. A valid response contains `protocol`, `ok`, `warnings`, and either `value` or a native error with `kind` and `message`. Named parameters preserve optional field omission, explicit JSON null and the original schema JSON. Rule filter sets are sent as arrays. JSON arrays remain ordered.

The bridge is a test-only target. Release builds should compile `./cmd/contractual`. The frozen tests exercise the native CLI directly through the generated launcher and exercise the package APIs through the separate process boundary. A missing executable or unknown method is a hard failure. The full parity gates require all implementation packages and the shipping CLI to be integrated.

Baseline acceptance at commit `9690dd2a5dd8680e692f1999afa134aae40756de` is 99 passing unit tests and 361 passing E2E tests with one existing explicit skip and zero failures. Verify those test identities and the frozen source hashes before claiming parity. The root test commands retain their previous behavior. Release-install tests under `e2e/` are a separate packaging lane.
