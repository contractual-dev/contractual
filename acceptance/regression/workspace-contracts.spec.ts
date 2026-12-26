import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectEmptyDirectory } from './contract-checks.js';
import path from 'node:path';
import { copyFixture, fileExists, writeFile } from '../support/helpers.js';
import {
  config,
  order,
  orderFile,
  petstore,
  register,
  saveRelease,
  versions,
} from '../steps/project-documents.js';

function secondSchema(dir: string, file: string) {
  register(dir, order);
  copyFixture(orderFile, path.join(dir, file));
}

function expectAddedContract(workspace: Workspace, name: string) {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout).toMatch(new RegExp('added.*' + name, 'i'));
}

function setupAdditionalSchema(workspace: Workspace, file: string) {
  secondSchema(workspace.dir, file);
}

Feature(base, 'acceptance/features/workspace-contracts.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Start tracking users alongside orders'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the project tracks order-schema and I have written a schema in schemas/user.json',
        () => {
          const file = 'schemas/user.json';

          secondSchema(workspace.dir, file);
        }
      );
      await When(
        'I run "contractual contract add --name user-schema --type json-schema --path schemas/user.json --initial-version 0.0.0 -y"',
        () =>
          workspace.run(
            'contractual contract add --name user-schema --type json-schema --path schemas/user.json --initial-version 0.0.0 -y'
          )
      );
      await Then('the command succeeds and announces that it added user-schema', () =>
        expectAddedContract(workspace, 'user-schema')
      );
      await And('contractual.yaml contains two contracts including user-schema', () => {
        const name = 'user-schema';

        const { contracts } = config(workspace.dir);
        expect(contracts).toHaveLength(2);
        expect(contracts.some((c) => c.name === name)).toBe(true);
      });
    }
  );

  test(
    ...Scenario('A new API joins a project that has already released orders'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the project tracks order-schema at 1.0.0 and schemas/new-api.json contains a JSON Schema',
        () => {
          const file = 'schemas/new-api.json';

          secondSchema(workspace.dir, file);
          saveRelease(workspace.dir, order.name);
        }
      );
      await When(
        'I run "contractual contract add --name new-api --type json-schema --path schemas/new-api.json --initial-version 0.5.0 -y"',
        () =>
          workspace.run(
            'contractual contract add --name new-api --type json-schema --path schemas/new-api.json --initial-version 0.5.0 -y'
          )
      );
      await Then('the command succeeds and writes .contractual/snapshots/new-api.json', () => {
        const file = '.contractual/snapshots/new-api.json';

        expect(workspace.result.exitCode).toBe(0);
        expect(fileExists(workspace.dir, file)).toBe(true);
      });
      await And(
        '.contractual/versions.json records new-api at 0.5.0 and keeps order-schema at 1.0.0',
        () => {
          const saved = versions(workspace.dir);
          expect(saved['new-api'].version).toBe('0.5.0');
          expect(saved['order-schema'].version).toBe('1.0.0');
        }
      );
    }
  );

  test(
    ...Scenario('A different file cannot claim the name already used by orders'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'the project tracks order-schema at schemas/order.json and I have a second schema at schemas/other.json',
        () => {
          secondSchema(workspace.dir, 'schemas/other.json');
        }
      );
      await When(
        'I run "contractual contract add --name order-schema --type json-schema --path schemas/other.json -y"',
        () =>
          workspace.run(
            'contractual contract add --name order-schema --type json-schema --path schemas/other.json -y'
          )
      );
      await Then('the command exits with code 1 and reports that the name is taken', () => {
        const code = 1;

        const { exitCode, stdout, stderr } = workspace.result;
        expect(exitCode).toBe(code);
        expect(stdout + stderr).toMatch(/contract exists|already defined|duplicate/i);
      });
    }
  );

  test(
    ...Scenario('Contractual catches the wrong format before registration'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'the project tracks order-schema and schemas/fake-api.json contains a JSON Schema',
        () => setupAdditionalSchema(workspace, 'schemas/fake-api.json')
      );
      await When(
        'I run "contractual contract add --name fake-api --type openapi --path schemas/fake-api.json -y"',
        () =>
          workspace.run(
            'contractual contract add --name fake-api --type openapi --path schemas/fake-api.json -y'
          )
      );
      await Then(
        'the command exits with code 1 and prints a type mismatch, validation or detection message',
        () => {
          const code = 1;

          expect(workspace.result.exitCode).toBe(code);
          expect(workspace.result.stdout).toMatch(/type mismatch|invalid|detected/i);
        }
      );
    }
  );

  test(
    ...Scenario('A maintainer chooses to trust the declared format'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'the project tracks order-schema and schemas/custom.json contains a JSON Schema',
        () => setupAdditionalSchema(workspace, 'schemas/custom.json')
      );
      await When(
        'I run "contractual contract add --name custom-api --type openapi --path schemas/custom.json --skip-validation -y"',
        () =>
          workspace.run(
            'contractual contract add --name custom-api --type openapi --path schemas/custom.json --skip-validation -y'
          )
      );
      await Then('the command succeeds and announces that it added custom-api', () =>
        expectAddedContract(workspace, 'custom-api')
      );
    }
  );

  test(...Scenario('Registration requires a project'), async ({ Given, When, Then, workspace }) => {
    await Given('I am in an empty directory', () => expectEmptyDirectory(workspace));
    await When(
      'I run "contractual contract add --name test --type json-schema --path test.json -y"',
      () =>
        workspace.run('contractual contract add --name test --type json-schema --path test.json -y')
    );
    await Then('the command exits with code 1 and mentions initialization', () => {
      const code = 1;

      const { exitCode, stdout, stderr } = workspace.result;
      expect(exitCode).toBe(code);
      expect(stdout + stderr).toMatch(/not initialized|init/i);
    });
  });

  test(
    ...Scenario('A developer checks what the repository already tracks'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the project tracks the Order JSON Schema as order-schema and an OpenAPI document as user-api',
        () => {
          register(workspace.dir, order, {
            ...petstore,
            name: 'user-api',
            path: 'specs/user.yaml',
          });
        }
      );
      await When('I run "contractual contract list"', () =>
        workspace.run('contractual contract list')
      );
      await Then('the command succeeds and lists "order-schema" and "user-api"', () => {
        const first = 'order-schema';
        const second = 'user-api';

        expect(workspace.result.exitCode).toBe(0);
        expect(workspace.result.stdout).toContain(first);
        expect(workspace.result.stdout).toContain(second);
      });
      await And('the list includes both "json-schema" and "openapi"', () => {
        const first = 'json-schema';
        const second = 'openapi';

        expect(workspace.result.stdout).toContain(first);
        expect(workspace.result.stdout).toContain(second);
      });
    }
  );

  test(
    ...Scenario('Look up orders without listing the rest of the catalog'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the project tracks the schemas order-schema and user-schema and the OpenAPI contract product-api',
        () => {
          register(
            workspace.dir,
            order,
            { ...order, name: 'user-schema', path: 'schemas/user.json' },
            { ...petstore, name: 'product-api', path: 'specs/product.yaml' }
          );
        }
      );
      await When('I run "contractual contract list order-schema"', () =>
        workspace.run('contractual contract list order-schema')
      );
      await Then('the command succeeds and lists "order-schema"', () => {
        const name = 'order-schema';

        expect(workspace.result.exitCode).toBe(0);
        expect(workspace.result.stdout).toContain(name);
      });
      await And('neither "user-schema" nor "product-api" appears', () => {
        const first = 'user-schema';
        const second = 'product-api';

        expect(workspace.result.stdout).not.toContain(first);
        expect(workspace.result.stdout).not.toContain(second);
      });
    }
  );

  test(
    ...Scenario('A script reads the name and format from the catalog'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the only registered contract is the Order JSON Schema named order-schema',
        () => {
          register(workspace.dir, order);
        }
      );
      await When('I run "contractual contract list --json"', () =>
        workspace.run('contractual contract list --json')
      );
      await Then('the command succeeds and prints a JSON array', () => {
        expect(workspace.result.exitCode).toBe(0);
        expect(Array.isArray(JSON.parse(workspace.result.stdout))).toBe(true);
      });
      await And('its first entry has name "order-schema" and type "json-schema"', () => {
        const name = 'order-schema';
        const type = 'json-schema';

        expect(JSON.parse(workspace.result.stdout)[0]).toMatchObject({ name, type });
      });
    }
  );

  test(
    ...Scenario('An empty catalog in contractual.yaml needs correcting'),
    async ({ Given, When, Then, workspace }) => {
      await Given('contractual.yaml declares "contracts: []"', () => {
        const declaration = 'contracts: []';

        writeFile(workspace.dir, 'contractual.yaml', declaration + '\n');
      });
      await When('I run "contractual contract list"', () =>
        workspace.run('contractual contract list')
      );
      await Then(
        'the exit code is positive and the output mentions contracts, invalid input or the minimum list size',
        () => {
          const { exitCode, stdout, stderr } = workspace.result;
          expect(exitCode).toBeGreaterThan(0);
          expect(stdout + stderr).toMatch(/must NOT have fewer than 1 items|invalid|contracts/i);
        }
      );
    }
  );
});
