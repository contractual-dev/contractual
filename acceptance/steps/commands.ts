import { readdirSync } from 'node:fs';
import { Given, When, Then, expect } from '../support/bdd.js';

Given('I am in an empty directory', ({ workspace }) => {
  expect(readdirSync(workspace.dir)).toEqual([]);
});

When('I run {string}', ({ workspace }, command: string) => {
  workspace.run(command);
});

Then('the command succeeds', ({ workspace }) => {
  expect(workspace.result.exitCode, workspace.result.stderr).toBe(0);
});

Then('the command exits with code {int}', ({ workspace }, status: number) => {
  expect(workspace.result.exitCode, workspace.result.stderr).toBe(status);
});

Then('the command fails', ({ workspace }) => {
  expect(workspace.result.exitCode).not.toBe(0);
});
