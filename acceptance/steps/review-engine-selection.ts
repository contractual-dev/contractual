import { Given, Then, expect } from '../support/bdd.js';
import { fileExists, setupRepoWithConfig, writeFile } from '../support/helpers.js';
import { fixture } from '../support/review.js';
import { compareWithRelease, petstore, petstoreFile, register } from './project-documents.js';

Given(/^Petstore uses a lint script with the \{spec\} placeholder$/, ({ workspace }) => {
  register(workspace.dir, {
    ...petstore,
    lint: 'bash ' + workspace.dir + '/custom-lint.sh {spec}',
  });
});
Given('the script creates lint-marker.txt when it runs', ({ workspace: { dir } }) => {
  writeFile(
    dir,
    'custom-lint.sh',
    '#!/bin/bash\necho "Custom lint executed for: $1"\ntouch "' +
      dir +
      '/lint-marker.txt"\nexit 0\n'
  );
});
Then('I find {word} in the project', ({ workspace }, file) =>
  expect(fileExists(workspace.dir, file)).toBe(true)
);

Given(/^Petstore has gained GET \/pet\/health since its 1\.0\.0 snapshot$/, ({ workspace }) => {
  compareWithRelease(
    workspace.dir,
    petstore,
    petstoreFile,
    'openapi/petstore-nonbreaking-endpoint-added.yaml'
  );
});
Given(
  /^its comparison script takes \{old\} and \{new\} and creates breaking-marker\.txt when it runs$/,
  ({ workspace: { dir } }) => {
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
Given(
  /^Petstore has a passing lint command with \{spec\} and uses the default comparison$/,
  ({ workspace }) => {
    register(workspace.dir, { ...petstore, lint: 'echo "Custom lint for {spec}" && exit 0' });
  }
);
Given(
  /^Petstore sets its lint command to "exit 1" without a \{spec\} placeholder$/,
  ({ workspace }) => {
    register(workspace.dir, { ...petstore, lint: 'exit 1' });
  }
);
Then('the lint report mentions an error', ({ workspace }) =>
  expect(workspace.result.stdout).toMatch(/error/i)
);
Given('Petstore matches its 1.0.0 snapshot', ({ workspace }) => {
  compareWithRelease(workspace.dir, petstore, petstoreFile, petstoreFile);
});
Given(
  /^its comparison command would report a breaking change and exit 1 but takes neither \{old\} nor \{new\}$/,
  ({ workspace }) => {
    setupRepoWithConfig(workspace.dir, [
      { ...petstore, breaking: 'echo "Breaking change detected" && exit 1' },
    ]);
  }
);

Given('linting is disabled for Petstore', ({ workspace }) =>
  register(workspace.dir, { ...petstore, lint: false })
);
Given('bad-spec is an invalid OpenAPI document with linting disabled', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [
    { name: 'bad-spec', type: 'openapi', path: 'specs/bad.yaml', lint: false },
  ]);
  writeFile(
    workspace.dir,
    'specs/bad.yaml',
    'openapi: 3.0.0\ninfo:\n  title: Invalid\n  # Missing version field - normally invalid\npaths: []  # paths should be object, not array\n'
  );
});
Then('the JSON lint report has no results', ({ workspace }) =>
  expect(JSON.parse(workspace.result.stdout).results).toHaveLength(0)
);
Then('the error count is zero', ({ workspace }) =>
  expect(JSON.parse(workspace.result.stdout).errors).toBe(0)
);
Given('api-v1 and api-v2 contain the same Petstore document', ({ workspace }) => {
  for (const name of ['api-v1', 'api-v2'])
    fixture(workspace.dir, petstoreFile, 'specs/' + name + '.yaml');
});
Given(
  'api-v1 opts out of linting and compatibility checks while api-v2 keeps the defaults',
  ({ workspace }) => {
    setupRepoWithConfig(workspace.dir, [
      { name: 'api-v1', type: 'openapi', path: 'specs/api-v1.yaml', lint: false, breaking: false },
      { name: 'api-v2', type: 'openapi', path: 'specs/api-v2.yaml' },
    ]);
  }
);
Then('api-v2 is the only contract in the JSON lint report', ({ workspace }) => {
  const { results } = JSON.parse(workspace.result.stdout);
  expect(results).toHaveLength(1);
  expect(results[0].contract).toBe('api-v2');
});
Then('the report counts at least one error', ({ workspace }) =>
  expect(JSON.parse(workspace.result.stdout).errors).toBeGreaterThan(0)
);
Given(/^Petstore lost GET \/pet\/findByTags since its 1\.0\.0 snapshot$/, ({ workspace }) => {
  compareWithRelease(
    workspace.dir,
    petstore,
    petstoreFile,
    'openapi/petstore-breaking-endpoint-removed.yaml'
  );
});
Given('compatibility checks are disabled for Petstore', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [{ ...petstore, breaking: false }]);
});
Given(
  'events is recorded at 1.0.0 and both the contract and snapshot use AsyncAPI 3.0.0',
  ({ workspace: { dir } }) => {
    writeFile(
      dir,
      'contractual.yaml',
      'contracts:\n  - name: events\n    type: asyncapi\n    path: events.yaml\n'
    );
    writeFile(dir, 'events.yaml', 'asyncapi: 3.0.0\ninfo:\n  title: Events\n  version: 1.0.0\n');
    writeFile(dir, '.contractual/versions.json', '{"events":{"version":"1.0.0"}}');
    writeFile(dir, '.contractual/snapshots/events.yaml', 'asyncapi: 3.0.0\n');
  }
);
