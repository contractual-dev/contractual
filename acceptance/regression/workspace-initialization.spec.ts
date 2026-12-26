import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectSuccess, expectSuccessfulOutput } from './contract-checks.js';
import path from 'node:path';
import { readdirSync } from 'node:fs';
import { stringify } from 'yaml';
import { copyFixture, fileExists, writeFile } from '../support/helpers.js';
import {
  config,
  order,
  orderFile,
  petstoreFile,
  saveRelease,
  versions,
} from '../steps/project-documents.js';

function copyPetstore(workspace: Workspace, file: string) {
  copyFixture(petstoreFile, path.join(workspace.dir, file));
}

function copyOrder(workspace: Workspace, file: string) {
  copyFixture(orderFile, path.join(workspace.dir, file));
}

function copyRootOrder(workspace: Workspace, file: string) {
  copyFixture(orderFile, path.join(workspace.dir, file));
}

function expectFirstVersion(workspace: Workspace, version: string) {
  expect(workspace.result.exitCode).toBe(0);
  const saved = versions(workspace.dir);
  workspace.state.initialContract = Object.keys(saved)[0];
  expect(saved[workspace.state.initialContract].version).toBe(version);
}

function expectAlreadyInitialized(workspace: Workspace) {
  const { exitCode, stdout } = workspace.result;
  expect(exitCode).toBe(0);
  expect(stdout).toMatch(/already initialized|all contracts have snapshots/i);
}

