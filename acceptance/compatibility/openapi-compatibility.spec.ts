import { Feature } from '../mapper/mapper.js';
import { saveRelease } from '../steps/project-documents.js';
import { expect, test as base } from '../support/bdd.js';
import { readFile, setupRepoWithConfig, writeFile } from '../support/helpers.js';

const pets = { name: 'pets', type: 'openapi', path: 'pets.yaml' };

function idType(description: string) {
  if (description === 'integer') return 'integer';
  if (description === 'integer or string') return ['integer', 'string'];
  throw Error('Unexpected ID type: ' + description);
}

Feature(
  base,
  'acceptance/features/openapi-compatibility.feature',
  ({ test, Rule, Background, Examples }) => {
    Background(async ({ Given, workspace }) => {
      await Given('POST /pets uses this OpenAPI 3.1 schema for its request and response', (input) => {
        setupRepoWithConfig(workspace.dir, [pets]);
        saveRelease(workspace.dir, pets.name);
        const content = { 'application/json': { schema: JSON.parse(input.docString) } };
        const post = {
          requestBody: { required: true, content },
          responses: { '200': { description: 'OK', content } },
        };
        const document = {
          openapi: '3.1.0',
          info: { title: 'Pets', version: '1.0.0' },
          paths: { '/pets': { post } },
        };
        writeFile(workspace.dir, pets.path, JSON.stringify(document));
      });
    });

    function compare(side: 'request' | 'response') {
      for (const example of Examples(`The server <edit> the ${side} ID type`)) {
        test(...example, async ({ Given, When, Then, And, row, workspace }) => {
          await Given(`the ${side} ID changes from ${row.before} to ${row.after}`, () => {
            const document = JSON.parse(readFile(workspace.dir, pets.path));
            const { post } = document.paths['/pets'];
            const body = side === 'request' ? post.requestBody : post.responses['200'];
            const id = body.content['application/json'].schema.properties.id;
            id.type = idType(row.before);
            writeFile(workspace.dir, '.contractual/snapshots/pets.yaml', JSON.stringify(document));
            id.type = idType(row.after);
            writeFile(workspace.dir, pets.path, JSON.stringify(document));
          });
          const result = await When('I run "contractual breaking --format json"', () =>
            workspace.run('contractual breaking --format json')
          );
          await Then(
            `the command exits with code ${row.exit} and reports hasBreaking as ${row.breaks}`,
            () => {
              expect(result.exitCode, result.stderr).toBe(Number(row.exit));
              expect(JSON.parse(result.stdout).hasBreaking).toBe(row.breaks === 'true');
            }
          );
          await And(
            `the only finding is a ${row.severity} "${row.category}" on the ${side} ID`,
            () => {
              const segment = side === 'request' ? 'requestBody' : 'responses/200';
              const path = `/paths/~1pets/post/${segment}/content/application~1json/schema/properties/id/type`;
              const breaking = row.severity === 'breaking' ? 1 : 0;
              expect(JSON.parse(result.stdout).results).toMatchObject([
                {
                  contract: pets.name,
                  changes: [{ path, severity: row.severity, category: row.category }],
                  summary: { breaking, nonBreaking: 1 - breaking, patch: 0, unknown: 0 },
                },
              ]);
            }
          );
          await And(`the first result suggests a "${row.bump}" version bump`, () =>
            expect(JSON.parse(result.stdout).results[0].suggestedBump).toBe(row.bump)
          );
        });
      }
    }

    Rule('A server must accept every ID that a client could send before', () => compare('request'));
    Rule('The server must only return IDs that existing clients can read', () => compare('response'));
  }
);
