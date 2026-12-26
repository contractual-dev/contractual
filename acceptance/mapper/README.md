# Write a scenario as a Playwright test

Pair a reviewed `.feature` with a `.spec.ts` of the same base name. For example, the first [status scenario](../features/workspace-version-status.feature) can use the existing workspace fixture. Include the other scenarios in the same block.

```ts
import { readdirSync } from 'node:fs';
import { expect, test as project } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';

Feature(project, 'acceptance/features/workspace-version-status.feature', ({ test, Scenario }) => {
  test(...Scenario('Find out why there is no project status'), async ({
    workspace, Given, When, Then, And,
  }) => {
    await Given('I am in an empty directory', () => expect(readdirSync(workspace.dir)).toEqual([]));
    const result = await When('I run "contractual status"', () => workspace.run('contractual status'));
    await Then('the command exits with code 1', () => expect(result.exitCode).toBe(1));
    await And('the message points me to contractual.yaml or project initialization', () =>
      expect(result.stdout + result.stderr).toMatch(/contractual\.yaml|init/i));
  });
});
```

`test` is Playwright's native test with extra fixtures. `Scenario` supplies its title and tags. `Feature` and `Rule` group tests with `test.describe`. `Background` runs through `test.beforeEach`. Each awaited callback becomes a `test.step`. Reuse ordinary helpers for repeated actions and keep assertions inside each outcome.

For an outline, loop over `Examples('Review just the <severity> findings')` and register one test per row as in [the order review](../regression/compare-order-snapshots.spec.ts). Use the expanded step text and the string values from `row`. A step with a data table accepts one callback argument providing `rows()` and `hashes()`. Other callbacks take no arguments. Doc strings are unsupported.

## Checking drift

[Discovery](../../test-harness/README.md#next-beta-acceptance-tests) compares the full scenario inventory, tags and skips. During execution the mapper checks each keyword, text and position against the official Cucumber compiler output. It reports unconsumed steps when a test would otherwise pass. A skipped case or an early failure leaves later steps unchecked. The reporter counts outcome assertions. Reviewers still need to judge what those assertions establish.
