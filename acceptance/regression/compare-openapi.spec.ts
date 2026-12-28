import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectExitCode,
  expectMessage,
  expectChangesetCreated,
  runWithTimeout,
} from './contract-checks.js';
import { compareWithRelease, petstore, petstoreFile } from '../steps/project-documents.js';

const proposals: Record<string, Record<string, string>> = {
  '3.0': {
    'removes /pet/findByTags': 'petstore-breaking-endpoint-removed',
    'adds GET /pet/health': 'petstore-nonbreaking-endpoint-added',
    'changes Order.id from integer to text': 'petstore-breaking-type-changed',
    'rewrites the service description': 'petstore-nonbreaking-description',
    'matches the saved API': 'petstore-identical',
  },
  '3.1': {
    'removes /pets/{petId}': 'petstore-31-breaking-endpoint-removed',
    'stops returning null in Pet.tag': 'petstore-31-breaking-type-narrowed',
    'requires the new apiKey query parameter': 'petstore-31-breaking-required-param',
    'matches the saved API': 'petstore-31-base',
    'returns an integer or string for Pet.id': 'petstore-31-nonbreaking-type-widened',
    'adds the optional offset query parameter': 'petstore-31-nonbreaking-optional-param',
    'revises summaries and operation text': 'petstore-31-description-changed',
  },
};

const circular = { name: 'circular-api', type: 'openapi', path: 'specs/api.yaml' };

const recursiveSchema = 'openapi/circular-refs-base.yaml';

function petstoreChanges(stdout: string): { category: string; message: string }[] {
  return JSON.parse(stdout).contracts?.petstore?.changes ?? [];
}

function proposePetstoreChange(workspace: Workspace, format: string, edit: string) {
  const current = proposals[format][edit];
  if (!current) throw new Error('Missing OpenAPI ' + format + ' example for ' + edit);
  const saved = format === '3.0' ? petstoreFile : 'openapi/petstore-31-base.yaml';
  compareWithRelease(workspace.dir, petstore, saved, 'openapi/' + current + '.yaml');
}

function expectBreakingFlag(workspace: Workspace, expected: string) {
  expect(JSON.parse(workspace.result.stdout).hasBreaking).toBe(expected === 'true');
}

function expectNoDifference(workspace: Workspace) {
  expect(workspace.result.stdout).toMatch(/no.*change|no breaking|identical/i);
}

