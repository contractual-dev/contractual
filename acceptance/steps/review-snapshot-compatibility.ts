import { Given, Then, expect } from '../support/bdd.js';
import { setupRepoWithConfig } from '../support/helpers.js';
import { editOrder, order, schema, schemas } from '../support/review.js';

Given('I have just added order-schema and have no snapshot for it', ({ workspace: { dir } }) => {
  setupRepoWithConfig(dir, [schema('order-schema')]);
  editOrder(dir, 'base');
});

Given('order-schema is unchanged since its 1.0.0 snapshot', ({ workspace }) =>
  order(workspace.dir)
);
Given(
  'I have added optional tracking_number to order-schema since its 1.0.0 snapshot',
  ({ workspace }) => {
    order(workspace.dir, 'optional-field-added');
  }
);
Given(
  'I have removed customer_email from order-schema since its 1.0.0 snapshot',
  ({ workspace }) => {
    order(workspace.dir, 'field-removed');
  }
);
Given('the 1.0.0 snapshot of order-schema defines amount as a string', ({ workspace }) =>
  order(workspace.dir)
);
Given('the working copy defines amount as a number', ({ workspace }) =>
  editOrder(workspace.dir, 'type-changed')
);

Given('order-schema and user-schema each have a 1.0.0 snapshot', ({ workspace }) => {
  schemas(workspace.dir, { 'order-schema': '1.0.0', 'user-schema': '1.0.0' }, true);
});
Given('I have removed customer_email only from order-schema', ({ workspace }) =>
  editOrder(workspace.dir, 'field-removed')
);
Given('order-schema has breaking checks disabled', ({ workspace }) =>
  order(workspace.dir, 'base', false)
);
Given('I have removed customer_email since its 1.0.0 snapshot', ({ workspace }) =>
  editOrder(workspace.dir, 'field-removed')
);

Then('Contractual reports no changes detected', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/no changes detected/i);
});
Then('the report shows no outstanding breaking change', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/no.*change|no breaking/i);
});
Then('the report describes the change as minor or non-breaking', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/non-breaking|minor|no breaking/i);
});
Then('the report flags a breaking change', ({ workspace }) =>
  expect(workspace.result.stdout).toMatch(/breaking/i)
);
Then('the report mentions a breaking change or a type change', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/breaking|type/i);
});
Then('the JSON report marks hasBreaking as true', ({ workspace }) => {
  const report = JSON.parse(workspace.result.stdout);
  expect(report).toHaveProperty('hasBreaking');
  expect(report.hasBreaking).toBe(true);
});
Then('the first entry in the results list includes both changes and a summary', ({ workspace }) => {
  const report = JSON.parse(workspace.result.stdout);
  expect(report).toHaveProperty('results');
  expect(Array.isArray(report.results)).toBe(true);
  expect(report.results[0]).toHaveProperty('changes');
  expect(report.results[0]).toHaveProperty('summary');
});
