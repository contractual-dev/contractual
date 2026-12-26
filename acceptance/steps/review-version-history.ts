import { Given, When, Then, expect } from '../support/bdd.js';
import { fileExists, readFile, setupRepoWithConfig } from '../support/helpers.js';
import {
  editOrder,
  fixture,
  proposal,
  propose,
  schema,
  schemas,
  versions,
} from '../support/review.js';

Given('the first changeset for order requests a major release', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [schema('order')]);
  editOrder(workspace.dir, 'base');
  propose(
    workspace.dir,
    'initial-release.md',
    { order: 'major' },
    '\n## order\n\n- **[major]** Initial release of order schema'
  );
});
Then('version {word} is announced and recorded for order', ({ workspace }, version) => {
  expect(workspace.result.stdout).toContain(version);
  const recorded = versions(workspace.dir).order;
  expect(recorded).toBeDefined();
  expect(recorded.version).toBe(version);
});
Then('the project has an order.json snapshot and a changelog entry for 1.0.0', ({ workspace }) => {
  expect(fileExists(workspace.dir, '.contractual/snapshots/order.json')).toBe(true);
  expect(fileExists(workspace.dir, 'CHANGELOG.md')).toBe(true);
  expect(readFile(workspace.dir, 'CHANGELOG.md')).toContain('1.0.0');
});
When('I remove customer_email from order', ({ workspace }) =>
  editOrder(workspace.dir, 'field-removed')
);
Then('the generated Markdown proposes a major release', ({ workspace }) => {
  expect(proposal(workspace.dir)).toMatch(/major/i);
});
Then('the report shows a pending major release from 1.0.0 to 2.0.0', ({ workspace }) => {
  const report = workspace.result.stdout;
  expect(report).toContain('1.0.0');
  expect(report).toContain('2.0.0');
  expect(report).toMatch(/major/i);
  expect(report).toMatch(/pending/i);
});
Then('the changelog covers both 2.0.0 and 1.0.0', ({ workspace }) => {
  const log = readFile(workspace.dir, 'CHANGELOG.md');
  expect(log).toContain('2.0.0');
  expect(log).toContain('1.0.0');
});

Given(
  'order-schema matches its snapshot and has a first major release pending',
  ({ workspace }) => {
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
  }
);
When('I add optional tracking_number to order-schema', ({ workspace }) =>
  editOrder(workspace.dir, 'optional-field-added')
);
When('I update the order description and request a patch', ({ workspace }) => {
  editOrder(workspace.dir, 'description-changed');
  propose(
    workspace.dir,
    'patch-desc.md',
    { 'order-schema': 'patch' },
    '\n## order-schema\n\n- **[patch]** Updated description text'
  );
});
Then('the changelog lists 1.1.1, 1.1.0 and 1.0.0 in that order', ({ workspace }) => {
  const log = readFile(workspace.dir, 'CHANGELOG.md');
  for (const version of ['1.0.0', '1.1.0', '1.1.1']) expect(log).toContain(version);
  expect(log.indexOf('1.1.1')).toBeLessThan(log.indexOf('1.1.0'));
  expect(log.indexOf('1.1.0')).toBeLessThan(log.indexOf('1.0.0'));
});

Given(
  'one changeset requests the first major release of order-schema and user-schema',
  ({ workspace }) => {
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
Then('both schemas are recorded at 1.0.0', ({ workspace }) => {
  const current = versions(workspace.dir);
  expect(current['order-schema'].version).toBe('1.0.0');
  expect(current['user-schema'].version).toBe('1.0.0');
});
When(
  'I remove customer_email from order-schema and request a major release for orders alone',
  ({ workspace }) => {
    editOrder(workspace.dir, 'field-removed');
    propose(
      workspace.dir,
      'order-breaking.md',
      { 'order-schema': 'major' },
      '\n## order-schema\n\n- **[BREAKING]** Removed customer_email field'
    );
  }
);
Then('order-schema moves to 2.0.0 while user-schema stays at 1.0.0', ({ workspace }) => {
  const current = versions(workspace.dir);
  expect(current['order-schema'].version).toBe('2.0.0');
  expect(current['user-schema'].version).toBe('1.0.0');
});
Then('I see order-schema at 2.0.0 alongside user-schema', ({ workspace }) => {
  for (const text of ['order-schema', '2.0.0', 'user-schema'])
    expect(workspace.result.stdout).toContain(text);
});

Given('order-schema is at 1.0.0 with no pending changesets', ({ workspace }) => {
  schemas(workspace.dir, { 'order-schema': '1.0.0' });
});
Then('Contractual reports there is no pending work to version', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/no pending|nothing to version/i);
});
