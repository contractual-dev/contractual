import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectExitCode,
  expectMessage,
  expectChangesetCreated,
  expectNamedOutput,
  expectSuccessfulOutput,
} from './contract-checks.js';
import path from 'node:path';
import { stringify } from 'yaml';
import { copyFixture, modifyJSON, writeFile } from '../support/helpers.js';
import {
  compareWithRelease,
  config,
  order,
  orderFile,
  saveRelease,
} from '../steps/project-documents.js';

function writeOriginalOrder(workspace: Workspace) {
  copyFixture(orderFile, path.join(workspace.dir, order.path));
}

function removeCustomerEmail(workspace: Workspace) {
  copyFixture('json-schema/order-field-removed.json', path.join(workspace.dir, order.path));
}

function addTrackingNumber(workspace: Workspace) {
  copyFixture('json-schema/order-optional-field-added.json', path.join(workspace.dir, order.path));
}

function expectOnlyOrderFinding(workspace: Workspace, severity: string, location: string) {
  const { contracts } = JSON.parse(workspace.result.stdout);
  expect(contracts).toEqual({
    'order-schema': expect.objectContaining({
      changes: [expect.objectContaining({ severity, path: location })],
    }),
  });
}

Feature(
  base,
  'acceptance/features/compare-order-snapshots.feature',
  ({ test, Background, Scenario, Examples }) => {
    Background(async ({ Given, workspace }) => {
      await Given(
        'order-schema at schemas/order.json has a saved copy of the original Order schema at 1.0.0',
        () => {
          compareWithRelease(workspace.dir, order, orderFile);
        }
      );
    });

    test(
      ...Scenario('The checkout still matches the last release'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the working file contains the original Order schema', () =>
          writeOriginalOrder(workspace)
        );
        await When('I run "contractual diff"', () => workspace.run('contractual diff'));
        await Then('the command succeeds and prints "no changes"', () =>
          expectSuccessfulOutput(workspace, 'no changes')
        );
      }
    );

    test(
      ...Scenario('A reviewer can tell which contract lost a field'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the working Order schema omits customer_email', () =>
          removeCustomerEmail(workspace)
        );
        await When('I run "contractual diff"', () => workspace.run('contractual diff'));
        await Then(
          'the command succeeds and the output names "order-schema" and mentions "breaking"',
          () => expectNamedOutput(workspace, 'order-schema', 'breaking')
        );
      }
    );

    test(
      ...Scenario('A script can collect the report even when the edit breaks compatibility'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('the working Order schema omits customer_email', () =>
          removeCustomerEmail(workspace)
        );
        await When('I run "contractual diff"', () => workspace.run('contractual diff'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the terminal output mentions "breaking"', () =>
          expectMessage(workspace, 'breaking')
        );
      }
    );

    test(
      ...Scenario('Review orders separately from pending edits to the user schema'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('the working Order schema omits customer_email', () =>
          removeCustomerEmail(workspace)
        );
        await And(
          'user-schema also starts from the Order snapshot at 1.0.0 but adds an optional tracking_number',
          () => {
            const user = { ...order, name: 'user-schema', path: 'schemas/user.json' };
            writeFile(workspace.dir, 'contractual.yaml', stringify({ contracts: [order, user] }));
            copyFixture(
              orderFile,
              path.join(workspace.dir, '.contractual/snapshots/user-schema.json')
            );
            saveRelease(workspace.dir, order.name, user.name);
            copyFixture(
              'json-schema/order-optional-field-added.json',
              path.join(workspace.dir, user.path)
            );
          }
        );
        await When('I run "contractual diff --contract order-schema"', () =>
          workspace.run('contractual diff --contract order-schema')
        );
        await Then(
          'the command succeeds and the output includes "order-schema" but omits "user-schema"',
          () => {
            const included = 'order-schema';
            const omitted = 'user-schema';

            const { exitCode, stdout } = workspace.result;
            expect(exitCode).toBe(0);
            expect(stdout.toLowerCase()).toContain(included.toLowerCase());
            expect(stdout.toLowerCase()).not.toContain(omitted.toLowerCase());
          }
        );
      }
    );

    test(
      ...Scenario('A release tool can read the comparison as JSON'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('the working Order schema omits customer_email', () =>
          removeCustomerEmail(workspace)
        );
        await When('I run "contractual diff --format json"', () =>
          workspace.run('contractual diff --format json')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          'the only order-schema finding in the JSON report is "breaking" at "/properties/customer_email"',
          () => expectOnlyOrderFinding(workspace, 'breaking', '/properties/customer_email')
        );
        await And(
          'the order-schema report counts one breaking change and suggests a major bump',
          () => {
            const { contracts } = JSON.parse(workspace.result.stdout);
            expect(contracts['order-schema']).toMatchObject({
              summary: { breaking: 1, nonBreaking: 0, patch: 0, unknown: 0 },
              suggestedBump: 'major',
            });
          }
        );
      }
    );

    for (const example of Examples('Review just the <severity> findings')) {
      test(...example, async ({ Given, And, When, Then, row, workspace }) => {
        await Given('the working Order schema adds optional tracking_number', () =>
          addTrackingNumber(workspace)
        );
        await And('I also remove customer_email from the working Order schema', () => {
          modifyJSON(workspace.dir, order.path, (document) => {
            const schema = document as { properties: Record<string, unknown> };
            delete schema.properties.customer_email;
            return schema;
          });
        });
        await When(`I run "contractual diff --severity ${row.severity} --format json"`, () =>
          workspace.run(`contractual diff --severity ${row.severity} --format json`)
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          `the only order-schema finding in the JSON report is "${row.severity}" at "${row.path}"`,
          () => expectOnlyOrderFinding(workspace, row.severity, row.path)
        );
      });
    }

    test(
      ...Scenario('A reviewer asks where the edit occurred'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the working Order schema omits customer_email', () =>
          removeCustomerEmail(workspace)
        );
        await When('I run "contractual diff --verbose"', () =>
          workspace.run('contractual diff --verbose')
        );
        await Then('the command succeeds and prints a "path:" label', () => {
          const label = 'path:';

          expect(workspace.result.exitCode).toBe(0);
          expect(workspace.result.stdout.toLowerCase()).toContain(label.toLowerCase());
        });
      }
    );

    test(
      ...Scenario('A project can exclude orders from the comparison'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('the working Order schema omits customer_email', () =>
          removeCustomerEmail(workspace)
        );
        await And('order-schema has "breaking: false" in contractual.yaml', () => {
          const current = config(workspace.dir);
          current.contracts[0].breaking = false;
          writeFile(workspace.dir, 'contractual.yaml', stringify(current));
        });
        await When('I run "contractual diff"', () => workspace.run('contractual diff'));
        await Then(
          'the command succeeds and mentions a disabled check, a skip or no changes',
          () => {
            expect(workspace.result.exitCode).toBe(0);
            expect(workspace.result.stdout).toMatch(/disabled|skipped|no changes/i);
          }
        );
      }
    );

    for (const example of Examples('Decide whether to allow a revision that <edit>')) {
      test(...example, async ({ Given, When, Then, row, workspace }) => {
        await Given(`the working Order schema ${row.edit}`, () => {
          switch (row.edit) {
            case 'omits customer_email':
              return removeCustomerEmail(workspace);

            case 'adds optional tracking_number':
              return addTrackingNumber(workspace);

            default:
              throw new Error('Unknown edit: ' + row.edit);
          }
        });
        await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
        await Then(`the command exits with code ${row.code}`, () =>
          expectExitCode(workspace, Number(row.code))
        );
      });
    }

    test(
      ...Scenario('Record the removal for the next release'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the working Order schema omits customer_email', () =>
          removeCustomerEmail(workspace)
        );
        await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
        await Then('the command succeeds and reports that it created a changeset', () =>
          expectChangesetCreated(workspace)
        );
      }
    );

    test(
      ...Scenario('Ask for a changeset before making any edits'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the working file contains the original Order schema', () =>
          writeOriginalOrder(workspace)
        );
        await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
        await Then('the command succeeds and the output contains "no change"', () => {
          const message = 'no change';

          expect(workspace.result.exitCode).toBe(0);
          expect(workspace.result.stdout.toLowerCase()).toContain(message.toLowerCase());
        });
      }
    );
  }
);
