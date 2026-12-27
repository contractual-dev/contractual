import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectSuccess, expectVersion } from './contract-checks.js';
import {
  fileExists,
  readFile,
  readJSON,
  readYAML,
  setupRepoWithConfig,
  writeFile,
} from '../support/helpers.js';
import { type Contract, fixture, propose, record, schema, versions } from '../support/review.js';
import {
  config,
  orderFile,
  petstore,
  petstoreFile,
  compareWithRelease,
} from '../steps/project-documents.js';

const api = { name: 'api', type: 'openapi', path: 'specs/api.yaml' };

function yaml(version: string, title = 'API') {
  return 'openapi: 3.0.3\ninfo:\n  title: ' + title + '\n  version: ' + version + '\npaths: {}\n';
}

function copies(dir: string, contract: Contract, contents: string) {
  writeFile(dir, contract.path, contents);
  const ext = contract.path.endsWith('.json') ? '.json' : '.yaml';
  writeFile(dir, '.contractual/snapshots/' + contract.name + ext, contents);
}

function openapi(dir: string, version: string, syncVersion?: boolean) {
  const contract = { ...api, syncVersion };
  setupRepoWithConfig(dir, [contract]);
  copies(dir, contract, yaml(version));
  record(dir, { api: version });
}

function info(dir: string, file: string) {
  const reader = file.endsWith('.json') ? readJSON : readYAML;
  return (reader(dir, file) as { info: { version: string } }).info;
}

function saveOrder(workspace: Workspace) {
  fixture(workspace.dir, orderFile, 'schemas/order.json');
  fixture(workspace.dir, orderFile, '.contractual/snapshots/order.json');
  workspace.review.originalOrder = readFile(workspace.dir, 'schemas/order.json');
}

const synced = { ...api, name: 'synced-api', path: 'specs/synced.yaml' };

const unsynced = { ...api, name: 'unsynced-api', path: 'specs/unsynced.yaml' };

function expectInfoVersion(workspace: Workspace, version: string) {
  expect(info(workspace.dir, api.path).version).toBe(version);
}

function queueRelease({ dir }: Workspace, bump: string, current: string) {
  const [contract] = config(dir).contracts;
  record(dir, { [contract.name]: current });
  if (contract.name === 'petstore') {
    const sync = contract.syncVersion !== false;
    propose(
      dir,
      sync ? 'bump-petstore.md' : 'bump.md',
      { petstore: bump },
      sync ? '\n## petstore\n- Added new endpoint' : '\n## petstore\n- Added endpoint'
    );
  } else {
    const descriptions: Record<string, string> = {
      major: 'Initial release',
      minor: 'Initial feature',
      patch: 'Fix',
    };
    propose(
      dir,
      current === '0.0.0' ? 'initial.md' : 'bump.md',
      { api: bump },
      '\n## api\n- ' + descriptions[bump]
    );
  }
}

function expectSyncedSnapshot({ dir }: Workspace, version: string) {
  const [contract] = config(dir).contracts;
  const extension = contract.path.endsWith('.json') ? '.json' : '.yaml';
  expect(info(dir, contract.path).version).toBe(version);
  expect(info(dir, '.contractual/snapshots/' + contract.name + extension).version).toBe(version);
}

function expectUnchangedOrder(workspace: Workspace) {
  expect(readFile(workspace.dir, 'schemas/order.json')).toBe(workspace.review.originalOrder);
}

function queueMinor(workspace: Workspace) {
  propose(workspace.dir, 'bump.md', { api: 'minor' }, '\n## api\n- Feature');
}

