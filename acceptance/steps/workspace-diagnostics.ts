import { chmodSync } from 'node:fs';
import path from 'node:path';
import { Given, When, Then, expect } from '../support/bdd.js';
import { copyFixture, fileExists, setupRepoWithConfig, writeFile } from '../support/helpers.js';
import { compareWithRelease, petstore, petstoreFile, register } from './project-documents.js';

const missing = { ...petstore, name: 'missing-api', path: 'specs/nonexistent.yaml' };

Given(
  'the second contract in contractual.yaml has an unclosed bracket in its type',
  ({ workspace }) => {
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

Given('contractual.yaml sets contracts to the string {string}', ({ workspace }, value: string) => {
  writeFile(workspace.dir, 'contractual.yaml', 'contracts: ' + JSON.stringify(value) + '\n');
});

Given('contractual.yaml contains no text', ({ workspace }) => {
  writeFile(workspace.dir, 'contractual.yaml', '');
});

Given('missing-api points at the absent specs\\/nonexistent.yaml', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [missing]);
});

Given(
  'missing-api points at the absent specs\\/nonexistent.yaml but has a Petstore snapshot at 1.0.0',
  ({ workspace }) => {
    compareWithRelease(workspace.dir, missing, petstoreFile);
  }
);

Given(
  'valid-api points at a Petstore document and missing-api points at the absent specs\\/nonexistent.yaml',
  ({ workspace }) => {
    const valid = { ...petstore, name: 'valid-api', path: 'specs/valid.yaml' };
    setupRepoWithConfig(workspace.dir, [valid, missing]);
    copyFixture(petstoreFile, path.join(workspace.dir, valid.path));
  }
);

Given(
  'the file system allows me to remove all permissions from specs\\/petstore.yaml in a Petstore project',
  ({ workspace }) => {
    register(workspace.dir, petstore);
    chmodSync(path.join(workspace.dir, petstore.path), 0);
  }
);

Given('the Petstore project has invalid JSON in .contractual\\/versions.json', ({ workspace }) => {
  register(workspace.dir, petstore);
  writeFile(workspace.dir, '.contractual/versions.json', '{ this is not valid json }}}');
});

Given('the Petstore project has a JSON array in .contractual\\/versions.json', ({ workspace }) => {
  register(workspace.dir, petstore);
  writeFile(workspace.dir, '.contractual/versions.json', JSON.stringify(['not', 'an', 'object']));
});

Given('the project tracks Petstore without a snapshot', ({ workspace }) => {
  register(workspace.dir, petstore);
});

Given(
  'the Petstore project has a minor changeset for the unregistered {string}',
  ({ workspace }, name: string) => {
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

Given('valid-change.md requests a patch for the registered Petstore API', ({ workspace }) => {
  register(workspace.dir, petstore);
  writeFile(
    workspace.dir,
    '.contractual/changesets/valid-change.md',
    '---\n"petstore": patch\n---\nA valid change\n'
  );
});

Given('orphan-change.md requests a major version of unregistered ghost-api', ({ workspace }) => {
  writeFile(
    workspace.dir,
    '.contractual/changesets/orphan-change.md',
    '---\n"ghost-api": major\n---\nThis references a non-existent contract\n'
  );
});

Given(
  'the Petstore document at {string} is registered as {string} with lint disabled',
  ({ workspace }, file: string, name: string) => {
    register(workspace.dir, { ...petstore, name, path: file, lint: false });
  }
);

Given('the Petstore project has disabled lint and compatibility checks', ({ workspace }) => {
  register(workspace.dir, { ...petstore, lint: false, breaking: false });
});

When(
  'I run {string}, {string} and {string} in that checkout',
  ({ workspace }, lint: string, status: string, breaking: string) => {
    workspace.state.exitCodes = [lint, status, breaking].map(
      (command) => workspace.run(command).exitCode
    );
  }
);

Then('all three commands exit successfully', ({ workspace }) => {
  expect(workspace.state.exitCodes).toEqual([0, 0, 0]);
});

Then(
  'the output mentions {string}, {string} or {string}',
  ({ workspace }, one: string, two: string, three: string) => {
    const text = (workspace.result.stdout + workspace.result.stderr).toLowerCase();
    expect([one, two, three].some((term) => text.includes(term.toLowerCase()))).toBe(true);
  }
);

Then('the output mentions parsing, YAML, syntax or invalid input', ({ workspace }) => {
  expect(workspace.result.stdout + workspace.result.stderr).toMatch(/parse|yaml|syntax|invalid/i);
});

Then('the output mentions invalid input, an error or an array', ({ workspace }) => {
  expect(workspace.result.stdout + workspace.result.stderr).toMatch(/invalid|error|array/i);
});

Then('the output mentions empty or invalid input or an error', ({ workspace }) => {
  expect(workspace.result.stdout + workspace.result.stderr).toMatch(/empty|invalid|error/i);
});

Then('the output mentions invalid input, an error, a contract or minItems', ({ workspace }) => {
  expect(workspace.result.stdout + workspace.result.stderr).toMatch(
    /invalid|error|contract|minItems/i
  );
});

Then('the output includes a warning, a missing file message or ENOENT', ({ workspace }) => {
  expect(workspace.result.stdout + workspace.result.stderr).toMatch(
    /warning|not found|no such file|ENOENT/i
  );
});

Then(
  'the output mentions a warning, missing input, failure, an error or no contracts',
  ({ workspace }) => {
    expect(workspace.result.stdout + workspace.result.stderr).toMatch(
      /warning|not found|failed|error|no contracts/i
    );
  }
);

Then('the output mentions permissions, EACCES, denied access or an error', ({ workspace }) => {
  expect(workspace.result.stdout + workspace.result.stderr).toMatch(
    /permission|EACCES|denied|error/i
  );
});

Then('the command succeeds and shows "unreleased" or "0.0.0"', ({ workspace }) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout).toMatch(/unreleased|0\.0\.0/i);
});

Then('the command succeeds and mentions a changeset or pending work', ({ workspace }) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout).toMatch(/changeset|pending/i);
});

Then('standard error names {string}', ({ workspace }, name: string) => {
  expect(workspace.result.stderr).toContain(name);
});

Then(
  'both valid-change.md and orphan-change.md remain in .contractual\\/changesets',
  ({ workspace }) => {
    for (const name of ['valid-change.md', 'orphan-change.md'])
      expect(fileExists(workspace.dir, '.contractual/changesets/' + name)).toBe(true);
  }
);
