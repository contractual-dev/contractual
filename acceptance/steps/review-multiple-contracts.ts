import type { DataTable } from 'playwright-bdd';
import { Given, Then, expect } from '../support/bdd.js';
import { setupRepoWithConfig, writeFile, fileExists } from '../support/helpers.js';
import {
  editOrder,
  fixture,
  proposal,
  propose,
  record,
  schema,
  schemas,
  versions,
} from '../support/review.js';
import { petstore, petstoreFile, orderFile, register } from './project-documents.js';

const api = { ...petstore, name: 'petstore-api' };
Given('the project tracks these contracts', ({ workspace }, table: DataTable) => {
  const rows = table.hashes();
  register(
    workspace.dir,
    ...rows.map((row) => (row.format === 'openapi' ? api : schema(row.contract)))
  );
  record(workspace.dir, Object.fromEntries(rows.map((row) => [row.contract, row.version])));
});
Then('I see all three contracts with their formats and recorded versions', ({ workspace }) => {
  for (const text of [
    'petstore-api',
    'openapi',
    '1.2.0',
    'order-schema',
    'json-schema',
    '2.0.0',
    'user-schema',
    '1.0.5',
  ]) {
    expect(workspace.result.stdout).toContain(text);
  }
});

Given('the project includes the Petstore OpenAPI document as petstore-api', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [api, schema('order-schema'), schema('user-schema')]);
  fixture(workspace.dir, petstoreFile, api.path);
});
Given('order-schema and user-schema are valid JSON Schemas', ({ workspace }) => {
  editOrder(workspace.dir, 'base');
  fixture(workspace.dir, orderFile, 'schemas/user.json');
});
Given('valid-api opts out of linting and another-valid is a valid JSON Schema', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [
    { name: 'valid-api', type: 'openapi', path: 'specs/valid.yaml', lint: false },
    schema('invalid-schema'),
    schema('another-valid', 'valid'),
  ]);
  fixture(workspace.dir, petstoreFile, 'specs/valid.yaml');
  fixture(workspace.dir, orderFile, 'schemas/valid.json');
});
Given(
  'invalid-schema declares its type as {string} and the type of id as the number {int}',
  ({ workspace }, type, idType) => {
    writeFile(
      workspace.dir,
      'schemas/invalid.json',
      JSON.stringify({ type, properties: { id: { type: idType } } })
    );
  }
);
Then(/^the JSON lint report covers (two|three) contracts$/, ({ workspace }, count) => {
  expect(JSON.parse(workspace.result.stdout).results).toHaveLength(count === 'two' ? 2 : 3);
});
Then('it lists errors for {word}', ({ workspace }, name) => {
  const report = JSON.parse(workspace.result.stdout);
  const result = report.results.find((entry: { contract: string }) => entry.contract === name);
  expect(result.errors.length).toBeGreaterThan(0);
});

Given(/^petstore-api lost GET \/pet\/findByTags since its 1\.0\.0 snapshot$/, ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [api, schema('order-schema')]);
  fixture(workspace.dir, petstoreFile, '.contractual/snapshots/petstore-api.yaml');
  fixture(workspace.dir, 'openapi/petstore-breaking-endpoint-removed.yaml', api.path);
});
Given('order-schema lost customer_email since its 1.0.0 snapshot', ({ workspace }) => {
  fixture(workspace.dir, orderFile, '.contractual/snapshots/order-schema.json');
  editOrder(workspace.dir, 'field-removed');
  record(workspace.dir, { 'petstore-api': '1.0.0', 'order-schema': '1.0.0' });
});
Then('the report covers both contracts', ({ workspace }) => {
  expect(JSON.parse(workspace.result.stdout).results).toHaveLength(2);
});
Then('the only JSON comparison is for order-schema', ({ workspace }) => {
  const { results } = JSON.parse(workspace.result.stdout);
  expect(results).toHaveLength(1);
  expect(results[0].contract).toBe('order-schema');
});
Then('order-schema has at least one breaking change', ({ workspace }) => {
  const { results } = JSON.parse(workspace.result.stdout);
  const order = results.find((entry: { contract: string }) => entry.contract === 'order-schema');
  expect(order.summary.breaking).toBeGreaterThan(0);
});
Then('user-schema has zero breaking and zero non-breaking changes', ({ workspace }) => {
  const { results } = JSON.parse(workspace.result.stdout);
  const user = results.find((entry: { contract: string }) => entry.contract === 'user-schema');
  expect(user.summary.breaking).toBe(0);
  expect(user.summary.nonBreaking).toBe(0);
});

Given('I have added optional tracking_number only to order-schema', ({ workspace }) =>
  editOrder(workspace.dir, 'optional-field-added')
);
Then(
  'the generated Markdown changeset names order-schema and omits user-schema',
  ({ workspace }) => {
    const markdown = proposal(workspace.dir);
    expect(markdown).toContain('order-schema');
    expect(markdown).not.toContain('user-schema');
  }
);

Given(
  'one changeset requests a major release of order-schema from 2.0.0 and a patch for user-schema from 1.0.5',
  ({ workspace }) => {
    schemas(workspace.dir, { 'order-schema': '2.0.0', 'user-schema': '1.0.5' });
    workspace.review.sharedFile = 'changeset-' + Date.now() + '.md';
    propose(
      workspace.dir,
      workspace.review.sharedFile,
      { 'order-schema': 'major', 'user-schema': 'patch' },
      '\nMultiple contracts bumped independently'
    );
  }
);
Then('order-schema is recorded at 3.0.0 and user-schema at 1.0.6', ({ workspace }) => {
  const current = versions(workspace.dir);
  expect(current['order-schema'].version).toBe('3.0.0');
  expect(current['user-schema'].version).toBe('1.0.6');
});
Then('both schemas have JSON snapshots', ({ workspace }) => {
  expect(fileExists(workspace.dir, '.contractual/snapshots/order-schema.json')).toBe(true);
  expect(fileExists(workspace.dir, '.contractual/snapshots/user-schema.json')).toBe(true);
});
Then('the shared changeset is no longer pending', ({ workspace }) => {
  expect(workspace.review.sharedFile).toBeDefined();
  expect(fileExists(workspace.dir, '.contractual/changesets/' + workspace.review.sharedFile)).toBe(
    false
  );
});
