import { Given, Then, expect } from '../support/bdd.js';
import { compareWithRelease, petstore, petstoreFile } from './project-documents.js';

const proposals: Record<string, Record<string, string>> = {
  '3.0': {
    'removes /pet/findByTags': 'petstore-breaking-endpoint-removed',
    'adds GET /pet/health': 'petstore-nonbreaking-endpoint-added',
    'changes Order.id from integer to text': 'petstore-breaking-type-changed',
    'rewrites the service description': 'petstore-nonbreaking-description',
    'matches the saved API': 'petstore-identical',
  },
  '3.1': {
    'removes /pets/{petId}': 'petstore-31-breaking-endpoint-removed',
    'stops returning null in Pet.tag': 'petstore-31-breaking-type-narrowed',
    'requires the new apiKey query parameter': 'petstore-31-breaking-required-param',
    'matches the saved API': 'petstore-31-base',
    'returns an integer or string for Pet.id': 'petstore-31-nonbreaking-type-widened',
    'adds the optional offset query parameter': 'petstore-31-nonbreaking-optional-param',
    'revises summaries and operation text': 'petstore-31-description-changed',
  },
};

Given(
  /^the OpenAPI (3\.0|3\.1) Petstore proposal (.+)$/,
  ({ workspace }, format: string, edit: string) => {
    const current = proposals[format][edit];
    if (!current) throw new Error('Missing OpenAPI ' + format + ' example for ' + edit);
    const saved = format === '3.0' ? petstoreFile : 'openapi/petstore-31-base.yaml';
    compareWithRelease(workspace.dir, petstore, saved, 'openapi/' + current + '.yaml');
  }
);

Given(
  /^POST \/agents previously required goals in both directions and now makes it optional in the (request|response)$/,
  ({ workspace }, side: string) => {
    const agents = { name: 'agents', type: 'openapi', path: 'specs/agents.yaml' };
    compareWithRelease(
      workspace.dir,
      agents,
      'openapi/required-properties-base.yaml',
      'openapi/' + side + '-goals-optional.yaml'
    );
  }
);

const circular = { name: 'circular-api', type: 'openapi', path: 'specs/api.yaml' };
const recursiveSchema = 'openapi/circular-refs-base.yaml';

Given(
  'the saved and proposed circular-api documents both describe the same recursive categories and nodes',
  ({ workspace }) => {
    compareWithRelease(workspace.dir, circular, recursiveSchema, recursiveSchema);
  }
);

Given(
  'the circular-api proposal changes Category.id from integer to string while keeping the recursive links',
  ({ workspace }) => {
    compareWithRelease(
      workspace.dir,
      circular,
      recursiveSchema,
      'openapi/circular-refs-breaking.yaml'
    );
  }
);

Then(/^the JSON report sets hasBreaking to (true|false)$/, ({ workspace }, expected: string) => {
  expect(JSON.parse(workspace.result.stdout).hasBreaking).toBe(expected === 'true');
});

Then(
  'the results array is nonempty and names {string} in its first entry',
  ({ workspace }, name: string) => {
    const { results } = JSON.parse(workspace.result.stdout);
    expect(Array.isArray(results)).toBe(true);
    expect(results.length).toBeGreaterThan(0);
    expect(results[0]).toHaveProperty('contract', name);
  }
);

Then('the output indicates no changes, no breaks or identical documents', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/no.*change|no breaking|identical/i);
});

Then(
  'the output describes a non-breaking change, a minor release or no breaks',
  ({ workspace }) => {
    expect(workspace.result.stdout).toMatch(/non-breaking|minor|no breaking/i);
  }
);

Then('the first result suggests a {string} version bump', ({ workspace }, bump: string) => {
  expect(JSON.parse(workspace.result.stdout).results[0].suggestedBump).toBe(bump);
});

function petstoreChanges(stdout: string): { category: string; message: string }[] {
  return JSON.parse(stdout).contracts?.petstore?.changes ?? [];
}

Then(
  'the Petstore {string} message includes {string} and excludes {string}',
  ({ workspace }, category: string, phrase: string, excluded: string) => {
    const change = petstoreChanges(workspace.result.stdout).find(
      (item) => item.category === category
    );
    expect(change).toBeDefined();
    expect(change!.message.toLowerCase()).toContain(phrase.toLowerCase());
    expect(change!.message.toLowerCase()).not.toContain(excluded.toLowerCase());
  }
);

Then(
  'the command succeeds and the Petstore change messages omit both {string} and {string}',
  ({ workspace }, slash: string, tilde: string) => {
    expect(workspace.result.exitCode).toBe(0);
    const changes = petstoreChanges(workspace.result.stdout);
    expect(changes.length).toBeGreaterThan(0);
    for (const { message } of changes) {
      expect(message).not.toContain(slash);
      expect(message).not.toContain(tilde);
    }
  }
);

Then(
  'the command succeeds and the output mentions a change, patch or description',
  ({ workspace }) => {
    expect(workspace.result.exitCode).toBe(0);
    expect(workspace.result.stdout).toMatch(/change|patch|description/i);
  }
);

Then(
  'Petstore has at least one change and no message says {string}',
  ({ workspace }, excluded: string) => {
    const changes = petstoreChanges(workspace.result.stdout);
    expect(changes.length).toBeGreaterThan(0);
    for (const { message } of changes)
      expect(message.toLowerCase()).not.toContain(excluded.toLowerCase());
  }
);

Then(
  'these responses each report a {word} {string} for {string}',
  (
    { workspace },
    severity: string,
    category: string,
    field: string,
    table: { hashes(): Record<string, string>[] }
  ) => {
    const { results } = JSON.parse(workspace.result.stdout);
    const responses = table.hashes();
    expect(responses).toHaveLength(3);
    expect(results).toMatchObject([{ contract: petstore.name }]);
    expect(results[0].changes).toHaveLength(responses.length);
    for (const { method, route, status } of responses) {
      const operation = '/paths/' + route.replaceAll('/', '~1') + '/' + method.toLowerCase();
      const items = route === '/pets' && method === 'GET' ? '/items' : '';
      const path =
        `${operation}/responses/${status}/content/schema${items}/properties/${field.split('.')[1]}/type`;
      expect(results[0].changes).toContainEqual(expect.objectContaining({ path, severity, category }));
    }
  }
);
