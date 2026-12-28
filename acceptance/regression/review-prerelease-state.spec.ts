import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectEmptyDirectory,
  expectSuccess,
  expectExitCode,
  setupBreakingOrder,
} from './contract-checks.js';
import { fileExists, readJSON, setupRepoWithConfig, writeFile } from '../support/helpers.js';
import { editOrder, order, propose, record, schema, schemas, versions } from '../support/review.js';

function prerelease(dir: string) {
  return readJSON(dir, '.contractual/pre.json') as {
    tag: string;
    enteredAt: string;
    initialVersions: Record<string, string>;
  };
}

function expectOrderVersion(workspace: Workspace) {
  return schemas(workspace.dir, { 'order-schema': '1.0.0' });
}

Feature(
  base,
  'acceptance/features/review-prerelease-state.feature',
  ({ test, Scenario, Examples }) => {
    test(
      ...Scenario('Start a beta from the current orders release'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('order-schema is recorded at 1.0.0', () => expectOrderVersion(workspace));
        await When('I run "contractual pre enter beta"', () =>
          workspace.run('contractual pre enter beta')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('Contractual announces entry into beta prerelease mode', () => {
          expect(workspace.result.stdout).toMatch(/entered pre-release mode/i);
          expect(workspace.result.stdout).toMatch(/beta/i);
        });
        await And(
          'pre.json records beta as the tag and 1.0.0 as the starting version of order-schema',
          () => {
            expect(fileExists(workspace.dir, '.contractual/pre.json')).toBe(true);
            const state = prerelease(workspace.dir);
            expect(state.tag).toBe('beta');
            expect(state.initialVersions['order-schema']).toBe('1.0.0');
          }
        );
      }
    );

    test(
      ...Scenario('Trace an alpha back to its start'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('api is the only versioned JSON Schema and is at 2.5.0', () =>
          schemas(workspace.dir, { api: '2.5.0' })
        );
        await When('I run "contractual pre enter alpha"', () =>
          workspace.run('contractual pre enter alpha')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('pre.json records alpha as the tag and a readable date in enteredAt', () => {
          const state = prerelease(workspace.dir);
          expect(state.tag).toBe('alpha');
          expect(state.enteredAt).toBeDefined();
          expect(new Date(state.enteredAt).getTime()).not.toBeNaN();
        });
        await And('its only starting version is 2.5.0 for api', () => {
          expect(prerelease(workspace.dir).initialVersions).toEqual({ api: '2.5.0' });
        });
      }
    );

    test(
      ...Scenario('Check which release candidate tag is active'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('order-schema is recorded at 1.0.0', () => expectOrderVersion(workspace));
        await When('I run "contractual pre enter rc"', () =>
          workspace.run('contractual pre enter rc')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await When('I run "contractual pre status"', () => workspace.run('contractual pre status'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the prerelease report identifies the rc tag', () => {
          expect(workspace.result.stdout).toMatch(/rc/i);
          expect(workspace.result.stdout).toMatch(/tag|pre-release/i);
        });
      }
    );

    test(
      ...Scenario('An active beta prevents switching directly to alpha'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('order-schema is recorded at 1.0.0', () => expectOrderVersion(workspace));
        await When('I run "contractual pre enter beta"', () =>
          workspace.run('contractual pre enter beta')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await When('I run "contractual pre enter alpha"', () =>
          workspace.run('contractual pre enter alpha')
        );
        await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
        await And('Contractual explains that prerelease mode is already active', () => {
          expect(workspace.result.stdout).toMatch(/already in pre-release mode/i);
        });
      }
    );

    test(
      ...Scenario('A breaking change during beta targets the next major release'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'I have removed customer_email from order-schema since its 1.0.0 snapshot',
          () => setupBreakingOrder(workspace)
        );
        await When('I run "contractual pre enter beta"', () =>
          workspace.run('contractual pre enter beta')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await When('I request a major release in breaking.md', () => {
          propose(
            workspace.dir,
            'breaking.md',
            { 'order-schema': 'major' },
            '\nBreaking change for beta testing'
          );
        });
        await And('I run "contractual version --yes"', () =>
          workspace.run('contractual version --yes')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the recorded version of order-schema includes 2.0.0-beta', () => {
          expect(versions(workspace.dir)['order-schema'].version).toMatch(/2\.0\.0-beta/);
        });
      }
    );

    test(
      ...Scenario('A later feature stays on the beta track'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('order-schema entered beta from 1.0.0 and is now at 2.0.0-beta.0', () => {
          order(workspace.dir);
          record(workspace.dir, { 'order-schema': '2.0.0-beta.0' });
          writeFile(
            workspace.dir,
            '.contractual/pre.json',
            JSON.stringify({
              tag: 'beta',
              enteredAt: '2026-01-01T00:00:00Z',
              initialVersions: { 'order-schema': '1.0.0' },
            })
          );
        });
        await And('minor.md requests a minor release for adding optional tracking_number', () => {
          editOrder(workspace.dir, 'optional-field-added');
          propose(workspace.dir, 'minor.md', { 'order-schema': 'minor' }, '\nAnother beta change');
        });
        await When('I run "contractual version --yes"', () =>
          workspace.run('contractual version --yes')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the recorded version of order-schema still carries the beta label', () => {
          expect(versions(workspace.dir)['order-schema'].version).toMatch(/beta/);
        });
      }
    );

    test(
      ...Scenario('Leave beta and clear the saved prerelease'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('order-schema is recorded at 1.0.0', () => expectOrderVersion(workspace));
        await When('I run "contractual pre enter beta"', () =>
          workspace.run('contractual pre enter beta')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the project has a .contractual/pre.json file', () => {
          expect(fileExists(workspace.dir, '.contractual/pre.json')).toBe(true);
        });
        await When('I run "contractual pre exit"', () => workspace.run('contractual pre exit'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('Contractual announces that it has left prerelease mode', () => {
          expect(workspace.result.stdout).toMatch(/exited pre-release mode/i);
        });
        await And('.contractual/pre.json is gone', () => {
          expect(fileExists(workspace.dir, '.contractual/pre.json')).toBe(false);
        });
      }
    );

    for (const example of Examples(
      '<action> when the project is already outside prerelease mode'
    )) {
      test(...example, async ({ Given, When, Then, And, row, workspace }) => {
        await Given('order-schema is configured without an active prerelease', () => {
          setupRepoWithConfig(workspace.dir, [schema('order-schema')]);
          editOrder(workspace.dir, 'base');
        });
        await When(`I run "contractual pre ${row.command}"`, () =>
          workspace.run(`contractual pre ${row.command}`)
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('Contractual reports that prerelease mode is inactive', () => {
          expect(workspace.result.stdout).toMatch(/not in pre-release mode/i);
        });
      });
    }

    for (const example of Examples('A project must be initialized before I can <action>')) {
      test(...example, async ({ Given, When, Then, And, row, workspace }) => {
        await Given('I am in an empty directory', () => expectEmptyDirectory(workspace));
        await When(`I run "contractual pre ${row.command}"`, () =>
          workspace.run(`contractual pre ${row.command}`)
        );
        await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
        await And(
          'the message points me to the missing .contractual directory or project initialization',
          () => {
            expect(workspace.result.stdout + workspace.result.stderr).toMatch(
              /no .contractual directory|init/i
            );
          }
        );
      });
    }
  }
);
