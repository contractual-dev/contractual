import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectSuccess, expectExitCode, configureNoContracts } from './contract-checks.js';
import { setupRepoWithConfig, writeFile } from '../support/helpers.js';
import { order, petstore, register } from '../steps/project-documents.js';

const api = { ...petstore, name: 'api', path: 'specs/api.yaml' };

function trackOrderSchema(workspace: Workspace) {
  register(workspace.dir, order);
}

Feature(base, 'acceptance/features/lint-documents.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('The report still explains a failed Petstore check'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the project tracks the Petstore API as petstore at specs/petstore.yaml', () => {
        register(workspace.dir, petstore);
      });
      await When('I run "contractual lint --format json"', () =>
        workspace.run('contractual lint --format json')
      );
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the JSON report has one result containing at least one error', () => {
        const { results } = JSON.parse(workspace.result.stdout);
        expect(results).toHaveLength(1);
        expect(results[0].errors.length).toBeGreaterThan(0);
      });
    }
  );

  test(
    ...Scenario('The Order schema lets the workflow continue'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'the project tracks the Order JSON Schema as order-schema at schemas/order.json',
        () => trackOrderSchema(workspace)
      );
      await When('I run "contractual lint"', () => workspace.run('contractual lint'));
      await Then('the command succeeds', () => expectSuccess(workspace));
    }
  );

  test(
    ...Scenario('Automation can iterate through results after a successful check'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'the project tracks the Order JSON Schema as order-schema at schemas/order.json',
        () => trackOrderSchema(workspace)
      );
      await When('I run "contractual lint --format json"', () =>
        workspace.run('contractual lint --format json')
      );
      await Then('the command succeeds and prints JSON with a "results" array', () => {
        const field = 'results';

        expect(workspace.result.exitCode).toBe(0);
        const report = JSON.parse(workspace.result.stdout);
        expect(report).toHaveProperty(field);
        expect(Array.isArray(report[field])).toBe(true);
      });
    }
  );

  test(
    ...Scenario('A team can opt its only schema out of linting'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'order-schema at schemas/order.json has "lint: false" in contractual.yaml',
        () => {
          register(workspace.dir, { ...order, lint: false });
        }
      );
      await When('I run "contractual lint --format json"', () =>
        workspace.run('contractual lint --format json')
      );
      await Then('the command succeeds and the JSON report has no results', () => {
        expect(workspace.result.exitCode).toBe(0);
        expect(JSON.parse(workspace.result.stdout).results).toHaveLength(0);
      });
    }
  );

  test(
    ...Scenario('A developer checks just the API in a mixed project'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the project tracks Petstore as api and the Order schema as schema', () => {
        register(workspace.dir, api, { ...order, name: 'schema' });
      });
      await When('I run "contractual lint --contract api --format json"', () =>
        workspace.run('contractual lint --contract api --format json')
      );
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the only JSON result names "api" as its contract', () => {
        const name = 'api';

        const { results } = JSON.parse(workspace.result.stdout);
        expect(results).toHaveLength(1);
        expect(results[0].contract).toBe(name);
      });
    }
  );

  test(
    ...Scenario('A misspelled selection cannot silently pass'),
    async ({ Given, When, Then, workspace }) => {
      await Given('the only registered contract is the Petstore API named api', () => {
        register(workspace.dir, api);
      });
      await When('I run "contractual lint --contract nonexistent"', () =>
        workspace.run('contractual lint --contract nonexistent')
      );
      await Then('the command exits with code 1 and reports "not found"', () => {
        const code = 1;
        const message = 'not found';

        const { exitCode, stdout, stderr } = workspace.result;
        expect(exitCode).toBe(code);
        expect((stdout + stderr).toLowerCase()).toContain(message.toLowerCase());
      });
    }
  );

  test(
    ...Scenario('A project needs at least one contract to lint'),
    async ({ Given, When, Then, workspace }) => {
      await Given('the project has its .contractual directory but an empty contracts list', () =>
        configureNoContracts(workspace)
      );
      await When('I run "contractual lint"', () => workspace.run('contractual lint'));
      await Then(
        'the command exits with code 1 and mentions contracts, validation or invalid input',
        () => {
          const code = 1;

          const { exitCode, stdout, stderr } = workspace.result;
          expect(exitCode).toBe(code);
          expect(stdout + stderr).toMatch(/contracts|validation|invalid/i);
        }
      );
    }
  );

  test.skip(
    ...Scenario('A broken schema should stop the workflow'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'bad-schema at schemas/bad.json declares type "objekt" and gives its id property the numeric type value 123',
        () => {
          setupRepoWithConfig(workspace.dir, [
            { name: 'bad-schema', type: 'json-schema', path: 'schemas/bad.json' },
          ]);
          writeFile(
            workspace.dir,
            'schemas/bad.json',
            JSON.stringify({ type: 'objekt', properties: { id: { type: 123 } } })
          );
        }
      );
      await When('I run "contractual lint"', () => workspace.run('contractual lint'));
      await Then('the command exits with code 1 and reports an error', () => {
        const code = 1;

        const { exitCode, stdout, stderr } = workspace.result;
        expect(exitCode).toBe(code);
        expect(stdout + stderr).toMatch(/error/i);
      });
    }
  );
});