Feature(
  base,
  'acceptance/features/review-document-versions.feature',
  ({ test, Rule, Scenario, Examples }) => {
    Rule('Set the first version when a contract joins the project', () => {
      test(
        ...Scenario('Register a draft API at its agreed starting version'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given('the project has no contracts or recorded versions', () => {
            const { dir } = workspace;

            writeFile(dir, 'contractual.yaml', 'contracts: []\n');
            writeFile(dir, '.contractual/versions.json', '{}');
          });
          await And('specs/api.yaml is an OpenAPI document declaring 0.0.0', () => {
            writeFile(workspace.dir, api.path, yaml('0.0.0'));
          });
          await When(
            'I add it as my-api with initial version 1.0.0, automatic confirmation and validation skipped',
            () => {
              workspace.run(
                'contract add --name my-api --type openapi --path specs/api.yaml --initial-version 1.0.0 --yes --skip-validation'
              );
            }
          );
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('specs/api.yaml declares info.version 1.0.0', () => {
            expect(info(workspace.dir, api.path).version).toBe('1.0.0');
          });
          await And('the new snapshot my-api.yaml also declares info.version 1.0.0', () => {
            const snapshot = '.contractual/snapshots/my-api.yaml';
            expect(fileExists(workspace.dir, snapshot)).toBe(true);
            expect(info(workspace.dir, snapshot).version).toBe('1.0.0');
          });
        }
      );

      test(
        ...Scenario('Apply a first major release when no version has been recorded'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given(
            'the OpenAPI document for api and its YAML snapshot both declare 0.0.0',
            () => {
              setupRepoWithConfig(workspace.dir, [api]);
              copies(workspace.dir, api, yaml('0.0.0', 'New API'));
            }
          );
          await And('api has no recorded version and a major release is pending', () => {
            propose(workspace.dir, 'initial.md', { api: 'major' }, '\n## api\n- Initial release');
          });
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the document declares info.version 1.0.0', () =>
            expectInfoVersion(workspace, '1.0.0')
          );
          await And('the recorded version of api is 1.0.0', () =>
            expectVersion(workspace, 'api', '1.0.0')
          );
        }
      );

      for (const example of Examples('Supply a missing version when the <format> document <gap>')) {
        test(...example, async ({ Given, And, When, Then, row, workspace }) => {
          await Given(`the OpenAPI ${row.format} document ${row.gap}`, () => {
            const format = row.format;
            const gap = row.gap;

            const json = format === 'JSON';
            const contract = { ...api, path: json ? 'specs/api.json' : api.path };
            setupRepoWithConfig(workspace.dir, [contract]);
            const contents = json
              ? JSON.stringify({ openapi: '3.0.3', info: { title: 'Test' }, paths: {} }, null, 2) +
                '\n'
              : gap === 'has no info section'
                ? 'openapi: 3.0.3\npaths: {}\n'
                : 'openapi: 3.0.3\ninfo:\n  title: No Version API\npaths: {}\n';
            copies(workspace.dir, contract, contents);
          });
          await And(
            `a ${row.change} release is pending from the recorded version ${row.current}`,
            () => queueRelease(workspace, row.change, row.current)
          );
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And(`the document has an info section with version ${row.next}`, () => {
            const { dir } = workspace;
            const version = row.next;

            const section = info(dir, config(dir).contracts[0].path);
            expect(section).toBeDefined();
            expect(section.version).toBe(version);
          });
        });
      }
    });

    Rule('Reflect the chosen release in the OpenAPI document', () => {
      for (const example of Examples('Apply a <change> increase to <current>')) {
        test(...example, async ({ Given, When, Then, And, row, workspace }) => {
          await Given(
            `the OpenAPI YAML document is at ${row.current} with a ${row.change} release pending`,
            () => {
              const current = row.current;
              const change = row.change;

              openapi(workspace.dir, current);
              const proposals: Record<string, [string, string]> = {
                patch: ['fix.md', 'Bug fix'],
                minor: ['feature.md', 'New feature'],
                major: ['breaking.md', 'Breaking change'],
              };
              const [file, note] = proposals[change];
              propose(workspace.dir, file, { api: change }, '\n## api\n- ' + note);
            }
          );
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And(`the document declares info.version ${row.next}`, () =>
            expectInfoVersion(workspace, row.next)
          );
        });
      }

      test(
        ...Scenario('Three pending changes lead to the highest requested version'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given('the OpenAPI YAML document is at 1.0.0', () =>
            openapi(workspace.dir, '1.0.0')
          );
          await And(
            'separate changesets request a patch, a minor release and a major release',
            () => {
              propose(workspace.dir, 'fix.md', { api: 'patch' }, '\n## api\n- Fix');
              propose(workspace.dir, 'feature.md', { api: 'minor' }, '\n## api\n- Feature');
              propose(workspace.dir, 'breaking.md', { api: 'major' }, '\n## api\n- Breaking');
            }
          );
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the document declares info.version 2.0.0', () =>
            expectInfoVersion(workspace, '2.0.0')
          );
        }
      );

      test(
        ...Scenario('A prerelease carries the same beta identifier everywhere'),
        async ({ Given, When, Then, And, workspace }) => {
          await Given('the OpenAPI YAML document for api is recorded at 1.0.0', () =>
            openapi(workspace.dir, '1.0.0')
          );
          await When('I run "contractual pre enter beta"', () =>
            workspace.run('contractual pre enter beta')
          );
          await Then('the command succeeds', () => expectSuccess(workspace));
          await When('I request a minor release for api', () => {
            propose(workspace.dir, 'feature.md', { api: 'minor' }, '\n## api\n- Beta feature');
          });
          await And('I run "contractual version --yes"', () =>
            workspace.run('contractual version --yes')
          );
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And("the document's info.version begins with 1.1.0-beta", () => {
            expect(info(workspace.dir, api.path).version).toMatch(/^1\.1\.0-beta/);
          });
          await And('the recorded version of api matches that entire value', () => {
            expect(versions(workspace.dir).api.version).toBe(info(workspace.dir, api.path).version);
          });
        }
      );

      test(
        ...Scenario("Preserve the author's comments around a YAML version"),
        async ({ Given, And, When, Then, workspace }) => {
          await Given(
            'the OpenAPI YAML includes the comments "# My API spec" and "# Current version"',
            () => {
              const { dir } = workspace;
              const title = '# My API spec';
              const note = '# Current version';

              setupRepoWithConfig(dir, [api]);
              writeFile(
                dir,
                api.path,
                title +
                  '\nopenapi: 3.0.3\ninfo:\n  title: My API\n  ' +
                  note +
                  '\n  version: 1.0.0\npaths: {}\n'
              );
              fixture(dir, petstoreFile, '.contractual/snapshots/api.yaml');
            }
          );
          await And('a patch is pending for version 1.0.0', () => {
            record(workspace.dir, { api: '1.0.0' });
            propose(workspace.dir, 'bump.md', { api: 'patch' }, '\n## api\n- Fixed bug');
          });
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the YAML reads "version: 1.0.1"', () => {
            const line = 'version: 1.0.1';
            return expect(readFile(workspace.dir, api.path)).toContain(line);
          });
          await And('both original comments are still in the file', () => {
            const content = readFile(workspace.dir, api.path);
            expect(content).toContain('# My API spec');
            expect(content).toContain('# Current version');
          });
        }
      );
    });

    Rule('Save the version in the right place for each format', () => {
      test(
        ...Scenario('The release record determines the next version of Petstore'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given("Petstore's OpenAPI YAML and snapshot declare 1.0.27", () => {
            compareWithRelease(workspace.dir, petstore, petstoreFile, petstoreFile);
          });
          await And('a minor release is pending from the recorded version 1.0.0', () =>
            queueRelease(workspace, 'minor', '1.0.0')
          );
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the document and its snapshot both declare info.version 1.1.0', () =>
            expectSyncedSnapshot(workspace, '1.1.0')
          );
        }
      );

      test(
        ...Scenario('A major OpenAPI release updates both JSON copies'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given('the OpenAPI JSON document and snapshot match at 2.0.0', () => {
            const { dir } = workspace;

            const contract = { ...api, path: 'specs/api.json' };
            setupRepoWithConfig(dir, [contract]);
            copies(
              dir,
              contract,
              JSON.stringify(
                { openapi: '3.0.3', info: { title: 'My API', version: '2.0.0' }, paths: {} },
                null,
                2
              ) + '\n'
            );
            record(dir, { api: '2.0.0' });
          });
          await And('a major release is pending', () =>
            propose(workspace.dir, 'bump.md', { api: 'major' }, '\n## api\n- Breaking change')
          );
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the document and its snapshot both declare info.version 3.0.0', () =>
            expectSyncedSnapshot(workspace, '3.0.0')
          );
        }
      );

      test(
        ...Scenario('Readers of an event contract find its release under info'),
        async ({ Given, When, Then, And, workspace }) => {
          await Given(
            'events is an AsyncAPI 2.6.0 document at 1.0.0 with a minor release pending',
            () => {
              const { dir } = workspace;

              const events = { name: 'events', type: 'asyncapi', path: 'specs/events.yaml' };
              setupRepoWithConfig(dir, [events]);
              copies(
                dir,
                events,
                'asyncapi: 2.6.0\ninfo:\n  title: Events API\n  version: 1.0.0\nchannels: {}\n'
              );
              record(dir, { events: '1.0.0' });
              propose(
                dir,
                'event-change.md',
                { events: 'minor' },
                '\n## events\n- Added new channel'
              );
            }
          );
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the document and its snapshot both declare info.version 1.1.0', () =>
            expectSyncedSnapshot(workspace, '1.1.0')
          );
        }
      );

      test(
        ...Scenario('Readers of a data contract find its release at the top level'),
        async ({ Given, When, Then, And, workspace }) => {
          await Given(
            'data-contract is an ODCS 3.0.0 document at 1.0.0 with a minor release pending',
            () => {
              const { dir } = workspace;

              const data = { name: 'data-contract', type: 'odcs', path: 'specs/contract.yaml' };
              setupRepoWithConfig(dir, [data]);
              copies(
                dir,
                data,
                'dataContractSpecification: 3.0.0\nkind: DataContract\nversion: 1.0.0\ninfo:\n  title: Sales Data\n'
              );
              record(dir, { 'data-contract': '1.0.0' });
              propose(
                dir,
                'schema-update.md',
                { 'data-contract': 'minor' },
                '\n## data-contract\n- Added new column'
              );
            }
          );
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And(
            'the document and its snapshot both declare a top-level version of 1.1.0',
            () => {
              for (const path of [
                'specs/contract.yaml',
                '.contractual/snapshots/data-contract.yaml',
              ]) {
                expect((readYAML(workspace.dir, path) as { version: string }).version).toBe(
                  '1.1.0'
                );
              }
            }
          );
        }
      );

      test(
        ...Scenario('The project keeps the release number outside a JSON Schema'),
        async ({ Given, When, Then, And, workspace }) => {
          await Given('order is a JSON Schema at 1.0.0 with a minor release pending', () => {
            setupRepoWithConfig(workspace.dir, [schema('order')]);
            saveOrder(workspace);
            record(workspace.dir, { order: '1.0.0' });
            propose(workspace.dir, 'bump.md', { order: 'minor' }, '\n## order\n- Added field');
          });
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the order schema is byte-for-byte unchanged', () =>
            expectUnchangedOrder(workspace)
          );
          await And('the recorded version of order is 1.1.0', () =>
            expectVersion(workspace, 'order', '1.1.0')
          );
        }
      );

      test(
        ...Scenario('One release covers an OpenAPI document and a JSON Schema'),
        async ({ Given, When, Then, And, workspace }) => {
          await Given(
            'one changeset requests minor releases for OpenAPI api and JSON Schema order, both at 1.0.0',
            () => {
              setupRepoWithConfig(workspace.dir, [api, schema('order')]);
              copies(workspace.dir, api, yaml('1.0.0'));
              saveOrder(workspace);
              record(workspace.dir, { api: '1.0.0', order: '1.0.0' });
              propose(
                workspace.dir,
                'bump.md',
                { api: 'minor', order: 'minor' },
                '\n## api\n- Feature\n\n## order\n- Field added'
              );
            }
          );
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the api document declares info.version 1.1.0', () =>
            expectInfoVersion(workspace, '1.1.0')
          );
          await And('the order schema is byte-for-byte unchanged', () =>
            expectUnchangedOrder(workspace)
          );
          await And('both api and order are recorded at 1.1.0', () => {
            const current = versions(workspace.dir);
            expect(current.api.version).toBe('1.1.0');
            expect(current.order.version).toBe('1.1.0');
          });
        }
      );

      test(
        ...Scenario('Two APIs sharing a proposal keep their own versions'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given(
            'one changeset requests a minor release for orders-api from 1.0.0 and a patch for users-api from 2.0.0',
            () => {
              record(workspace.dir, { 'orders-api': '1.0.0', 'users-api': '2.0.0' });
              propose(
                workspace.dir,
                'update.md',
                { 'orders-api': 'minor', 'users-api': 'patch' },
                '\n## orders-api\n- New endpoint\n\n## users-api\n- Fix typo'
              );
            }
          );
          await And('both are OpenAPI YAML documents', () => {
            const { dir } = workspace;

            const orders = { ...api, name: 'orders-api', path: 'specs/orders.yaml' };
            const users = { ...api, name: 'users-api', path: 'specs/users.yaml' };
            setupRepoWithConfig(dir, [orders, users]);
            copies(dir, orders, yaml('1.0.0', 'Orders'));
            copies(dir, users, yaml('2.0.0', 'Users'));
          });
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And(
            'the orders-api document declares 1.1.0 and the users-api document declares 2.0.1',
            () => {
              const { dir } = workspace;

              expect(info(dir, 'specs/orders.yaml').version).toBe('1.1.0');
              expect(info(dir, 'specs/users.yaml').version).toBe('2.0.1');
            }
          );
          await And('their snapshots declare 1.1.0 for orders-api and 2.0.1 for users-api', () => {
            const { dir } = workspace;

            expect(info(dir, '.contractual/snapshots/orders-api.yaml').version).toBe('1.1.0');
            expect(info(dir, '.contractual/snapshots/users-api.yaml').version).toBe('2.0.1');
          });
        }
      );
    });

    Rule('Teams can manage document versions separately', () => {
      test(
        ...Scenario('Petstore keeps its own version numbering'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given('Petstore declares 1.0.27 and has syncVersion disabled', () => {
            compareWithRelease(
              workspace.dir,
              { ...petstore, syncVersion: false },
              petstoreFile,
              petstoreFile
            );
          });
          await And('a minor release is pending from the recorded version 1.0.0', () =>
            queueRelease(workspace, 'minor', '1.0.0')
          );
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('Petstore still declares info.version 1.0.27', () => {
            expect(info(workspace.dir, petstore.path).version).toBe('1.0.27');
          });
          await And('the recorded version of petstore is 1.1.0', () =>
            expectVersion(workspace, 'petstore', '1.1.0')
          );
        }
      );

      test(
        ...Scenario('Only one API in a shared release opts out'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given(
            'synced-api and unsynced-api are OpenAPI documents at 1.0.0 sharing a minor release request',
            () => {
              const { dir } = workspace;

              for (const contract of [synced, unsynced])
                copies(dir, contract, yaml('1.0.0', 'Test'));
              record(dir, { 'synced-api': '1.0.0', 'unsynced-api': '1.0.0' });
              propose(
                dir,
                'bump-both.md',
                { 'synced-api': 'minor', 'unsynced-api': 'minor' },
                '\n## synced-api\n- Change\n\n## unsynced-api\n- Change'
              );
            }
          );
          await And('only unsynced-api has syncVersion disabled', () => {
            setupRepoWithConfig(workspace.dir, [synced, { ...unsynced, syncVersion: false }]);
          });
          await When('I run "contractual version"', () => workspace.run('contractual version'));
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('synced-api declares 1.1.0 while unsynced-api still declares 1.0.0', () => {
            const { dir } = workspace;

            expect(info(dir, synced.path).version).toBe('1.1.0');
            expect(info(dir, unsynced.path).version).toBe('1.0.0');
          });
          await And('the recorded versions of both APIs are 1.1.0', () => {
            const current = versions(workspace.dir);
            expect(current['synced-api'].version).toBe('1.1.0');
            expect(current['unsynced-api'].version).toBe('1.1.0');
          });
        }
      );

      test(
        ...Scenario('Leave the source alone for this release with the default project settings'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given('api uses the default synchronization settings for its OpenAPI YAML', () =>
            openapi(workspace.dir, '1.0.0')
          );
          await And('a minor release is pending from version 1.0.0', () => queueMinor(workspace));
          await When('I run "contractual version --no-sync-version"', () =>
            workspace.run('contractual version --no-sync-version')
          );
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the document still declares info.version 1.0.0', () =>
            expectInfoVersion(workspace, '1.0.0')
          );
          await And('the recorded version of api is 1.1.0', () =>
            expectVersion(workspace, 'api', '1.1.0')
          );
        }
      );

      test(
        ...Scenario('Suppress an explicitly enabled document update for this release'),
        async ({ Given, And, When, Then, workspace }) => {
          await Given('api has syncVersion enabled for its OpenAPI YAML', () =>
            openapi(workspace.dir, '1.0.0', true)
          );
          await And('a minor release is pending from version 1.0.0', () => queueMinor(workspace));
          await When('I run "contractual version --no-sync-version"', () =>
            workspace.run('contractual version --no-sync-version')
          );
          await Then('the command succeeds', () => expectSuccess(workspace));
          await And('the document still declares info.version 1.0.0', () =>
            expectInfoVersion(workspace, '1.0.0')
          );
        }
      );
    });
  }
);
