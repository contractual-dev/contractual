import { Given, Then, expect } from '../support/bdd.js';
import { readFile, setupRepoWithConfig, writeFile } from '../support/helpers.js';
import { saveRelease } from './project-documents.js';

function idType(description: string) {
  return description === 'integer' ? 'integer' : ['integer', 'string'];
}

const pets = { name: 'pets', type: 'openapi', path: 'pets.yaml' };

Given(
  /^POST \/pets uses this OpenAPI 3\.1 schema for its request and response$/,
  ({ workspace }, schema: string) => {
    setupRepoWithConfig(workspace.dir, [pets]);
    saveRelease(workspace.dir, pets.name);
    const content = { 'application/json': { schema: JSON.parse(schema) } };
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
  }
);

Given(
  /^the (request|response) ID changes from (integer|integer or string) to (integer|integer or string)$/,
  ({ workspace }, side: string, before: string, after: string) => {
    const document = JSON.parse(readFile(workspace.dir, pets.path));
    const { post } = document.paths['/pets'];
    const body = side === 'request' ? post.requestBody : post.responses['200'];
    const id = body.content['application/json'].schema.properties.id;
    // Only change the selected use. The other side stays at the background type.
    id.type = idType(before);
    writeFile(workspace.dir, '.contractual/snapshots/pets.yaml', JSON.stringify(document));
    id.type = idType(after);
    writeFile(workspace.dir, pets.path, JSON.stringify(document));
  }
);

Then(
  /^the only finding is a (breaking|non-breaking) "(type-widened|type-narrowed)" on the (request|response) ID$/,
  ({ workspace }, severity: string, category: string, side: string) => {
    const segment = side === 'request' ? 'requestBody' : 'responses/200';
    const path = '/paths/~1pets/post/' + segment + '/content/schema/properties/id/type';
    const breaking = severity === 'breaking' ? 1 : 0;
    expect(JSON.parse(workspace.result.stdout).results).toMatchObject([
      {
        contract: pets.name,
        changes: [{ path, severity, category }],
        summary: { breaking, nonBreaking: 1 - breaking, patch: 0, unknown: 0 },
      },
    ]);
  }
);
