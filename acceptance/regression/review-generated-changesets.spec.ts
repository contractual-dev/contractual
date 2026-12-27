import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectAnnouncement,
  expectNoChanges,
  expectNoChangesets,
  setupBreakingOrder,
  setupStringAmount,
  changeAmountType,
  setupBothSnapshots,
} from './contract-checks.js';
import { setupRepoWithConfig } from '../support/helpers.js';
import { editOrder, fixture, order, proposal, record, schema } from '../support/review.js';

function expectRequestedBump(workspace: Workspace, bump: string) {
  expect(proposal(workspace.dir)).toMatch(new RegExp('"order-schema":\\s*' + bump));
}

Feature(
  base,
  'acceptance/features/review-generated-changesets.feature',
  ({ test, Scenario, Examples }) => {
    for (const example of Examples('Propose a <bump> release after I have <edit>')) {
      test(...example, async ({ Given, And, When, Then, row, workspace }) => {
        await Given('a 1.0.0 snapshot of order-schema', () => order(workspace.dir));
        await And(`I have ${row.edit} in the working copy`, () => {
          switch (row.edit) {
            case 'removed customer_email':
              return editOrder(workspace.dir, 'field-removed');

            case 'added optional tracking_number':
              return editOrder(workspace.dir, 'optional-field-added');

            default:
              throw new Error('Unknown edit: ' + row.edit);
          }
        });
        await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          `the new Markdown changeset requests a ${row.bump} release for order-schema`,
          () => expectRequestedBump(workspace, row.bump)
        );
        await And(`it has an order-schema heading and a bold ${row.label} label`, () => {
          const label = row.label.slice(1, -1);

          const markdown = proposal(workspace.dir);
          expect(markdown).toMatch(/##\s*order-schema/);
          expect(markdown).toContain('**[' + label + ']**');
        });
      });
    }

    test(
      ...Scenario('Changing the representation of an amount requires a major release'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('the 1.0.0 snapshot of order-schema defines amount as a string', () =>
          setupStringAmount(workspace)
        );
        await And('the working copy defines amount as a number', () => changeAmountType(workspace));
        await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the new Markdown changeset requests a major release for order-schema', () =>
          expectRequestedBump(workspace, 'major')
        );
      }
    );

    test(
      ...Scenario('Find the proposal to edit before committing it'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'I have removed customer_email from order-schema since its 1.0.0 snapshot',
          () => setupBreakingOrder(workspace)
        );
        await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('Contractual announces a new changeset', () => expectAnnouncement(workspace));
        await And('it points me to a .md file in .contractual/changesets', () => {
          expect(workspace.result.stdout).toMatch(/\.contractual\/changesets/);
          expect(workspace.result.stdout).toMatch(/\.md/);
        });
      }
    );

    test(
      ...Scenario('Propose different increases for two contracts in one review'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('order-schema and user-schema each have a 1.0.0 snapshot', () =>
          setupBothSnapshots(workspace)
        );
        await And(
          'I removed customer_email from order-schema and added optional tracking_number to user-schema',
          () => {
            editOrder(workspace.dir, 'field-removed');
            fixture(
              workspace.dir,
              'json-schema/order-optional-field-added.json',
              'schemas/user.json'
            );
          }
        );
        await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          'one Markdown changeset requests a major release for order-schema and a minor release for user-schema',
          () => {
            const markdown = proposal(workspace.dir);
            expect(markdown).toMatch(/"order-schema":\s*major/);
            expect(markdown).toMatch(/"user-schema":\s*minor/);
          }
        );
        await And('each contract has its own heading in that changeset', () => {
          const markdown = proposal(workspace.dir);
          expect(markdown).toMatch(/##\s*order-schema/);
          expect(markdown).toMatch(/##\s*user-schema/);
        });
      }
    );

    test(
      ...Scenario('Making goals optional relaxes a request but weakens a response guarantee'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('response-api 1.0.0 promises goals in its responses', () => {
          setupRepoWithConfig(workspace.dir, [
            { name: 'response-api', type: 'openapi', path: 'specs/response.yaml' },
            { name: 'request-api', type: 'openapi', path: 'specs/request.yaml' },
          ]);
          fixture(
            workspace.dir,
            'openapi/required-properties-base.yaml',
            '.contractual/snapshots/response-api.yaml'
          );
        });
        await And('request-api 1.0.0 requires goals in its requests', () => {
          fixture(
            workspace.dir,
            'openapi/required-properties-base.yaml',
            '.contractual/snapshots/request-api.yaml'
          );
          record(workspace.dir, { 'response-api': '1.0.0', 'request-api': '1.0.0' });
        });
        await And('I have made goals optional in both OpenAPI documents', () => {
          for (const side of ['response', 'request']) {
            fixture(
              workspace.dir,
              'openapi/' + side + '-goals-optional.yaml',
              'specs/' + side + '.yaml'
            );
          }
        });
        await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          'the changeset requests a major release for response-api and a minor release for request-api',
          () => {
            const markdown = proposal(workspace.dir);
            expect(markdown).toMatch(/"response-api":\s*major/);
            expect(markdown).toMatch(/"request-api":\s*minor/);
          }
        );
        await And('the response-api section marks the change in bold as [BREAKING]', () => {
          expect(proposal(workspace.dir)).toMatch(/## response-api[\s\S]*\*\*\[BREAKING\]\*\*/);
        });
        await And('the request-api section marks the change in bold as [minor]', () => {
          expect(proposal(workspace.dir)).toMatch(/## request-api[\s\S]*\*\*\[minor\]\*\*/);
        });
      }
    );

    for (const example of Examples(
      'Leave the changeset directory empty when order-schema <situation>'
    )) {
      test(...example, async ({ Given, When, Then, And, row, workspace }) => {
        await Given(`order-schema ${row.situation}`, () => {
          switch (row.situation) {
            case 'has no recorded version or snapshot':
              setupRepoWithConfig(workspace.dir, [schema('order-schema')]);
              editOrder(workspace.dir, 'base');

              break;
            case 'matches its 1.0.0 snapshot':
              return order(workspace.dir);

            case 'dropped customer_email since 1.0.0 but has compatibility checks disabled':
              order(workspace.dir, 'field-removed', false);

              break;
            default:
              throw new Error('Unknown situation: ' + row.situation);
          }
        });
        await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('Contractual reports no changes', () => expectNoChanges(workspace));
        await And('no Markdown changesets remain pending', () => expectNoChangesets(workspace));
      });
    }
  }
);
