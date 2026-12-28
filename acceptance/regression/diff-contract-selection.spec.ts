import { test as base, expect } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectNoConfig, trackOrderWithoutSnapshot, expectNamedOutput } from './contract-checks.js';
import { compareWithRelease, petstore, petstoreFile } from '../steps/project-documents.js';

Feature(base, 'acceptance/features/diff-contract-selection.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('A developer opens a directory outside a configured project'),
    async ({ Given, When, Then, workspace }) => {
      await Given('this directory has no contractual.yaml', () => expectNoConfig(workspace));
      await When('I run "contractual diff"', () => workspace.run('contractual diff'));
      await Then(
        'the command fails and mentions initialization, configuration or a missing file',
        () => {
          const { exitCode, stdout, stderr } = workspace.result;
          expect(exitCode).toBeGreaterThan(0);
          expect(stdout + stderr).toMatch(/init|config|not found/i);
        }
      );
    }
  );

  test(
    ...Scenario('Orders has a current document but no release to compare against'),
    async ({ Given, When, Then, workspace }) => {
      await Given('the project tracks the original Order schema without a snapshot', () =>
        trackOrderWithoutSnapshot(workspace)
      );
      await When('I run "contractual diff"', () => workspace.run('contractual diff'));
      await Then(
        'the command succeeds and mentions no changes, a first version or a missing snapshot',
        () => {
          expect(workspace.result.exitCode).toBe(0);
          expect(workspace.result.stdout).toMatch(/no changes|first version|no snapshot/i);
        }
      );
    }
  );

  test(
    ...Scenario('A typo in the contract name prevents a comparison'),
    async ({ Given, When, Then, workspace }) => {
      await Given('the project tracks the original Order schema without a snapshot', () =>
        trackOrderWithoutSnapshot(workspace)
      );
      await When('I run "contractual diff --contract nonexistent"', () =>
        workspace.run('contractual diff --contract nonexistent')
      );
      await Then('the command fails and the output includes "not found" or "nonexistent"', () => {
        const { exitCode, stdout, stderr } = workspace.result;
        expect(exitCode).toBeGreaterThan(0);
        expect(stdout + stderr).toMatch(/not found|nonexistent/i);
      });
    }
  );

  test(
    ...Scenario('A reviewer finds a removed search route in the Petstore API'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'petstore-api at specs/petstore.yaml has lost /pet/findByTags since its 1.0.0 snapshot',
        () => {
          compareWithRelease(
            workspace.dir,
            { ...petstore, name: 'petstore-api' },
            petstoreFile,
            'openapi/petstore-breaking-endpoint-removed.yaml'
          );
        }
      );
      await When('I run "contractual diff"', () => workspace.run('contractual diff'));
      await Then(
        'the command succeeds and the output names "petstore-api" and mentions "breaking"',
        () => expectNamedOutput(workspace, 'petstore-api', 'breaking')
      );
    }
  );
});
