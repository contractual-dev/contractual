import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectAnnouncement,
  expectNoChanges,
  expectNoChangesets,
  setupUnchangedOrder,
  expectNoBreaks,
  setupOrderWithoutChangesets,
  expectVersion,
} from './contract-checks.js';
import { fileExists, readFile, setupRepoWithConfig } from '../support/helpers.js';
import { editOrder, fixture, proposal, propose, schema, versions } from '../support/review.js';

function expectRecordedOrder(workspace: Workspace, version: string) {
  expect(workspace.result.stdout).toContain(version);
  const recorded = versions(workspace.dir).order;
  expect(recorded).toBeDefined();
  expect(recorded.version).toBe(version);
}

Feature(base, 'acceptance/features/review-version-history.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Removing a field leads to a new baseline for future comparisons'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the first changeset for order requests a major release', () => {
        setupRepoWithConfig(workspace.dir, [schema('order')]);
        editOrder(workspace.dir, 'base');
        propose(
          workspace.dir,
          'initial-release.md',
          { order: 'major' },
          '\n## order\n\n- **[major]** Initial release of order schema'
        );
      });
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('version 1.0.0 is announced and recorded for order', () =>
        expectRecordedOrder(workspace, '1.0.0')
      );
      await And('no Markdown changesets remain pending', () => expectNoChangesets(workspace));
      await And('the project has an order.json snapshot and a changelog entry for 1.0.0', () => {
        expect(fileExists(workspace.dir, '.contractual/snapshots/order.json')).toBe(true);
        expect(fileExists(workspace.dir, 'CHANGELOG.md')).toBe(true);
        expect(readFile(workspace.dir, 'CHANGELOG.md')).toContain('1.0.0');
      });
      await When('I remove customer_email from order', () =>
        editOrder(workspace.dir, 'field-removed')
      );
      await And('I run "contractual changeset"', () => workspace.run('contractual changeset'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('Contractual announces a new changeset', () => expectAnnouncement(workspace));
      await And('the generated Markdown proposes a major release', () => {
        expect(proposal(workspace.dir)).toMatch(/major/i);
      });
      await When('I run "contractual status"', () => workspace.run('contractual status'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the report shows a pending major release from 1.0.0 to 2.0.0', () => {
        const report = workspace.result.stdout;
        expect(report).toContain('1.0.0');
        expect(report).toContain('2.0.0');
        expect(report).toMatch(/major/i);
        expect(report).toMatch(/pending/i);
      });
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('version 2.0.0 is announced and recorded for order', () =>
        expectRecordedOrder(workspace, '2.0.0')
      );
      await And('the changelog covers both 2.0.0 and 1.0.0', () => {
        const log = readFile(workspace.dir, 'CHANGELOG.md');
        expect(log).toContain('2.0.0');
        expect(log).toContain('1.0.0');
      });
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the report shows no outstanding breaking change', () => expectNoBreaks(workspace));
    }
  );

  test(
    ...Scenario('Follow an initial release with a new field and a documentation fix'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('order-schema matches its snapshot and has a first major release pending', () => {
        setupRepoWithConfig(workspace.dir, [schema('order-schema')]);
        editOrder(workspace.dir, 'base');
        fixture(
          workspace.dir,
          'json-schema/order-base.json',
          '.contractual/snapshots/order-schema.json'
        );
        propose(
          workspace.dir,
          'release-1.md',
          { 'order-schema': 'major' },
          '\n## order-schema\n\n- **[major]** Initial release'
        );
      });
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the recorded version of order-schema is 1.0.0', () =>
        expectVersion(workspace, 'order-schema', '1.0.0')
      );
      await When('I add optional tracking_number to order-schema', () =>
        editOrder(workspace.dir, 'optional-field-added')
      );
      await And('I run "contractual changeset"', () => workspace.run('contractual changeset'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the recorded version of order-schema is 1.1.0', () =>
        expectVersion(workspace, 'order-schema', '1.1.0')
      );
      await When('I update the order description and request a patch', () => {
        editOrder(workspace.dir, 'description-changed');
        propose(
          workspace.dir,
          'patch-desc.md',
          { 'order-schema': 'patch' },
          '\n## order-schema\n\n- **[patch]** Updated description text'
        );
      });
      await And('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the recorded version of order-schema is 1.1.1', () =>
        expectVersion(workspace, 'order-schema', '1.1.1')
      );
      await And('the changelog lists 1.1.1, 1.1.0 and 1.0.0 in that order', () => {
        const log = readFile(workspace.dir, 'CHANGELOG.md');
        for (const version of ['1.0.0', '1.1.0', '1.1.1']) expect(log).toContain(version);
        expect(log.indexOf('1.1.1')).toBeLessThan(log.indexOf('1.1.0'));
        expect(log.indexOf('1.1.0')).toBeLessThan(log.indexOf('1.0.0'));
      });
    }
  );

  test(
    ...Scenario('Two contracts start together and then move at different speeds'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'one changeset requests the first major release of order-schema and user-schema',
        () => {
          setupRepoWithConfig(workspace.dir, [schema('order-schema'), schema('user-schema')]);
          editOrder(workspace.dir, 'base');
          fixture(workspace.dir, 'json-schema/order-base.json', 'schemas/user.json');
          propose(
            workspace.dir,
            'initial.md',
            { 'order-schema': 'major', 'user-schema': 'major' },
            '\nInitial release of both schemas'
          );
        }
      );
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('both schemas are recorded at 1.0.0', () => {
        const current = versions(workspace.dir);
        expect(current['order-schema'].version).toBe('1.0.0');
        expect(current['user-schema'].version).toBe('1.0.0');
      });
      await When(
        'I remove customer_email from order-schema and request a major release for orders alone',
        () => {
          editOrder(workspace.dir, 'field-removed');
          propose(
            workspace.dir,
            'order-breaking.md',
            { 'order-schema': 'major' },
            '\n## order-schema\n\n- **[BREAKING]** Removed customer_email field'
          );
        }
      );
      await And('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('order-schema moves to 2.0.0 while user-schema stays at 1.0.0', () => {
        const current = versions(workspace.dir);
        expect(current['order-schema'].version).toBe('2.0.0');
        expect(current['user-schema'].version).toBe('1.0.0');
      });
      await When('I run "contractual status"', () => workspace.run('contractual status'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('I see order-schema at 2.0.0 alongside user-schema', () => {
        for (const text of ['order-schema', '2.0.0', 'user-schema'])
          expect(workspace.result.stdout).toContain(text);
      });
    }
  );

  test(
    ...Scenario('Asking for another proposal immediately after release finds nothing new'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('order-schema is unchanged since its 1.0.0 snapshot', () =>
        setupUnchangedOrder(workspace)
      );
      await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('Contractual reports no changes', () => expectNoChanges(workspace));
      await And('no Markdown changesets remain pending', () => expectNoChangesets(workspace));
    }
  );

  test(
    ...Scenario('A release cycle can finish without advancing any version'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('order-schema is at 1.0.0 with no pending changesets', () =>
        setupOrderWithoutChangesets(workspace)
      );
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('Contractual reports there is no pending work to version', () => {
        expect(workspace.result.stdout).toMatch(/no pending|nothing to version/i);
      });
      await And('the recorded version of order-schema is 1.0.0', () =>
        expectVersion(workspace, 'order-schema', '1.0.0')
      );
    }
  );
});
