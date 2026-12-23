import path from 'node:path';
import { Given, When, Then, expect } from '../support/bdd.js';
import { copyFixture } from '../support/helpers.js';
import { ConfigError, resolveContractPaths } from '../../test-harness/adapters/config.js';

Given('the only document in the schemas directory is order.json', ({ workspace }) => {
  copyFixture('json-schema/order-base.json', path.join(workspace.dir, 'schemas/order.json'));
});

function order(dir: string, file: string) {
  return resolveContractPaths(
    { contracts: [{ name: 'order', type: 'json-schema', path: file }] },
    dir
  );
}

When('I resolve {string} for the order JSON Schema', ({ workspace, bridge }, pattern: string) => {
  bridge.resolved = order(workspace.dir, pattern);
});

Then('the search returns exactly one contract', ({ bridge }) => {
  expect(bridge.resolved).toHaveLength(1);
});

Then(
  'its absolute path is the repository root joined with {string}',
  ({ workspace, bridge }, file: string) => {
    expect(bridge.resolved![0].absolutePath).toBe(path.join(workspace.dir, file));
  }
);

Given(
  'the order schema is in "schemas" with 40 pairs of braces around "order" before the .json extension',
  ({ workspace, bridge }) => {
    bridge.file = 'schemas/' + '{'.repeat(40) + 'order' + '}'.repeat(40) + '.json';
    copyFixture('json-schema/order-base.json', path.join(workspace.dir, bridge.file));
  }
);

When('I look it up by its literal relative path', ({ workspace, bridge }) => {
  bridge.resolved = order(workspace.dir, bridge.file!);
});

Then(
  'the first resolved path is the absolute path of that file with all 80 braces intact',
  ({ workspace, bridge }) => {
    expect(bridge.resolved![0].absolutePath).toBe(path.join(workspace.dir, bridge.file!));
  }
);

Given(
  'the OpenAPI path consists of enough x characters and a final "*" to reach 1024 characters including the repository root and separator',
  ({ workspace, bridge }) => {
    bridge.pattern =
      'x'.repeat(1024 - path.resolve(workspace.dir).length - path.sep.length - 1) + '*';
  }
);

Given(
  'the OpenAPI path wraps x in 32 nested pairs of braces followed by a wildcard',
  ({ bridge }) => {
    bridge.pattern = '{'.repeat(32) + 'x' + '}'.repeat(32) + '*';
  }
);

Given(
  /^the OpenAPI path starts with 40 copies of \\\{, then x, then 40 copies of \\\} and ends in "\*"$/,
  ({ bridge }) => {
    bridge.pattern = '\\{'.repeat(40) + 'x' + '\\}'.repeat(40) + '*';
  }
);

Given(
  'the OpenAPI path starts with x surrounded by 40 pairs of braces, all inside double quotes and ends in "*"',
  ({ bridge }) => {
    bridge.pattern = '"' + '{'.repeat(40) + 'x' + '}'.repeat(40) + '"*';
  }
);

Given(
  'the OpenAPI path starts with 40 opening braces inside square brackets and ends in "*"',
  ({ bridge }) => {
    bridge.pattern = '[' + '{'.repeat(40) + ']*';
  }
);

function resolvePattern(dir: string, pattern: string) {
  const warn = console.warn;
  try {
    console.warn = () => {};
    resolveContractPaths({ contracts: [{ name: 'api', type: 'openapi', path: pattern }] }, dir);
  } catch (error) {
    return error;
  } finally {
    console.warn = warn;
  }
  return null;
}

When('I resolve that glob', ({ workspace, bridge }) => {
  bridge.resolutionError = resolvePattern(workspace.dir, bridge.pattern!);
});

Then('the resolver accepts the path', ({ bridge }) => {
  expect(bridge.resolutionError).toBeNull();
});

When('I resolve it with another "*" at the end', ({ workspace, bridge }) => {
  const longer = bridge.pattern + '*';
  bridge.resolutionError = resolvePattern(workspace.dir, longer);
  bridge.diagnosticError = resolvePattern(workspace.dir, longer);
});

Then('the resolver raises a configuration error', ({ bridge }) => {
  expect(bridge.resolutionError).toBeInstanceOf(ConfigError);
});

Then('the diagnostic contains "1024 characters"', ({ bridge }) => {
  expect((bridge.diagnosticError as Error).message).toContain('1024 characters');
});