Feature(base, 'acceptance/features/compare-openapi.feature', ({ test, Scenario, Examples }) => {
  for (const example of Examples('Existing clients rely on <promise>')) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(`the OpenAPI ${row.format} Petstore proposal ${row.edit}`, () =>
        proposePetstoreChange(workspace, row.format, row.edit)
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the terminal output mentions "breaking"', () =>
        expectMessage(workspace, 'breaking')
      );
    });
  }

  for (const example of Examples(
    'Automation can identify the API that lost a route in OpenAPI <format>'
  )) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(`the OpenAPI ${row.format} Petstore proposal removes ${row.route}`, () =>
        proposePetstoreChange(workspace, row.format, `removes ${row.route}`)
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the JSON report sets hasBreaking to true', () =>
        expectBreakingFlag(workspace, 'true')
      );
      await And('the results array is nonempty and names "petstore" in its first entry', () => {
        const name = 'petstore';

        const { results } = JSON.parse(workspace.result.stdout);
        expect(Array.isArray(results)).toBe(true);
        expect(results.length).toBeGreaterThan(0);
        expect(results[0]).toHaveProperty('contract', name);
      });
    });
  }

  for (const example of Examples('A clean checkout passes with OpenAPI <format>')) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(`the OpenAPI ${row.format} Petstore proposal matches the saved API`, () =>
        proposePetstoreChange(workspace, row.format, 'matches the saved API')
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the output indicates no changes, no breaks or identical documents', () =>
        expectNoDifference(workspace)
      );
    });
  }

  test(
    ...Scenario('A new health endpoint leaves existing routes usable'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the OpenAPI 3.0 Petstore proposal adds GET /pet/health', () =>
        proposePetstoreChange(workspace, '3.0', 'adds GET /pet/health')
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the output describes a non-breaking change, a minor release or no breaks', () => {
        expect(workspace.result.stdout).toMatch(/non-breaking|minor|no breaking/i);
      });
    }
  );

  for (const example of Examples(
    'Changing the response type of <field> calls for a <bump> release'
  )) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(`the OpenAPI 3.1 Petstore proposal ${row.edit}`, () =>
        proposePetstoreChange(workspace, '3.1', row.edit)
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then(
        `the command exits with code ${row.exit} and reports hasBreaking as ${row.breaks}`,
        () => {
          expectExitCode(workspace, Number(row.exit));
          expectBreakingFlag(workspace, row.breaks);
        }
      );
      await And(`the first result suggests a "${row.bump}" version bump`, () => {
        expect(JSON.parse(workspace.result.stdout).results[0].suggestedBump).toBe(row.bump);
      });
      await And(
        `these responses each report a ${row.severity} "${row.category}" for "${row.field}"`,
        (table) => {
          const responses = table.hashes();
          expect(responses).toEqual([
            { method: 'GET', route: '/pets', status: '200' },
            { method: 'POST', route: '/pets', status: '201' },
            { method: 'GET', route: '/pets/{petId}', status: '200' },
          ]);
          const { results } = JSON.parse(workspace.result.stdout);
          expect(results).toMatchObject([{ contract: petstore.name }]);
          expect(results[0].changes).toHaveLength(responses.length);
          const field = row.field.split('.')[1];
          for (const { method, route, status } of responses) {
            const operation = '/paths/' + route.replaceAll('/', '~1') + '/' + method.toLowerCase();
            const items = route === '/pets' && method === 'GET' ? '/items' : '';
            const path = `${operation}/responses/${status}/content/application~1json/schema${items}/properties/${field}/type`;
            expect(results[0].changes).toContainEqual(
              expect.objectContaining({ path, severity: row.severity, category: row.category })
            );
          }
        }
      );
    });
  }

  test(
    ...Scenario('Callers can continue listing pets without pagination'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'the OpenAPI 3.1 Petstore proposal adds the optional offset query parameter',
        () => proposePetstoreChange(workspace, '3.1', 'adds the optional offset query parameter')
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds', () => expectSuccess(workspace));
    }
  );

  for (const example of Examples(
    'Making goals optional in the <side> calls for a <bump> release'
  )) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(
        `POST /agents previously required goals in both directions and now makes it optional in the ${row.side}`,
        () => {
          const side = row.side;

          const agents = { name: 'agents', type: 'openapi', path: 'specs/agents.yaml' };
          compareWithRelease(
            workspace.dir,
            agents,
            'openapi/required-properties-base.yaml',
            'openapi/' + side + '-goals-optional.yaml'
          );
        }
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then(`the command exits with code ${row.code}`, () =>
        expectExitCode(workspace, Number(row.code))
      );
      await And(`the JSON report sets hasBreaking to ${row.breaks}`, () =>
        expectBreakingFlag(workspace, row.breaks)
      );
      await And(`the first result suggests a "${row.bump}" version bump`, () => {
        const bump = row.bump;

        expect(JSON.parse(workspace.result.stdout).results[0].suggestedBump).toBe(bump);
      });
    });
  }

  test(
    ...Scenario('Following a category back to its parent terminates'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the saved and proposed circular-api documents both describe the same recursive categories and nodes',
        () => {
          compareWithRelease(workspace.dir, circular, recursiveSchema, recursiveSchema);
        }
      );
      await When('I run "contractual breaking" with a 10 second timeout', () =>
        runWithTimeout(workspace, 'contractual breaking', 10)
      );
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the output indicates no changes, no breaks or identical documents', () =>
        expectNoDifference(workspace)
      );
    }
  );

  test(
    ...Scenario('A category identifier changes inside a recursive definition'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the circular-api proposal changes Category.id from integer to string while keeping the recursive links',
        () => {
          compareWithRelease(
            workspace.dir,
            circular,
            recursiveSchema,
            'openapi/circular-refs-breaking.yaml'
          );
        }
      );
      await When('I run "contractual breaking" with a 10 second timeout', () =>
        runWithTimeout(workspace, 'contractual breaking', 10)
      );
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('the terminal output mentions "breaking"', () =>
        expectMessage(workspace, 'breaking')
      );
    }
  );

  for (const example of Examples(
    'A reviewer can tell what was added from the <category> message'
  )) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(`the OpenAPI ${row.format} Petstore proposal ${row.edit}`, () =>
        proposePetstoreChange(workspace, row.format, row.edit)
      );
      await When('I run "contractual diff --format json"', () =>
        workspace.run('contractual diff --format json')
      );
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And(
        `the Petstore "${row.category}" message includes "${row.phrase}" and excludes "Unknown change"`,
        () => {
          const category = row.category;
          const phrase = row.phrase;
          const excluded = 'Unknown change';

          const change = petstoreChanges(workspace.result.stdout).find(
            (item) => item.category === category
          );
          expect(change).toBeDefined();
          expect(change!.message.toLowerCase()).toContain(phrase.toLowerCase());
          expect(change!.message.toLowerCase()).not.toContain(excluded.toLowerCase());
        }
      );
    });
  }

  test(
    ...Scenario('Reviewers see route text without JSON Pointer escapes'),
    async ({ Given, When, Then, workspace }) => {
      await Given('the OpenAPI 3.0 Petstore proposal removes /pet/findByTags', () =>
        proposePetstoreChange(workspace, '3.0', 'removes /pet/findByTags')
      );
      await When('I run "contractual diff --format json"', () =>
        workspace.run('contractual diff --format json')
      );
      await Then(
        'the command succeeds and the Petstore change messages omit both "~1" and "~0"',
        () => {
          const slash = '~1';
          const tilde = '~0';

          expect(workspace.result.exitCode).toBe(0);
          const changes = petstoreChanges(workspace.result.stdout);
          expect(changes.length).toBeGreaterThan(0);
          for (const { message } of changes) {
            expect(message).not.toContain(slash);
            expect(message).not.toContain(tilde);
          }
        }
      );
    }
  );

  for (const example of Examples(
    'Documentation edits leave the OpenAPI <format> compatibility check green'
  )) {
    test(...example, async ({ Given, When, Then, row, workspace }) => {
      await Given(`the OpenAPI ${row.format} Petstore proposal ${row.edit}`, () =>
        proposePetstoreChange(workspace, row.format, row.edit)
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds', () => expectSuccess(workspace));
    });
  }

  test(
    ...Scenario('Review a documentation edit in the terminal'),
    async ({ Given, When, Then, workspace }) => {
      await Given('the OpenAPI 3.1 Petstore proposal revises summaries and operation text', () =>
        proposePetstoreChange(workspace, '3.1', 'revises summaries and operation text')
      );
      await When('I run "contractual diff"', () => workspace.run('contractual diff'));
      await Then(
        'the command succeeds and the output mentions a change, patch or description',
        () => {
          expect(workspace.result.exitCode).toBe(0);
          expect(workspace.result.stdout).toMatch(/change|patch|description/i);
        }
      );
    }
  );

  test(
    ...Scenario('The JSON report explains documentation edits'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the OpenAPI 3.1 Petstore proposal revises summaries and operation text', () =>
        proposePetstoreChange(workspace, '3.1', 'revises summaries and operation text')
      );
      await When('I run "contractual diff --format json"', () =>
        workspace.run('contractual diff --format json')
      );
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('Petstore has at least one change and no message says "Unknown change"', () => {
        const excluded = 'Unknown change';

        const changes = petstoreChanges(workspace.result.stdout);
        expect(changes.length).toBeGreaterThan(0);
        for (const { message } of changes)
          expect(message.toLowerCase()).not.toContain(excluded.toLowerCase());
      });
    }
  );

  test(
    ...Scenario('Prepare the documentation change for release'),
    async ({ Given, When, Then, workspace }) => {
      await Given('the OpenAPI 3.1 Petstore proposal revises summaries and operation text', () =>
        proposePetstoreChange(workspace, '3.1', 'revises summaries and operation text')
      );
      await When('I run "contractual changeset"', () => workspace.run('contractual changeset'));
      await Then('the command succeeds and reports that it created a changeset', () =>
        expectChangesetCreated(workspace)
      );
    }
  );
});
