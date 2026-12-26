import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectExitCode,
  setupBothSnapshots,
  removeOrderEmail,
  expectBreakingReport,
} from './contract-checks.js';
import { setupRepoWithConfig, writeFile, fileExists } from '../support/helpers.js';
import {
  editOrder,
  fixture,
  proposal,
  propose,
  record,
  schema,
  schemas,
  versions,
} from '../support/review.js';
import { petstore, petstoreFile, orderFile, register } from '../steps/project-documents.js';

const api = { ...petstore, name: 'petstore-api' };

function expectLintCount(workspace: Workspace, count: string) {
  expect(JSON.parse(workspace.result.stdout).results).toHaveLength(count === 'two' ? 2 : 3);
}

function expectLintErrors(workspace: Workspace, name: string) {
  const report = JSON.parse(workspace.result.stdout);
  const result = report.results.find((entry: { contract: string }) => entry.contract === name);
  expect(result.errors.length).toBeGreaterThan(0);
}

function expectOrderBreaking(workspace: Workspace) {
  const { results } = JSON.parse(workspace.result.stdout);
  const order = results.find((entry: { contract: string }) => entry.contract === 'order-schema');
  expect(order.summary.breaking).toBeGreaterThan(0);
}

Feature(base, 'acceptance/features/review-multiple-contracts.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Take stock of a project that uses two contract formats'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the project tracks these contracts', (table) => {
        const rows = table.hashes();
        register(
          workspace.dir,
          ...rows.map((row) => (row.format === 'openapi' ? api : schema(row.contract)))
        );
        record(workspace.dir, Object.fromEntries(rows.map((row) => [row.contract, row.version])));
      });
      await When('I run "contractual status"', () => workspace.run('contractual status'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('I see all three contracts with their formats and recorded versions', () => {
        for (const text of [
          'petstore-api',
          'openapi',
          '1.2.0',
          'order-schema',
          'json-schema',
          '2.0.0',
          'user-schema',
          '1.0.5',
        ]) {
          expect(workspace.result.stdout).toContain(text);
        }
      });
    }
  );

  test(
    ...Scenario('A Petstore lint failure still leaves a report covering both schemas'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('the project includes the Petstore OpenAPI document as petstore-api', () => {
        setupRepoWithConfig(workspace.dir, [api, schema('order-schema'), schema('user-schema')]);
        fixture(workspace.dir, petstoreFile, api.path);
      });
      await And('order-schema and user-schema are valid JSON Schemas', () => {
        editOrder(workspace.dir, 'base');
        fixture(workspace.dir, orderFile, 'schemas/user.json');
      });
      await When('I run "contractual lint --format json"', () =>
        workspace.run('contractual lint --format json')
      );
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the JSON lint report covers three contracts', () =>
        expectLintCount(workspace, 'three')
      );
      await And('it lists errors for petstore-api', () =>
        expectLintErrors(workspace, 'petstore-api')
      );
    }
  );

  test(
    ...Scenario('Identify an invalid schema among contracts with different lint settings'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('valid-api opts out of linting and another-valid is a valid JSON Schema', () => {
        setupRepoWithConfig(workspace.dir, [
          { name: 'valid-api', type: 'openapi', path: 'specs/valid.yaml', lint: false },
          schema('invalid-schema'),
          schema('another-valid', 'valid'),
        ]);
        fixture(workspace.dir, petstoreFile, 'specs/valid.yaml');
        fixture(workspace.dir, orderFile, 'schemas/valid.json');
      });
      await And(
        'invalid-schema declares its type as "objekt" and the type of id as the number 123',
        () => {
          const type = 'objekt';
          const idType = 123;

          writeFile(
            workspace.dir,
            'schemas/invalid.json',
            JSON.stringify({ type, properties: { id: { type: idType } } })
          );
        }
      );
      await When('I run "contractual lint --format json"', () =>
        workspace.run('contractual lint --format json')
      );
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the JSON lint report covers two contracts', () =>
        expectLintCount(workspace, 'two')
      );
      await And('it lists errors for invalid-schema', () =>
        expectLintErrors(workspace, 'invalid-schema')
      );
    }
  );

  test(
    ...Scenario('A field removal breaks orders but leaves users unaffected'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('order-schema and user-schema each have a 1.0.0 snapshot', () =>
        setupBothSnapshots(workspace)
      );
      await And('I have removed customer_email only from order-schema', () =>
        removeOrderEmail(workspace)
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the JSON report marks hasBreaking as true', () => expectBreakingReport(workspace));
      await And('the report covers both contracts', () => {
        expect(JSON.parse(workspace.result.stdout).results).toHaveLength(2);
      });
      await And('order-schema has at least one breaking change', () =>
        expectOrderBreaking(workspace)
      );
      await And('user-schema has zero breaking and zero non-breaking changes', () => {
        const { results } = JSON.parse(workspace.result.stdout);
        const user = results.find(
          (entry: { contract: string }) => entry.contract === 'user-schema'
        );
        expect(user.summary.breaking).toBe(0);
        expect(user.summary.nonBreaking).toBe(0);
      });
    }
  );

  test(
    ...Scenario('Narrow a failing review to the contract I own'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('petstore-api lost GET /pet/findByTags since its 1.0.0 snapshot', () => {
        setupRepoWithConfig(workspace.dir, [api, schema('order-schema')]);
        fixture(workspace.dir, petstoreFile, '.contractual/snapshots/petstore-api.yaml');
        fixture(workspace.dir, 'openapi/petstore-breaking-endpoint-removed.yaml', api.path);
      });
      await And('order-schema lost customer_email since its 1.0.0 snapshot', () => {
        fixture(workspace.dir, orderFile, '.contractual/snapshots/order-schema.json');
        editOrder(workspace.dir, 'field-removed');
        record(workspace.dir, { 'petstore-api': '1.0.0', 'order-schema': '1.0.0' });
      });
      await When('I run "contractual breaking --contract order-schema --format json"', () =>
        workspace.run('contractual breaking --contract order-schema --format json')
      );
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the only JSON comparison is for order-schema', () => {
        const { results } = JSON.parse(workspace.result.stdout);
        expect(results).toHaveLength(1);
        expect(results[0].contract).toBe('order-schema');
      });
      await And('order-schema has at least one breaking change', () =>
        expectOrderBreaking(workspace)
      );
    }
  );

  test(
    ...Scenario('An unchanged user schema needs no release proposal'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('order-schema and user-schema each have a 1.0.0 snapshot', () =>
        setupBothSnapshots(workspace)
      );
      await And('I have added optional tracking_number only to order-schema', () =>
        editOrder(workspace.dir, 'optional-field-added')
      );
      await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the generated Markdown changeset names order-schema and omits user-schema', () => {
        const markdown = proposal(workspace.dir);
        expect(markdown).toContain('order-schema');
        expect(markdown).not.toContain('user-schema');
      });
    }
  );

  test(
    ...Scenario('Finish both parts of a shared proposal'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'one changeset requests a major release of order-schema from 2.0.0 and a patch for user-schema from 1.0.5',
        () => {
          schemas(workspace.dir, { 'order-schema': '2.0.0', 'user-schema': '1.0.5' });
          workspace.review.sharedFile = 'changeset-' + Date.now() + '.md';
          propose(
            workspace.dir,
            workspace.review.sharedFile,
            { 'order-schema': 'major', 'user-schema': 'patch' },
            '\nMultiple contracts bumped independently'
          );
        }
      );
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('order-schema is recorded at 3.0.0 and user-schema at 1.0.6', () => {
        const current = versions(workspace.dir);
        expect(current['order-schema'].version).toBe('3.0.0');
        expect(current['user-schema'].version).toBe('1.0.6');
      });
      await And('both schemas have JSON snapshots', () => {
        expect(fileExists(workspace.dir, '.contractual/snapshots/order-schema.json')).toBe(true);
        expect(fileExists(workspace.dir, '.contractual/snapshots/user-schema.json')).toBe(true);
      });
      await And('the shared changeset is no longer pending', () => {
        expect(workspace.review.sharedFile).toBeDefined();
        expect(
          fileExists(workspace.dir, '.contractual/changesets/' + workspace.review.sharedFile)
        ).toBe(false);
      });
    }
  );
});