Feature(
  base,
  'acceptance/features/workspace-initialization.feature',
  ({ test, Scenario, Examples }) => {
    test(
      ...Scenario('A team sets up Contractual around its existing Petstore API'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('the Petstore definition is in specs/api.openapi.yaml', () =>
          copyPetstore(workspace, 'specs/api.openapi.yaml')
        );
        await When('I run "contractual init"', () => workspace.run('contractual init'));
        await Then(
          'contractual.yaml lists one OpenAPI contract whose path includes "api.openapi.yaml"',
          () => {
            const file = 'api.openapi.yaml';

            expect(workspace.result.exitCode).toBe(0);
            expect(fileExists(workspace.dir, 'contractual.yaml')).toBe(true);
            const { contracts } = config(workspace.dir);
            expect(contracts).toHaveLength(1);
            expect(contracts[0].type).toBe('openapi');
            expect(contracts[0].path).toContain(file);
          }
        );
        await And('.contractual contains versions.json, changesets and snapshots', () => {
          for (const file of ['versions.json', 'changesets', 'snapshots'])
            expect(fileExists(workspace.dir, '.contractual/' + file)).toBe(true);
        });
        await And('the first entry in versions.json starts at 0.0.0', () => {
          const version = '0.0.0';

          const saved = versions(workspace.dir);
          const name = Object.keys(saved)[0];
          expect(name).toBeDefined();
          expect(saved[name].version).toBe(version);
        });
        await And('the terminal reports discovery or initialization', () => {
          expect(workspace.result.stdout).toMatch(/found|detected|initialized/i);
        });
      }
    );

    test(
      ...Scenario('A schema file is enough to start tracking orders'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the Order schema is in schemas/order.schema.json', () =>
          copyOrder(workspace, 'schemas/order.schema.json')
        );
        await When('I run "contractual init"', () => workspace.run('contractual init'));
        await Then('contractual.yaml lists a single contract of type "json-schema"', () => {
          const type = 'json-schema';

          expect(workspace.result.exitCode).toBe(0);
          const { contracts } = config(workspace.dir);
          expect(contracts).toHaveLength(1);
          expect(contracts[0].type).toBe(type);
        });
      }
    );

    test(
      ...Scenario('An API definition and a message schema share a repository'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('the Petstore definition is in specs/api.openapi.yaml', () =>
          copyPetstore(workspace, 'specs/api.openapi.yaml')
        );
        await And('the Order schema is in schemas/order.schema.json', () =>
          copyOrder(workspace, 'schemas/order.schema.json')
        );
        await When('I run "contractual init"', () => workspace.run('contractual init'));
        await Then(
          'contractual.yaml lists exactly two contracts, one "openapi" and one "json-schema"',
          () => {
            const a = 'openapi';
            const b = 'json-schema';

            expect(workspace.result.exitCode).toBe(0);
            const { contracts } = config(workspace.dir);
            expect(contracts).toHaveLength(2);
            expect(contracts.map((c) => c.type).sort()).toEqual([a, b].sort());
          }
        );
      }
    );

    test(
      ...Scenario(
        'The service directory supplies the name when every API file is called openapi.yaml'
      ),
      async ({ Given, When, Then, workspace }) => {
        await Given('the Petstore definition is in orders/openapi.yaml', () =>
          copyPetstore(workspace, 'orders/openapi.yaml')
        );
        await When('I run "contractual init"', () => workspace.run('contractual init'));
        await Then('the only contract in contractual.yaml is named "orders"', () => {
          const name = 'orders';

          expect(workspace.result.exitCode).toBe(0);
          const { contracts } = config(workspace.dir);
          expect(contracts).toHaveLength(1);
          expect(contracts[0].name).toBe(name);
        });
      }
    );

    test(
      ...Scenario('Setup can run before the team writes its first contract'),
      async ({ Given, When, Then, workspace }) => {
        await Given('a new repository with no documents', () => {
          expect(readdirSync(workspace.dir)).toEqual([]);
        });
        await When('I run "contractual init"', () => workspace.run('contractual init'));
        await Then(
          'setup succeeds with an empty contracts list if contractual.yaml was written',
          () => {
            expect(workspace.result.exitCode).toBe(0);
            if (fileExists(workspace.dir, 'contractual.yaml'))
              expect(config(workspace.dir).contracts).toHaveLength(0);
          }
        );
      }
    );

    for (const example of Examples('Setup announces and saves version <version> for orders')) {
      test(...example, async ({ Given, When, Then, And, row, workspace }) => {
        await Given('the Order schema is in order.schema.json at the repository root', () =>
          copyRootOrder(workspace, 'order.schema.json')
        );
        await When(`I run "contractual ${row.command}"`, () =>
          workspace.run(`contractual ${row.command}`)
        );
        await Then(`the command succeeds and prints "v${row.version}"`, () =>
          expectSuccessfulOutput(workspace, `v${row.version}`)
        );
        await And(`the first entry in .contractual/versions.json records ${row.version}`, () =>
          expectFirstVersion(workspace, row.version)
        );
      });
    }

    test(
      ...Scenario('Future comparisons can locate the first copy by contract name'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the Order schema is in order.schema.json at the repository root', () =>
          copyRootOrder(workspace, 'order.schema.json')
        );
        await When('I run "contractual init --initial-version 2.0.0 -y"', () =>
          workspace.run('contractual init --initial-version 2.0.0 -y')
        );
        await Then(
          '.contractual/snapshots contains a .json or .yaml file named for the first contract in contractual.yaml',
          () => {
            expect(workspace.result.exitCode).toBe(0);
            expect(fileExists(workspace.dir, '.contractual/snapshots')).toBe(true);
            const name = config(workspace.dir).contracts[0].name;
            expect(
              ['.json', '.yaml'].some((ext) =>
                fileExists(workspace.dir, '.contractual/snapshots/' + name + ext)
              )
            ).toBe(true);
          }
        );
      }
    );

    for (const example of Examples('The team chooses <mode> versioning for its contracts')) {
      test(...example, async ({ Given, When, Then, And, row, workspace }) => {
        await Given('the Order schema is in order.schema.json at the repository root', () =>
          copyRootOrder(workspace, 'order.schema.json')
        );
        await When(`I run "contractual init --versioning ${row.mode} -y"`, () =>
          workspace.run(`contractual init --versioning ${row.mode} -y`)
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(`versioning.mode in contractual.yaml ${row.setting}`, () => {
          switch (row.setting) {
            case 'is absent':
              expect(config(workspace.dir).versioning?.mode).toBeUndefined();

              break;
            case 'is "fixed"': {
              const mode = 'fixed';

              expect(config(workspace.dir).versioning?.mode).toBe(mode);

              break;
            }
            default:
              throw new Error('Unknown setting: ' + row.setting);
          }
        });
      });
    }

    test(
      ...Scenario('Correct the starting version after setting up orders'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the Order schema is in order.schema.json at the repository root', () =>
          copyRootOrder(workspace, 'order.schema.json')
        );
        await When('I run "contractual init --initial-version 1.0.0 -y"', () =>
          workspace.run('contractual init --initial-version 1.0.0 -y')
        );
        await Then('the first entry in .contractual/versions.json records 1.0.0', () =>
          expectFirstVersion(workspace, '1.0.0')
        );
        await When('I run "contractual init --initial-version 2.0.0 --force -y"', () =>
          workspace.run('contractual init --initial-version 2.0.0 --force -y')
        );
        await Then('the command succeeds and the same contract now records 2.0.0', () => {
          const version = '2.0.0';

          expect(workspace.result.exitCode).toBe(0);
          expect(versions(workspace.dir)[workspace.state.initialContract!].version).toBe(version);
        });
      }
    );

    test(
      ...Scenario('A teammate repeats setup in a working Petstore project'),
      async ({ Given, When, Then, workspace }) => {
        await Given('I have run "contractual init" with Petstore in specs/api.openapi.yaml', () => {
          const command = 'contractual init';
          const file = 'specs/api.openapi.yaml';

          copyFixture(petstoreFile, path.join(workspace.dir, file));
          workspace.run(command, { expectFail: false });
        });
        await When('I run "contractual init" again', () => {
          const command = 'contractual init';

          workspace.run(command);
        });
        await Then(
          'the command succeeds and says the project is already initialized or all contracts have snapshots',
          () => expectAlreadyInitialized(workspace)
        );
      }
    );

    test(
      ...Scenario('A manually written configuration still needs its first versions'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given(
          'contractual.yaml points order-schema and user-schema at existing schemas/order.json and schemas/user.json',
          () => {
            const contracts = [order, { ...order, name: 'user-schema', path: 'schemas/user.json' }];
            writeFile(workspace.dir, 'contractual.yaml', stringify({ contracts }));
            for (const contract of contracts)
              copyFixture(orderFile, path.join(workspace.dir, contract.path));
          }
        );
        await And('.contractual/versions.json is an empty object', () => {
          writeFile(workspace.dir, '.contractual/versions.json', '{}');
        });
        await When('I run "contractual init -y"', () => workspace.run('contractual init -y'));
        await Then('the command succeeds and reports missing versions or initialization', () => {
          expect(workspace.result.exitCode).toBe(0);
          expect(workspace.result.stdout).toMatch(/without version|uninitialized|initialized/i);
        });
      }
    );

    test(
      ...Scenario('A checkout already includes the saved Order schema'),
      async ({ Given, When, Then, workspace }) => {
        await Given(
          'order-schema at schemas/order.json has version 1.0.0 and a matching snapshot',
          () => {
            writeFile(workspace.dir, 'contractual.yaml', stringify({ contracts: [order] }));
            copyFixture(orderFile, path.join(workspace.dir, order.path));
            copyFixture(
              orderFile,
              path.join(workspace.dir, '.contractual/snapshots/order-schema.json')
            );
            saveRelease(workspace.dir, order.name);
          }
        );
        await When('I run "contractual init -y"', () => workspace.run('contractual init -y'));
        await Then(
          'the command succeeds and says the project is already initialized or all contracts have snapshots',
          () => expectAlreadyInitialized(workspace)
        );
      }
    );
  }
);
