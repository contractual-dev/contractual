import { Given, Then, expect } from '../support/bdd.js';
import { fileExists } from '../support/helpers.js';
import {
  compareWithRelease,
  order,
  petstore,
  petstoreFile,
  register,
} from './project-documents.js';

Given('this directory has no contractual.yaml', ({ workspace }) => {
  expect(fileExists(workspace.dir, 'contractual.yaml')).toBe(false);
});

Given('the project tracks the original Order schema without a snapshot', ({ workspace }) => {
  register(workspace.dir, order);
});

Given(
  'petstore-api at specs\\/petstore.yaml has lost \\/pet\\/findByTags since its 1.0.0 snapshot',
  ({ workspace }) => {
    compareWithRelease(
      workspace.dir,
      { ...petstore, name: 'petstore-api' },
      petstoreFile,
      'openapi/petstore-breaking-endpoint-removed.yaml'
    );
  }
);

Then(
  'the command fails and mentions initialization, configuration or a missing file',
  ({ workspace }) => {
    const { exitCode, stdout, stderr } = workspace.result;
    expect(exitCode).toBeGreaterThan(0);
    expect(stdout + stderr).toMatch(/init|config|not found/i);
  }
);

Then(
  'the command succeeds and mentions no changes, a first version or a missing snapshot',
  ({ workspace }) => {
    expect(workspace.result.exitCode).toBe(0);
    expect(workspace.result.stdout).toMatch(/no changes|first version|no snapshot/i);
  }
);

Then('the command fails and the output includes "not found" or "nonexistent"', ({ workspace }) => {
  const { exitCode, stdout, stderr } = workspace.result;
  expect(exitCode).toBeGreaterThan(0);
  expect(stdout + stderr).toMatch(/not found|nonexistent/i);
});

Then(
  'the command succeeds and the output names {string} and mentions {string}',
  ({ workspace }, name: string, word: string) => {
    expect(workspace.result.exitCode).toBe(0);
    expect(workspace.result.stdout.toLowerCase()).toContain(name.toLowerCase());
    expect(workspace.result.stdout.toLowerCase()).toContain(word.toLowerCase());
  }
);
