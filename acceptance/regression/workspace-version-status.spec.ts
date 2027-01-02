import { test as base, expect } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectEmptyDirectory,
  expectSuccess,
  expectExitCode,
  setupOrder,
} from './contract-checks.js';
import { setupRepoWithConfig } from '../support/helpers.js';
import { editOrder, propose, schema, schemas } from '../support/review.js';

Feature(base, 'acceptance/features/workspace-version-status.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Find out why there is no project status'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('I am in an empty directory', () => expectEmptyDirectory(workspace));
      await When('I run "contractual status"', () => workspace.run('contractual status'));
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the message points me to contractual.yaml or project initialization', () => {
        const { result } = workspace;

        expect(result.stdout + result.stderr).toMatch(/contractual\.yaml|init/i);
      });
    }
  );

  test(
    ...Scenario('A new contract is waiting for its first changeset'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'I have configured order-schema without recording a version or writing a changeset',
        () => {
          setupRepoWithConfig(workspace.dir, [schema('order-schema')]);
          editOrder(workspace.dir, 'base');
        }
      );
      await When('I run "contractual status"', () => workspace.run('contractual status'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the version is shown as 0.0.0 or unreleased', () =>
        expect(workspace.result.stdout).toMatch(/0\.0\.0|unreleased/i)
      );
      await And('the report says there are no pending changesets', () =>
        expect(workspace.result.stdout).toMatch(/no pending changeset/i)
      );
    }
  );

  test(
    ...Scenario('Orders and users have different release histories'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the recorded versions are 1.2.3 for order-schema and 2.0.0 for user-schema',
        () => {
          schemas(workspace.dir, { 'order-schema': '1.2.3', 'user-schema': '2.0.0' });
        }
      );
      await When('I run "contractual status"', () => workspace.run('contractual status'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('I see order-schema at 1.2.3 and user-schema at 2.0.0', () => {
        expect(workspace.result.stdout).toMatch(/^\s*order-schema\b.*\r?\n\s*v1\.2\.3(?:\s|$)/m);
        expect(workspace.result.stdout).toMatch(/^\s*user-schema\b.*\r?\n\s*v2\.0\.0(?:\s|$)/m);
      });
    }
  );

  test(
    ...Scenario('Find the changeset responsible for an upcoming minor release'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('friendly-tiger.md requests a minor release of order-schema from 1.0.0', () => {
        schemas(workspace.dir, { 'order-schema': '1.0.0' });
        propose(
          workspace.dir,
          'friendly-tiger.md',
          { 'order-schema': 'minor' },
          '\n## order-schema\n\n- **[minor]** Added optional tracking_number field'
        );
      });
      await When('I run "contractual status"', () => workspace.run('contractual status'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('I see friendly-tiger.md among the pending changesets', () => {
        expect(workspace.result.stdout).toMatch(/pending/i);
        expect(workspace.result.stdout).toContain('friendly-tiger.md');
      });
      await And('I see the minor request for order-schema', () => {
        expect(workspace.result.stdout).toContain('order-schema');
        expect(workspace.result.stdout).toMatch(/minor/i);
      });
    }
  );

  test(
    ...Scenario('Two proposals for orders contribute to one next version'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('order-schema is at 1.0.0', () => setupOrder(workspace));
      await And('fix-typo.md requests a patch while add-field.md requests a minor release', () => {
        propose(
          workspace.dir,
          'fix-typo.md',
          { 'order-schema': 'patch' },
          '\nFixed typo in description'
        );
        propose(
          workspace.dir,
          'add-field.md',
          { 'order-schema': 'minor' },
          '\nAdded optional field'
        );
      });
      await When('I run "contractual status"', () => workspace.run('contractual status'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the report counts two changesets', () =>
        expect(workspace.result.stdout).toMatch(/2.*changeset/i)
      );
      await And('the projected version is 1.1.0', () =>
        expect(workspace.result.stdout).toContain('1.1.0')
      );
    }
  );

  test(
    ...Scenario('One proposal affects orders and users differently'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('breaking-change.md requests a major release of order-schema from 1.0.0', () => {
        schemas(workspace.dir, { 'order-schema': '1.0.0', 'user-schema': '1.5.0' });
        propose(
          workspace.dir,
          'breaking-change.md',
          { 'order-schema': 'major' },
          '\n## order-schema\n\n- **[BREAKING]** Removed customer_email field'
        );
      });
      await And('the same changeset requests a patch for user-schema from 1.5.0', () => {
        propose(
          workspace.dir,
          'breaking-change.md',
          { 'order-schema': 'major', 'user-schema': 'patch' },
          '\n## order-schema\n\n- **[BREAKING]** Removed customer_email field\n\n## user-schema\n\n- **[patch]** Updated description'
        );
      });
      await When('I run "contractual status"', () => workspace.run('contractual status'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('order-schema shows a major bump from 1.0.0 to 2.0.0', () => {
        expect(workspace.result.stdout).toMatch(
          /^\s*order-schema\b.*\r?\n\s*v1\.0\.0 -> v2\.0\.0 \(major\)\s*$/m
        );
      });
      await And('user-schema shows a patch bump from 1.5.0 to 1.5.1', () => {
        expect(workspace.result.stdout).toMatch(
          /^\s*user-schema\b.*\r?\n\s*v1\.5\.0 -> v1\.5\.1 \(patch\)\s*$/m
        );
      });
    }
  );
});
