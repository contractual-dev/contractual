# In-memory beta acceptance

Run `go test ./internal/...` for the available workspace, schema and versioning checks.
Run `go test ./internal/workspace -run 'TestVersionDrift|TestPlanSync|TestInvalidManagedFields'`
to isolate version inspection and read-only sync planning. A dedicated npm
manifest must match its contract's version.json. Only an explicit per-contract
`syncVersion: true` also checks OpenAPI info.version. The planner identifies
field edits for the selected contract even when inspection rejects drift.
The CLI exercises filesystem changes separately in the Playwright review project.

Run `go test -tags beta_integration ./internal/...` for the full suite, or replace
`...` with a single package. CI includes this command alongside the untagged Go test run.
Each test calls the intended operation directly with supplied values. No real
files, Git, processes, registry or GitHub services are needed.

| Source under `acceptance/features/` | Package | Go tests (omit `_test.go`) |
| --- | --- | --- |
| I1 · workspace-discovery.feature | workspace | project, setup, drift, sync, removal_sync |
| I2 · review-coverage.feature | versioning | review_inputs, review_plan |
| I3 · artifact-selection.feature | artifacts | selection, digest |
| I4 · release-decisions.feature | publication | delivery, finalization |
| I5 · registry-classification.feature | registry | comparison_inputs, classification |
| C19 · release-history.feature | releases | identity (synthetic ambiguity only) |

The direct test calls and assertions describe the decisions under review.

The package sources define the current internal Go types. See
[the native harness](../test-harness/README.md) for Linux CLI, Git, network
and disposable registry checks. The synthetic ambiguity case checks the
resolver directly. The CLI scenario independently runs inspect and publish
against real approval records with synthetic IDs at the Git adapter boundary.
A reviewed Git bundle can optionally supply the history instead.
