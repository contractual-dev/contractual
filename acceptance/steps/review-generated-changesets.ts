import { Given, Then, expect } from '../support/bdd.js';
import { listFiles, setupRepoWithConfig } from '../support/helpers.js';
import { editOrder, fixture, order, proposal, record, schema } from '../support/review.js';

Given('a 1.0.0 snapshot of order-schema', ({ workspace }) => order(workspace.dir));
Given('I have removed customer_email in the working copy', ({ workspace }) =>
  editOrder(workspace.dir, 'field-removed')
);
Given('I have added optional tracking_number in the working copy', ({ workspace }) =>
  editOrder(workspace.dir, 'optional-field-added')
);
Given(
  'I removed customer_email from order-schema and added optional tracking_number to user-schema',
  ({ workspace }) => {
    editOrder(workspace.dir, 'field-removed');
    fixture(workspace.dir, 'json-schema/order-optional-field-added.json', 'schemas/user.json');
  }
);

Then(
  /^the new Markdown changeset requests a (major|minor) release for order-schema$/,
  ({ workspace }, bump) => {
    expect(proposal(workspace.dir)).toMatch(new RegExp('"order-schema":\\s*' + bump));
  }
);
Then(
  /^it has an order-schema heading and a bold \[(BREAKING|minor)\] label$/,
  ({ workspace }, label) => {
    const markdown = proposal(workspace.dir);
    expect(markdown).toMatch(/##\s*order-schema/);
    expect(markdown).toContain('**[' + label + ']**');
  }
);
Then('Contractual announces a new changeset', ({ workspace }) =>
  expect(workspace.result.stdout).toMatch(/created changeset/i)
);
Then(/^it points me to a \.md file in \.contractual\/changesets$/, ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/\.contractual\/changesets/);
  expect(workspace.result.stdout).toMatch(/\.md/);
});
Then(
  'one Markdown changeset requests a major release for order-schema and a minor release for user-schema',
  ({ workspace }) => {
    const markdown = proposal(workspace.dir);
    expect(markdown).toMatch(/"order-schema":\s*major/);
    expect(markdown).toMatch(/"user-schema":\s*minor/);
  }
);
Then('each contract has its own heading in that changeset', ({ workspace }) => {
  const markdown = proposal(workspace.dir);
  expect(markdown).toMatch(/##\s*order-schema/);
  expect(markdown).toMatch(/##\s*user-schema/);
});

Given('response-api 1.0.0 promises goals in its responses', ({ workspace }) => {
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
Given('request-api 1.0.0 requires goals in its requests', ({ workspace }) => {
  fixture(
    workspace.dir,
    'openapi/required-properties-base.yaml',
    '.contractual/snapshots/request-api.yaml'
  );
  record(workspace.dir, { 'response-api': '1.0.0', 'request-api': '1.0.0' });
});
Given('I have made goals optional in both OpenAPI documents', ({ workspace }) => {
  for (const side of ['response', 'request']) {
    fixture(workspace.dir, 'openapi/' + side + '-goals-optional.yaml', 'specs/' + side + '.yaml');
  }
});
Then(
  'the changeset requests a major release for response-api and a minor release for request-api',
  ({ workspace }) => {
    const markdown = proposal(workspace.dir);
    expect(markdown).toMatch(/"response-api":\s*major/);
    expect(markdown).toMatch(/"request-api":\s*minor/);
  }
);
Then('the response-api section marks the change in bold as [BREAKING]', ({ workspace }) => {
  expect(proposal(workspace.dir)).toMatch(/## response-api[\s\S]*\*\*\[BREAKING\]\*\*/);
});
Then('the request-api section marks the change in bold as [minor]', ({ workspace }) => {
  expect(proposal(workspace.dir)).toMatch(/## request-api[\s\S]*\*\*\[minor\]\*\*/);
});

Given('order-schema has no recorded version or snapshot', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [schema('order-schema')]);
  editOrder(workspace.dir, 'base');
});
Given('order-schema matches its 1.0.0 snapshot', ({ workspace }) => order(workspace.dir));
Given(
  'order-schema dropped customer_email since 1.0.0 but has compatibility checks disabled',
  ({ workspace }) => {
    order(workspace.dir, 'field-removed', false);
  }
);
Then('Contractual reports no changes', ({ workspace }) =>
  expect(workspace.result.stdout).toMatch(/no changes/i)
);
Then('no Markdown changesets remain pending', ({ workspace }) =>
  expect(listFiles(workspace.dir, '.contractual/changesets')).toHaveLength(0)
);
