import { test as base, expect } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectExitCode,
  setupUnchangedOrder,
  setupBreakingOrder,
  setupStringAmount,
  changeAmountType,
  setupBothSnapshots,
  removeOrderEmail,
  expectNoChangesDetected,
  expectNoBreaks,
  expectBreakingReport,
} from './contract-checks.js';
import { setupRepoWithConfig } from '../support/helpers.js';
import { editOrder, order, schema } from '../support/review.js';

Feature(base, 'acceptance/features/review-snapshot-compatibility.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('There is no previous version to compare'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('I have just added order-schema and have no snapshot for it', () => {
        const { dir } = workspace;

        setupRepoWithConfig(dir, [schema('order-schema')]);
        editOrder(dir, 'base');
      });
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('Contractual reports no changes detected', () =>
        expectNoChangesDetected(workspace)
      );
    }
  );

  test(
    ...Scenario('The working copy still matches the snapshot'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('order-schema is unchanged since its 1.0.0 snapshot', () =>
        setupUnchangedOrder(workspace)
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the report shows no outstanding breaking change', () => expectNoBreaks(workspace));
    }
  );

  test(
    ...Scenario('Older clients can omit the new tracking number'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'I have added optional tracking_number to order-schema since its 1.0.0 snapshot',
        () => {
          order(workspace.dir, 'optional-field-added');
        }
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the report describes the change as minor or non-breaking', () => {
        expect(workspace.result.stdout).toMatch(/non-breaking|minor|no breaking/i);
      });
    }
  );

  test(
    ...Scenario("An order no longer carries the customer's email"),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('I have removed customer_email from order-schema since its 1.0.0 snapshot', () =>
        setupBreakingOrder(workspace)
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the report flags a breaking change', () =>
        expect(workspace.result.stdout).toMatch(/breaking/i)
      );
    }
  );

  test(
    ...Scenario('Clients expecting a string now receive a number'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('the 1.0.0 snapshot of order-schema defines amount as a string', () =>
        setupStringAmount(workspace)
      );
      await And('the working copy defines amount as a number', () => changeAmountType(workspace));
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the report mentions a breaking change or a type change', () => {
        expect(workspace.result.stdout).toMatch(/breaking|type/i);
      });
    }
  );

  test(
    ...Scenario('A review tool can read the details of a field removal'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('I have removed customer_email from order-schema since its 1.0.0 snapshot', () =>
        setupBreakingOrder(workspace)
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the JSON report marks hasBreaking as true', () =>
        expectBreakingReport(workspace)
      );
      await And('the first entry in the results list includes both changes and a summary', () => {
        const report = JSON.parse(workspace.result.stdout);
        expect(report).toHaveProperty('results');
        expect(Array.isArray(report.results)).toBe(true);
        expect(report.results[0]).toHaveProperty('changes');
        expect(report.results[0]).toHaveProperty('summary');
      });
    }
  );

  test(
    ...Scenario('A change to orders does not block a review of users'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('order-schema and user-schema each have a 1.0.0 snapshot', () =>
        setupBothSnapshots(workspace)
      );
      await And('I have removed customer_email only from order-schema', () =>
        removeOrderEmail(workspace)
      );
      await When('I run "contractual breaking --contract user-schema"', () =>
        workspace.run('contractual breaking --contract user-schema')
      );
      await Then('the command succeeds', () => expectSuccess(workspace));
    }
  );

  test(
    ...Scenario('The team has opted out of compatibility checks for orders'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('order-schema has breaking checks disabled', () =>
        order(workspace.dir, 'base', false)
      );
      await And('I have removed customer_email since its 1.0.0 snapshot', () =>
        editOrder(workspace.dir, 'field-removed')
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('Contractual reports no changes detected', () =>
        expectNoChangesDetected(workspace)
      );
    }
  );
});
