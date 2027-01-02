import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectSuccess } from './contract-checks.js';
import path from 'node:path';
import { stringify } from 'yaml';
import { copyFixture, fileExists, writeFile } from '../support/helpers.js';
import { config, orderFile, petstoreFile } from '../steps/project-documents.js';

function apiSettings(dir: string, options: object = {}) {
  const api = { name: 'api', type: 'openapi', path: 'specs/api.yaml', lint: false };
  copyFixture(petstoreFile, path.join(dir, api.path));
  writeFile(dir, 'contractual.yaml', stringify({ contracts: [api], ...options }));
}

function addSettings(dir: string, options: object) {
  writeFile(dir, 'contractual.yaml', stringify({ ...config(dir), ...options }));
}

function expectChangesetOptions(workspace: Workspace, automatic: string, required: string) {
  expect(config(workspace.dir).changeset).toMatchObject({
    autoDetect: automatic === 'true',
    requireOnPR: required === 'true',
  });
}

function requireChangesets(workspace: Workspace, detection: string) {
  addSettings(workspace.dir, {
    changeset: { autoDetect: detection === 'on', requireOnPR: true },
  });
}

function expectFile(workspace: Workspace, file: string) {
  expect(fileExists(workspace.dir, file)).toBe(true);
}

Feature(
  base,
  'acceptance/features/configuration-options.feature',
  ({ test, Background, Scenario }) => {
    Background(async ({ Given, workspace }) => {
      await Given('the project has an empty .contractual/versions.json object', () => {
        writeFile(workspace.dir, '.contractual/versions.json', '{}');
      });
    });

    test(
      ...Scenario('The team starts with just a list of contracts'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'contractual.yaml only lists the OpenAPI contract api at specs/api.yaml with lint disabled',
          () => {
            apiSettings(workspace.dir);
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          'the only contract in contractual.yaml is still named "api" with type "openapi"',
          () => {
            const name = 'api';
            const type = 'openapi';

            const { contracts } = config(workspace.dir);
            expect(contracts).toHaveLength(1);
            expect(contracts[0]).toMatchObject({ name, type });
          }
        );
      }
    );

    test(
      ...Scenario(
        'Contributors can ask for automatic detection without requiring a changeset on every pull request'
      ),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'the API has lint disabled and changesets use automatic detection with no pull request requirement',
          () => {
            apiSettings(workspace.dir, { changeset: { autoDetect: true, requireOnPR: false } });
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          'contractual.yaml keeps changeset.autoDetect true and changeset.requireOnPR false',
          () => expectChangesetOptions(workspace, 'true', 'false')
        );
      }
    );

    test(
      ...Scenario('Require a changeset on pull requests without configuring AI'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('the API has lint disabled and no AI settings', () => {
          apiSettings(workspace.dir);
        });
        await And('changesets are required on pull requests with automatic detection off', () =>
          requireChangesets(workspace, 'off')
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          'contractual.yaml keeps changeset.autoDetect false and changeset.requireOnPR true',
          () => expectChangesetOptions(workspace, 'false', 'true')
        );
        await And('contractual.yaml still has no ai section', () => {
          expect(config(workspace.dir).ai).toBeUndefined();
        });
      }
    );

    test(
      ...Scenario('The team opts into explanations without setting a changeset policy'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'the API has lint disabled and Anthropic explanations enabled with no changeset settings',
          () => {
            apiSettings(workspace.dir, {
              ai: { provider: 'anthropic', features: { explain: true } },
            });
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          'contractual.yaml keeps "anthropic" as the provider with explanations enabled',
          () => {
            const provider = 'anthropic';

            expect(config(workspace.dir).ai).toMatchObject({
              provider,
              features: { explain: true },
            });
          }
        );
        await And('contractual.yaml still has no changeset section', () => {
          expect(config(workspace.dir).changeset).toBeUndefined();
        });
      }
    );

    test(
      ...Scenario('A team can keep its chosen model while turning off all AI features'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'the API has lint disabled and the team selected Anthropic claude-3-sonnet with every AI feature off',
          () => {
            apiSettings(workspace.dir, {
              ai: {
                provider: 'anthropic',
                model: 'claude-3-sonnet',
                features: { explain: false, changelog: false, enhance: false },
              },
            });
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('contractual.yaml keeps provider "anthropic" and model "claude-3-sonnet"', () => {
          const provider = 'anthropic';
          const model = 'claude-3-sonnet';

          expect(config(workspace.dir).ai).toMatchObject({ provider, model });
        });
        await And('explain, changelog and enhance all remain false', () => {
          expect(config(workspace.dir).ai?.features).toMatchObject({
            explain: false,
            changelog: false,
            enhance: false,
          });
        });
      }
    );

    test(
      ...Scenario('A shared file pattern covers the Order schema'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'all-schemas uses "schemas/*.json" with lint disabled and the Order schema is in schemas/order.json',
          () => {
            writeFile(
              workspace.dir,
              'contractual.yaml',
              stringify({
                contracts: [
                  { name: 'all-schemas', type: 'json-schema', path: 'schemas/*.json', lint: false },
                ],
              })
            );
            copyFixture(orderFile, path.join(workspace.dir, 'schemas/order.json'));
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('"schemas/order.json" still exists', () =>
          expectFile(workspace, 'schemas/order.json')
        );
      }
    );

    test(
      ...Scenario('The API definition lives in a versioned source directory'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'nested-api uses "src/contracts/api/v1/openapi.yaml" with lint disabled',
          () => {
            const file = 'src/contracts/api/v1/openapi.yaml';

            writeFile(
              workspace.dir,
              'contractual.yaml',
              stringify({
                contracts: [{ name: 'nested-api', type: 'openapi', path: file, lint: false }],
              })
            );
            copyFixture(petstoreFile, path.join(workspace.dir, file));
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('"src/contracts/api/v1/openapi.yaml" still exists', () =>
          expectFile(workspace, 'src/contracts/api/v1/openapi.yaml')
        );
      }
    );

    test(
      ...Scenario('Looking up status preserves the tools chosen for the API'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'full-contract uses Spectral, oasdiff and a TypeScript Axios client generator for specs/api.yaml',
          () => {
            const contract = {
              name: 'full-contract',
              type: 'openapi',
              path: 'specs/api.yaml',
              lint: 'spectral',
              breaking: 'oasdiff',
              generate: [
                'openapi-generator generate -i specs/api.yaml -g typescript-axios -o ./client',
              ],
            };
            apiSettings(workspace.dir, { contracts: [contract] });
          }
        );
        await When('I run "contractual status"', () => workspace.run('contractual status'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          'the first contract still sets lint to "spectral" and breaking to "oasdiff"',
          () => {
            const lint = 'spectral';
            const breaking = 'oasdiff';

            expect(config(workspace.dir).contracts[0]).toMatchObject({ lint, breaking });
          }
        );
        await And(
          'its only generation command is "openapi-generator generate -i specs/api.yaml -g typescript-axios -o ./client"',
          () => {
            const command =
              'openapi-generator generate -i specs/api.yaml -g typescript-axios -o ./client';

            expect(config(workspace.dir).contracts[0].generate).toEqual([command]);
          }
        );
      }
    );

    test(
      ...Scenario('The API and event schema follow different review policies'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given(
          'the API uses Spectral while the events JSON Schema opts out of lint and compatibility checks',
          () => {
            const contracts = [
              { name: 'api', type: 'openapi', path: 'specs/api.yaml', lint: 'spectral' },
              {
                name: 'events',
                type: 'json-schema',
                path: 'schemas/events.json',
                lint: false,
                breaking: false,
              },
            ];
            apiSettings(workspace.dir, { contracts });
            copyFixture(orderFile, path.join(workspace.dir, 'schemas/events.json'));
          }
        );
        await And('changesets are required on pull requests with automatic detection on', () =>
          requireChangesets(workspace, 'on')
        );
        await And('Anthropic explanations are enabled with changelogs off', () => {
          addSettings(workspace.dir, {
            ai: { provider: 'anthropic', features: { explain: true, changelog: false } },
          });
        });
        await When('I run "contractual status"', () => workspace.run('contractual status'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And(
          'contractual.yaml still lists two contracts with Spectral on the first and both checks disabled on the second',
          () => {
            const { contracts } = config(workspace.dir);
            expect(contracts).toHaveLength(2);
            expect(contracts[0].lint).toBe('spectral');
            expect(contracts[1]).toMatchObject({ lint: false, breaking: false });
          }
        );
        await And('automatic detection and AI explanations both remain enabled', () => {
          const { ai, changeset } = config(workspace.dir);
          expect(changeset?.autoDetect).toBe(true);
          expect(ai?.features.explain).toBe(true);
        });
      }
    );
  }
);
