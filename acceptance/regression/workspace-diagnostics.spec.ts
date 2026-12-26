import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectFailure,
  expectNoConfig,
  configureNoContracts,
  expectSuccessfulOutput,
} from './contract-checks.js';
import { fileExists, copyFixture, setupRepoWithConfig, writeFile } from '../support/helpers.js';
import {
  compareWithRelease,
  petstore,
  petstoreFile,
  register,
} from '../steps/project-documents.js';
import { chmodSync } from 'node:fs';
import path from 'node:path';

const missing = { ...petstore, name: 'missing-api', path: 'specs/nonexistent.yaml' };

function expectAnyMessage(workspace: Workspace, one: string, two: string, three: string) {
  const text = (workspace.result.stdout + workspace.result.stderr).toLowerCase();
  expect([one, two, three].some((term) => text.includes(term.toLowerCase()))).toBe(true);
}

Feature(
  base,
  'acceptance/features/workspace-diagnostics.feature',
  ({ test, Scenario, Examples }) => {
    for (const example of Examples(
      'Running <command> before setup points back to the missing configuration'
    )) {
      test(...example, async ({ Given, When, Then, And, row, workspace }) => {
        await Given('this directory has no contractual.yaml', () => expectNoConfig(workspace));
        await When(`I run "contractual ${row.command}"`, () =>
          workspace.run(`contractual ${row.command}`)
        );
        await Then('the command fails', () => expectFailure(workspace));
        await And('the output mentions "contractual.yaml", "not found" or "init"', () =>
          expectAnyMessage(workspace, 'contractual.yaml', 'not found', 'init')
        );
      });
    }

    test(
      ...Scenario('A malformed second contract prevents linting'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'the second contract in contractual.yaml has an unclosed bracket in its type',
          () => {
            writeFile(
              workspace.dir,
              'contractual.yaml',
              `contracts:
  - name: api
    type: openapi
    path: specs/api.yaml
  - name: broken
    type: [this is invalid yaml
    path: nowhere
`
            );
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command fails', () => expectFailure(workspace));
        await And('the output mentions parsing, YAML, syntax or invalid input', () => {
          expect(workspace.result.stdout + workspace.result.stderr).toMatch(
            /parse|yaml|syntax|invalid/i
          );
        });
      }
    );

    test(
      ...Scenario('The contracts setting contains prose instead of a list'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'contractual.yaml sets contracts to the string "this should be an array"',
          () => {
            const value = 'this should be an array';

            writeFile(
              workspace.dir,
              'contractual.yaml',
              'contracts: ' + JSON.stringify(value) + '\n'
            );
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command fails', () => expectFailure(workspace));
        await And('the output mentions invalid input, an error or an array', () => {
          expect(workspace.result.stdout + workspace.result.stderr).toMatch(/invalid|error|array/i);
        });
      }
    );

    test(
      ...Scenario('A newly created configuration file is still blank'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('contractual.yaml contains no text', () => {
          writeFile(workspace.dir, 'contractual.yaml', '');
        });
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command fails', () => expectFailure(workspace));
        await And('the output mentions empty or invalid input or an error', () => {
          expect(workspace.result.stdout + workspace.result.stderr).toMatch(/empty|invalid|error/i);
        });
      }
    );

    for (const example of Examples('An empty list leaves <command> with no contracts to process')) {
      test(...example, async ({ Given, When, Then, And, row, workspace }) => {
        await Given('the project has its .contractual directory but an empty contracts list', () =>
          configureNoContracts(workspace)
        );
        await When(`I run "contractual ${row.command}"`, () =>
          workspace.run(`contractual ${row.command}`)
        );
        await Then('the command fails', () => expectFailure(workspace));
        await And('the output mentions invalid input, an error, a contract or minItems', () => {
          expect(workspace.result.stdout + workspace.result.stderr).toMatch(
            /invalid|error|contract|minItems/i
          );
        });
      });
    }

    test(
      ...Scenario('The API file was never checked in'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('missing-api points at the absent specs/nonexistent.yaml', () => {
          setupRepoWithConfig(workspace.dir, [missing]);
        });
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command fails', () => expectFailure(workspace));
        await And('the output includes a warning, a missing file message or ENOENT', () => {
          expect(workspace.result.stdout + workspace.result.stderr).toMatch(
            /warning|not found|no such file|ENOENT/i
          );
        });
      }
    );

    test(
      ...Scenario('A saved release cannot supply the missing working document'),
      async ({ Given, When, Then, workspace }) => {
        await Given(
          'missing-api points at the absent specs/nonexistent.yaml but has a Petstore snapshot at 1.0.0',
          () => {
            compareWithRelease(workspace.dir, missing, petstoreFile);
          }
        );
        await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
        await Then(
          'the output mentions a warning, missing input, failure, an error or no contracts',
          () => {
            expect(workspace.result.stdout + workspace.result.stderr).toMatch(
              /warning|not found|failed|error|no contracts/i
            );
          }
        );
      }
    );

    test(
      ...Scenario('The missing API remains visible alongside a readable one'),
      async ({ Given, When, Then, workspace }) => {
        await Given(
          'valid-api points at a Petstore document and missing-api points at the absent specs/nonexistent.yaml',
          () => {
            const valid = { ...petstore, name: 'valid-api', path: 'specs/valid.yaml' };
            setupRepoWithConfig(workspace.dir, [valid, missing]);
            copyFixture(petstoreFile, path.join(workspace.dir, valid.path));
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the output mentions "nonexistent", "not found" or "ENOENT"', () =>
          expectAnyMessage(workspace, 'nonexistent', 'not found', 'ENOENT')
        );
      }
    );

    test(
      ...Scenario('The API exists but the developer cannot read it'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'the file system allows me to remove all permissions from specs/petstore.yaml in a Petstore project',
          () => {
            register(workspace.dir, petstore);
            chmodSync(path.join(workspace.dir, petstore.path), 0);
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command fails', () => expectFailure(workspace));
        await And('the output mentions permissions, EACCES, denied access or an error', () => {
          expect(workspace.result.stdout + workspace.result.stderr).toMatch(
            /permission|EACCES|denied|error/i
          );
        });
      }
    );

    test(
      ...Scenario('Malformed release data leaves Petstore without a usable version'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the Petstore project has invalid JSON in .contractual/versions.json', () => {
          register(workspace.dir, petstore);
          writeFile(workspace.dir, '.contractual/versions.json', '{ this is not valid json }}}');
        });
        await When('I run "contractual status"', () => workspace.run('contractual status'));
        await Then('the command succeeds and shows "unreleased" or "0.0.0"', () => {
          expect(workspace.result.exitCode).toBe(0);
          expect(workspace.result.stdout).toMatch(/unreleased|0\.0\.0/i);
        });
      }
    );

    test(
      ...Scenario('Status still opens when the saved versions have the wrong shape'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the Petstore project has a JSON array in .contractual/versions.json', () => {
          register(workspace.dir, petstore);
          writeFile(
            workspace.dir,
            '.contractual/versions.json',
            JSON.stringify(['not', 'an', 'object'])
          );
        });
        await When('I run "contractual status"', () => workspace.run('contractual status'));
        await Then('the command succeeds', () => expectSuccess(workspace));
      }
    );

    test(
      ...Scenario('A newly tracked API has nothing to compare against yet'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the project tracks Petstore without a snapshot', () => {
          register(workspace.dir, petstore);
        });
        await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
        await Then('the command succeeds and prints "No changes detected"', () =>
          expectSuccessfulOutput(workspace, 'No changes detected')
        );
      }
    );

    test(
      ...Scenario('Pending work remains visible after a contract disappears'),
      async ({ Given, When, Then, workspace }) => {
        await Given(
          'the Petstore project has a minor changeset for the unregistered "unknown-contract"',
          () => {
            const name = 'unknown-contract';

            register(workspace.dir, petstore);
            writeFile(
              workspace.dir,
              '.contractual/changesets/orphan-change.md',
              `---
"${name}": minor
---
This references a contract that does not exist
`
            );
          }
        );
        await When('I run "contractual status"', () => workspace.run('contractual status'));
        await Then('the command succeeds and mentions a changeset or pending work', () => {
          expect(workspace.result.exitCode).toBe(0);
          expect(workspace.result.stdout).toMatch(/changeset|pending/i);
        });
      }
    );

    test(
      ...Scenario('A bad changeset must not consume a valid one'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('valid-change.md requests a patch for the registered Petstore API', () => {
          register(workspace.dir, petstore);
          writeFile(
            workspace.dir,
            '.contractual/changesets/valid-change.md',
            '---\n"petstore": patch\n---\nA valid change\n'
          );
        });
        await And('orphan-change.md requests a major version of unregistered ghost-api', () => {
          writeFile(
            workspace.dir,
            '.contractual/changesets/orphan-change.md',
            '---\n"ghost-api": major\n---\nThis references a non-existent contract\n'
          );
        });
        await When('I run "contractual version"', () => workspace.run('contractual version'));
        await Then('the command fails', () => expectFailure(workspace));
        await And('standard error names "ghost-api"', () => {
          const name = 'ghost-api';

          expect(workspace.result.stderr).toContain(name);
        });
        await And(
          'both valid-change.md and orphan-change.md remain in .contractual/changesets',
          () => {
            for (const name of ['valid-change.md', 'orphan-change.md'])
              expect(fileExists(workspace.dir, '.contractual/changesets/' + name)).toBe(true);
          }
        );
      }
    );

    for (const example of Examples('Lint honors the opt-out for <name> at its configured path')) {
      test(...example, async ({ Given, When, Then, row, workspace }) => {
        await Given(
          `the Petstore document at "${row.path}" is registered as "${row.name}" with lint disabled`,
          () => {
            const file = row.path;
            const name = row.name;

            register(workspace.dir, { ...petstore, name, path: file, lint: false });
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
      });
    }

    test(
      ...Scenario('Several commands can use the same checkout'),
      async ({ Given, When, Then, workspace }) => {
        await Given('the Petstore project has disabled lint and compatibility checks', () => {
          register(workspace.dir, { ...petstore, lint: false, breaking: false });
        });
        await When(
          'I run "contractual lint", "contractual status" and "contractual breaking" in that checkout',
          () => {
            const lint = 'contractual lint';
            const status = 'contractual status';
            const breaking = 'contractual breaking';

            workspace.state.exitCodes = [lint, status, breaking].map(
              (command) => workspace.run(command).exitCode
            );
          }
        );
        await Then('all three commands exit successfully', () => {
          expect(workspace.state.exitCodes).toEqual([0, 0, 0]);
        });
      }
    );
  }
);
