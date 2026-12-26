import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import path from 'node:path';
import { copyFixture } from '../support/helpers.js';
import { ConfigError, resolveContractPaths } from '../../test-harness/adapters/config.js';
import { type BridgeState } from '../steps/bridge-state.js';

function order(dir: string, file: string) {
  return resolveContractPaths(
    { contracts: [{ name: 'order', type: 'json-schema', path: file }] },
    dir
  );
}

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

function resolveGlob(workspace: Workspace, bridge: BridgeState) {
  bridge.resolutionError = resolvePattern(workspace.dir, bridge.pattern!);
}

function expectValidPath(bridge: BridgeState) {
  expect(bridge.resolutionError).toBeNull();
}

Feature(base, 'acceptance/features/configuration-paths.feature', ({ test, Scenario, Examples }) => {
  for (const example of Examples('Locate the order document using <selector>')) {
    test(...example, async ({ Given, When, Then, And, row, workspace, bridge }) => {
      await Given('the only document in the schemas directory is order.json', () => {
        copyFixture('json-schema/order-base.json', path.join(workspace.dir, 'schemas/order.json'));
      });
      await When(`I resolve "${row.path}" for the order JSON Schema`, () => {
        const pattern = row.path;

        bridge.resolved = order(workspace.dir, pattern);
      });
      await Then('the search returns exactly one contract', () => {
        expect(bridge.resolved).toHaveLength(1);
      });
      await And('its absolute path is the repository root joined with "schemas/order.json"', () => {
        const file = 'schemas/order.json';

        expect(bridge.resolved![0].absolutePath).toBe(path.join(workspace.dir, file));
      });
    });
  }

  test(
    ...Scenario('An exact path keeps even deeply nested braces in the filename'),
    async ({ Given, When, Then, workspace, bridge }) => {
      await Given(
        'the order schema is in "schemas" with 40 pairs of braces around "order" before the .json extension',
        () => {
          bridge.file = 'schemas/' + '{'.repeat(40) + 'order' + '}'.repeat(40) + '.json';
          copyFixture('json-schema/order-base.json', path.join(workspace.dir, bridge.file));
        }
      );
      await When('I look it up by its literal relative path', () => {
        bridge.resolved = order(workspace.dir, bridge.file!);
      });
      await Then(
        'the first resolved path is the absolute path of that file with all 80 braces intact',
        () => {
          expect(bridge.resolved![0].absolutePath).toBe(path.join(workspace.dir, bridge.file!));
        }
      );
    }
  );

  test(
    ...Scenario('One extra wildcard takes the resolved path over the length limit'),
    async ({ Given, When, Then, And, workspace, bridge }) => {
      await Given(
        'the OpenAPI path consists of enough x characters and a final "*" to reach 1024 characters including the repository root and separator',
        () => {
          bridge.pattern =
            'x'.repeat(1024 - path.resolve(workspace.dir).length - path.sep.length - 1) + '*';
        }
      );
      await When('I resolve that glob', () => resolveGlob(workspace, bridge));
      await Then('the resolver accepts the path', () => expectValidPath(bridge));
      await When('I resolve it with another "*" at the end', () => {
        const longer = bridge.pattern + '*';
        bridge.resolutionError = resolvePattern(workspace.dir, longer);
        bridge.diagnosticError = resolvePattern(workspace.dir, longer);
      });
      await Then('the resolver raises a configuration error', () => {
        expect(bridge.resolutionError).toBeInstanceOf(ConfigError);
      });
      await And('the diagnostic contains "1024 characters"', () => {
        expect((bridge.diagnosticError as Error).message).toContain('1024 characters');
      });
    }
  );

  test(
    ...Scenario('The maximum nesting depth itself is allowed'),
    async ({ Given, When, Then, bridge, workspace }) => {
      await Given(
        'the OpenAPI path wraps x in 32 nested pairs of braces followed by a wildcard',
        () => {
          bridge.pattern = '{'.repeat(32) + 'x' + '}'.repeat(32) + '*';
        }
      );
      await When('I resolve that glob', () => resolveGlob(workspace, bridge));
      await Then('the resolver accepts the path', () => expectValidPath(bridge));
    }
  );

  for (const example of Examples('<notation> keeps braces literal inside a glob')) {
    test(...example, async ({ Given, When, Then, row, bridge, workspace }) => {
      await Given(`the OpenAPI path starts with ${row.prefix} and ends in "*"`, () => {
        switch (row.prefix) {
          case '40 copies of \\{, then x, then 40 copies of \\}':
            bridge.pattern = '\\{'.repeat(40) + 'x' + '\\}'.repeat(40) + '*';

            break;
          case 'x surrounded by 40 pairs of braces, all inside double quotes':
            bridge.pattern = '"' + '{'.repeat(40) + 'x' + '}'.repeat(40) + '"*';

            break;
          case '40 opening braces inside square brackets':
            bridge.pattern = '[' + '{'.repeat(40) + ']*';

            break;
          default:
            throw new Error('Unknown prefix: ' + row.prefix);
        }
      });
      await When('I resolve that glob', () => resolveGlob(workspace, bridge));
      await Then('the resolver accepts the path', () => expectValidPath(bridge));
    });
  }
});
