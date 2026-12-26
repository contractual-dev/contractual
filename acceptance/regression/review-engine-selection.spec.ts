import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectExitCode,
  expectFailure,
  expectNoChangesDetected,
} from './contract-checks.js';
import { fileExists, setupRepoWithConfig, writeFile } from '../support/helpers.js';
import { fixture } from '../support/review.js';
import {
  compareWithRelease,
  petstore,
  petstoreFile,
  register,
} from '../steps/project-documents.js';

function expectProjectFile(workspace: Workspace, file: string) {
  return expect(fileExists(workspace.dir, file)).toBe(true);
}

function expectNoLintResults(workspace: Workspace) {
  return expect(JSON.parse(workspace.result.stdout).results).toHaveLength(0);
}

Feature(base, 'acceptance/features/review-engine-selection.feature', ({ test, Rule, Scenario }) => {
  Rule('Teams can use their own tools for Petstore', () => {
    test(
      ...Scenario("The team's linter leaves a record of its run"),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('Petstore uses a lint script with the {spec} placeholder', () => {
          register(workspace.dir, {
            ...petstore,
            lint: 'bash ' + workspace.dir + '/custom-lint.sh {spec}',
          });
        });
        await And('the script creates lint-marker.txt when it runs', () => {
          const { dir } = workspace;

          writeFile(
            dir,
            'custom-lint.sh',
            '#!/bin/bash\necho "Custom lint executed for: $1"\ntouch "' +
              dir +
              '/lint-marker.txt"\nexit 0\n'
          );
        });
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('I find lint-marker.txt in the project', () =>
          expectProjectFile(workspace, 'lint-marker.txt')
        );
      }
    );

    test(
      ...Scenario("The team's comparison tool reviews a new endpoint"),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('Petstore has gained GET /pet/health since its 1.0.0 snapshot', () => {
          compareWithRelease(
            workspace.dir,
            petstore,
            petstoreFile,
            'openapi/petstore-nonbreaking-endpoint-added.yaml'
          );
        });
        await And(
          'its comparison script takes {old} and {new} and creates breaking-marker.txt when it runs',
          () => {
            const { dir } = workspace;

            writeFile(
              dir,
              'custom-breaking.sh',
              '#!/bin/bash\necho "Comparing old: $1 with new: $2"\ntouch "' +
                dir +
                '/breaking-marker.txt"\nexit 0\n'
            );
            setupRepoWithConfig(dir, [
              { ...petstore, breaking: 'bash ' + dir + '/custom-breaking.sh {old} {new}' },
            ]);
          }
        );
        await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('I find breaking-marker.txt in the project', () =>
          expectProjectFile(workspace, 'breaking-marker.txt')
        );
      }
    );

    test(
      ...Scenario('A custom linter can coexist with the standard compatibility check'),
      async ({ Given, When, Then, workspace }) => {
        await Given(
          'Petstore has a passing lint command with {spec} and uses the default comparison',
          () => {
            register(workspace.dir, {
              ...petstore,
              lint: 'echo "Custom lint for {spec}" && exit 0',
            });
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
        await Then('the command succeeds', () => expectSuccess(workspace));
      }
    );

    test(
      ...Scenario('A lint command with no document argument still leaves Petstore errors visible'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'Petstore sets its lint command to "exit 1" without a {spec} placeholder',
          () => {
            register(workspace.dir, { ...petstore, lint: 'exit 1' });
          }
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
        await And('the lint report mentions an error', () =>
          expect(workspace.result.stdout).toMatch(/error/i)
        );
      }
    );

    test(
      ...Scenario('An override with no file arguments cannot make identical documents fail'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('Petstore matches its 1.0.0 snapshot', () => {
          compareWithRelease(workspace.dir, petstore, petstoreFile, petstoreFile);
        });
        await And(
          'its comparison command would report a breaking change and exit 1 but takes neither {old} nor {new}',
          () => {
            setupRepoWithConfig(workspace.dir, [
              { ...petstore, breaking: 'echo "Breaking change detected" && exit 1' },
            ]);
          }
        );
        await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
        await Then('the command succeeds', () => expectSuccess(workspace));
      }
    );
  });

  Rule('A team can turn off a check for an individual contract', () => {
    test(
      ...Scenario('Opting out of Petstore linting clears the report in both display modes'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('linting is disabled for Petstore', () =>
          register(workspace.dir, { ...petstore, lint: false })
        );
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await When('I run "contractual lint --format json"', () =>
          workspace.run('contractual lint --format json')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the JSON lint report has no results', () => expectNoLintResults(workspace));
        await And('the error count is zero', () =>
          expect(JSON.parse(workspace.result.stdout).errors).toBe(0)
        );
      }
    );

    test(
      ...Scenario('Even a malformed document is excluded when linting is off'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('bad-spec is an invalid OpenAPI document with linting disabled', () => {
          setupRepoWithConfig(workspace.dir, [
            { name: 'bad-spec', type: 'openapi', path: 'specs/bad.yaml', lint: false },
          ]);
          writeFile(
            workspace.dir,
            'specs/bad.yaml',
            'openapi: 3.0.0\ninfo:\n  title: Invalid\n  # Missing version field - normally invalid\npaths: []  # paths should be object, not array\n'
          );
        });
        await When('I run "contractual lint"', () => workspace.run('contractual lint'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await When('I run "contractual lint --format json"', () =>
          workspace.run('contractual lint --format json')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the JSON lint report has no results', () => expectNoLintResults(workspace));
      }
    );

    test(
      ...Scenario('Turning off checks for the old API leaves the new API under review'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('api-v1 and api-v2 contain the same Petstore document', () => {
          for (const name of ['api-v1', 'api-v2'])
            fixture(workspace.dir, petstoreFile, 'specs/' + name + '.yaml');
        });
        await And(
          'api-v1 opts out of linting and compatibility checks while api-v2 keeps the defaults',
          () => {
            setupRepoWithConfig(workspace.dir, [
              {
                name: 'api-v1',
                type: 'openapi',
                path: 'specs/api-v1.yaml',
                lint: false,
                breaking: false,
              },
              { name: 'api-v2', type: 'openapi', path: 'specs/api-v2.yaml' },
            ]);
          }
        );
        await When('I run "contractual lint --format json"', () =>
          workspace.run('contractual lint --format json')
        );
        await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
        await And('api-v2 is the only contract in the JSON lint report', () => {
          const { results } = JSON.parse(workspace.result.stdout);
          expect(results).toHaveLength(1);
          expect(results[0].contract).toBe('api-v2');
        });
        await And('the report counts at least one error', () =>
          expect(JSON.parse(workspace.result.stdout).errors).toBeGreaterThan(0)
        );
      }
    );

    test(
      ...Scenario('The review ignores an endpoint removal when compatibility checks are off'),
      async ({ Given, And, When, Then, workspace }) => {
        await Given('Petstore lost GET /pet/findByTags since its 1.0.0 snapshot', () => {
          compareWithRelease(
            workspace.dir,
            petstore,
            petstoreFile,
            'openapi/petstore-breaking-endpoint-removed.yaml'
          );
        });
        await And('compatibility checks are disabled for Petstore', () => {
          setupRepoWithConfig(workspace.dir, [{ ...petstore, breaking: false }]);
        });
        await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('Contractual reports no changes detected', () =>
          expectNoChangesDetected(workspace)
        );
      }
    );
  });

  Rule('A missing tool cannot certify a contract', () => {
    test(
      ...Scenario('The project asks for unavailable AsyncAPI checks'),
      async ({ Given, When, Then, workspace }) => {
        await Given(
          'events is recorded at 1.0.0 and both the contract and snapshot use AsyncAPI 3.0.0',
          () => {
            const { dir } = workspace;

            writeFile(
              dir,
              'contractual.yaml',
              'contracts:\n  - name: events\n    type: asyncapi\n    path: events.yaml\n'
            );
            writeFile(
              dir,
              'events.yaml',
              'asyncapi: 3.0.0\ninfo:\n  title: Events\n  version: 1.0.0\n'
            );
            writeFile(dir, '.contractual/versions.json', '{"events":{"version":"1.0.0"}}');
            writeFile(dir, '.contractual/snapshots/events.yaml', 'asyncapi: 3.0.0\n');
          }
        );
        await When('I run "contractual lint --format json"', () =>
          workspace.run('contractual lint --format json')
        );
        await Then('the command fails', () => expectFailure(workspace));
        await When('I run "contractual diff"', () => workspace.run('contractual diff'));
        await Then('the command fails', () => expectFailure(workspace));
      }
    );
  });
});
