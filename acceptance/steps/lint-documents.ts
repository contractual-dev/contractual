import { Given, Then, expect } from '../support/bdd.js';
import { setupRepoWithConfig, writeFile } from '../support/helpers.js';
import { order, petstore, register } from './project-documents.js';

const api = { ...petstore, name: 'api', path: 'specs/api.yaml' };

Given(
  'the project tracks the Petstore API as petstore at specs\\/petstore.yaml',
  ({ workspace }) => {
    register(workspace.dir, petstore);
  }
);

Given(
  'the project tracks the Order JSON Schema as order-schema at schemas\\/order.json',
  ({ workspace }) => {
    register(workspace.dir, order);
  }
);

Given(
  'order-schema at schemas\\/order.json has "lint: false" in contractual.yaml',
  ({ workspace }) => {
    register(workspace.dir, { ...order, lint: false });
  }
);

Given('the project tracks Petstore as api and the Order schema as schema', ({ workspace }) => {
  register(workspace.dir, api, { ...order, name: 'schema' });
});

Given('the only registered contract is the Petstore API named api', ({ workspace }) => {
  register(workspace.dir, api);
});

Given('the project has its .contractual directory but an empty contracts list', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, []);
});

Given(
  'bad-schema at schemas\\/bad.json declares type "objekt" and gives its id property the numeric type value 123',
  ({ workspace }) => {
    setupRepoWithConfig(workspace.dir, [
      { name: 'bad-schema', type: 'json-schema', path: 'schemas/bad.json' },
    ]);
    writeFile(
      workspace.dir,
      'schemas/bad.json',
      JSON.stringify({ type: 'objekt', properties: { id: { type: 123 } } })
    );
  }
);

Then('the JSON report has one result containing at least one error', ({ workspace }) => {
  const { results } = JSON.parse(workspace.result.stdout);
  expect(results).toHaveLength(1);
  expect(results[0].errors.length).toBeGreaterThan(0);
});

Then(
  'the command succeeds and prints JSON with a {string} array',
  ({ workspace }, field: string) => {
    expect(workspace.result.exitCode).toBe(0);
    const report = JSON.parse(workspace.result.stdout);
    expect(report).toHaveProperty(field);
    expect(Array.isArray(report[field])).toBe(true);
  }
);

Then('the command succeeds and the JSON report has no results', ({ workspace }) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(JSON.parse(workspace.result.stdout).results).toHaveLength(0);
});

Then('the only JSON result names {string} as its contract', ({ workspace }, name: string) => {
  const { results } = JSON.parse(workspace.result.stdout);
  expect(results).toHaveLength(1);
  expect(results[0].contract).toBe(name);
});

Then(
  'the command exits with code {int} and reports {string}',
  ({ workspace }, code: number, message: string) => {
    const { exitCode, stdout, stderr } = workspace.result;
    expect(exitCode).toBe(code);
    expect((stdout + stderr).toLowerCase()).toContain(message.toLowerCase());
  }
);

Then(
  'the command exits with code {int} and mentions contracts, validation or invalid input',
  ({ workspace }, code: number) => {
    const { exitCode, stdout, stderr } = workspace.result;
    expect(exitCode).toBe(code);
    expect(stdout + stderr).toMatch(/contracts|validation|invalid/i);
  }
);

Then('the command exits with code {int} and reports an error', ({ workspace }, code: number) => {
  const { exitCode, stdout, stderr } = workspace.result;
  expect(exitCode).toBe(code);
  expect(stdout + stderr).toMatch(/error/i);
});
