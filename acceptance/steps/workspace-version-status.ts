import { Given, Then, expect } from '../support/bdd.js';
import { setupRepoWithConfig } from '../support/helpers.js';
import { editOrder, propose, schema, schemas } from '../support/review.js';

Then(
  'the message points me to contractual.yaml or project initialization',
  ({ workspace: { result } }) => {
    expect(result.stdout + result.stderr).toMatch(/contractual\.yaml|init/i);
  }
);
Given(
  'I have configured order-schema without recording a version or writing a changeset',
  ({ workspace }) => {
    setupRepoWithConfig(workspace.dir, [schema('order-schema')]);
    editOrder(workspace.dir, 'base');
  }
);
Then('the version is shown as 0.0.0 or unreleased', ({ workspace }) =>
  expect(workspace.result.stdout).toMatch(/0\.0\.0|unreleased/i)
);
Then('the report says there are no pending changesets', ({ workspace }) =>
  expect(workspace.result.stdout).toMatch(/no pending changeset/i)
);

Given(
  'the recorded versions are 1.2.3 for order-schema and 2.0.0 for user-schema',
  ({ workspace }) => {
    schemas(workspace.dir, { 'order-schema': '1.2.3', 'user-schema': '2.0.0' });
  }
);
Then('I see order-schema at 1.2.3 and user-schema at 2.0.0', ({ workspace }) => {
  for (const text of ['order-schema', '1.2.3', 'user-schema', '2.0.0'])
    expect(workspace.result.stdout).toContain(text);
});
Given('friendly-tiger.md requests a minor release of order-schema from 1.0.0', ({ workspace }) => {
  schemas(workspace.dir, { 'order-schema': '1.0.0' });
  propose(
    workspace.dir,
    'friendly-tiger.md',
    { 'order-schema': 'minor' },
    '\n## order-schema\n\n- **[minor]** Added optional tracking_number field'
  );
});
Then('I see friendly-tiger.md among the pending changesets', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/pending/i);
  expect(workspace.result.stdout).toContain('friendly-tiger.md');
});
Then('I see the minor request for order-schema', ({ workspace }) => {
  expect(workspace.result.stdout).toContain('order-schema');
  expect(workspace.result.stdout).toMatch(/minor/i);
});
Given(
  'fix-typo.md requests a patch while add-field.md requests a minor release',
  ({ workspace }) => {
    propose(
      workspace.dir,
      'fix-typo.md',
      { 'order-schema': 'patch' },
      '\nFixed typo in description'
    );
    propose(workspace.dir, 'add-field.md', { 'order-schema': 'minor' }, '\nAdded optional field');
  }
);
Then('the report counts two changesets', ({ workspace }) =>
  expect(workspace.result.stdout).toMatch(/2.*changeset/i)
);
Then('the projected version is 1.1.0', ({ workspace }) =>
  expect(workspace.result.stdout).toContain('1.1.0')
);

Given('breaking-change.md requests a major release of order-schema from 1.0.0', ({ workspace }) => {
  schemas(workspace.dir, { 'order-schema': '1.0.0', 'user-schema': '1.5.0' });
  propose(
    workspace.dir,
    'breaking-change.md',
    { 'order-schema': 'major' },
    '\n## order-schema\n\n- **[BREAKING]** Removed customer_email field'
  );
});
Given('the same changeset requests a patch for user-schema from 1.5.0', ({ workspace }) => {
  propose(
    workspace.dir,
    'breaking-change.md',
    { 'order-schema': 'major', 'user-schema': 'patch' },
    '\n## order-schema\n\n- **[BREAKING]** Removed customer_email field\n\n## user-schema\n\n- **[patch]** Updated description'
  );
});
Then('the projections include a major release at 2.0.0 and a patch at 1.5.1', ({ workspace }) => {
  const report = workspace.result.stdout;
  expect(report).toContain('2.0.0');
  expect(report).toContain('1.5.1');
  expect(report).toMatch(/major/i);
  expect(report).toMatch(/patch/i);
});
