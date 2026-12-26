import path from 'node:path';
import { readdirSync } from 'node:fs';
import { stringify } from 'yaml';
import { Given, When, Then, expect } from '../support/bdd.js';
import { copyFixture, fileExists, writeFile } from '../support/helpers.js';
import {
  config,
  order,
  orderFile,
  petstoreFile,
  saveRelease,
  versions,
} from './project-documents.js';

Given('the Petstore definition is in {word}', ({ workspace }, file: string) => {
  copyFixture(petstoreFile, path.join(workspace.dir, file));
});

Given('the Order schema is in {word}', ({ workspace }, file: string) => {
  copyFixture(orderFile, path.join(workspace.dir, file));
});

Given('the Order schema is in {word} at the repository root', ({ workspace }, file: string) => {
  copyFixture(orderFile, path.join(workspace.dir, file));
});

Given('a new repository with no documents', ({ workspace }) => {
  expect(readdirSync(workspace.dir)).toEqual([]);
});

Given(
  'I have run {string} with Petstore in {word}',
  ({ workspace }, command: string, file: string) => {
    copyFixture(petstoreFile, path.join(workspace.dir, file));
    workspace.run(command, { expectFail: false });
  }
);

When('I run {string} again', ({ workspace }, command: string) => {
  workspace.run(command);
});

Given(
  'contractual.yaml points order-schema and user-schema at existing schemas\\/order.json and schemas\\/user.json',
  ({ workspace }) => {
    const contracts = [order, { ...order, name: 'user-schema', path: 'schemas/user.json' }];
    writeFile(workspace.dir, 'contractual.yaml', stringify({ contracts }));
    for (const contract of contracts)
      copyFixture(orderFile, path.join(workspace.dir, contract.path));
  }
);

Given('.contractual\\/versions.json is an empty object', ({ workspace }) => {
  writeFile(workspace.dir, '.contractual/versions.json', '{}');
});

Given(
  'order-schema at schemas\\/order.json has version 1.0.0 and a matching snapshot',
  ({ workspace }) => {
    writeFile(workspace.dir, 'contractual.yaml', stringify({ contracts: [order] }));
    copyFixture(orderFile, path.join(workspace.dir, order.path));
    copyFixture(orderFile, path.join(workspace.dir, '.contractual/snapshots/order-schema.json'));
    saveRelease(workspace.dir, order.name);
  }
);

Then(
  'contractual.yaml lists one OpenAPI contract whose path includes {string}',
  ({ workspace }, file: string) => {
    expect(workspace.result.exitCode).toBe(0);
    expect(fileExists(workspace.dir, 'contractual.yaml')).toBe(true);
    const { contracts } = config(workspace.dir);
    expect(contracts).toHaveLength(1);
    expect(contracts[0].type).toBe('openapi');
    expect(contracts[0].path).toContain(file);
  }
);

Then('.contractual contains versions.json, changesets and snapshots', ({ workspace }) => {
  for (const file of ['versions.json', 'changesets', 'snapshots'])
    expect(fileExists(workspace.dir, '.contractual/' + file)).toBe(true);
});

Then('the first entry in versions.json starts at {word}', ({ workspace }, version: string) => {
  const saved = versions(workspace.dir);
  const name = Object.keys(saved)[0];
  expect(name).toBeDefined();
  expect(saved[name].version).toBe(version);
});

Then('the terminal reports discovery or initialization', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/found|detected|initialized/i);
});

Then('contractual.yaml lists a single contract of type {string}', ({ workspace }, type: string) => {
  expect(workspace.result.exitCode).toBe(0);
  const { contracts } = config(workspace.dir);
  expect(contracts).toHaveLength(1);
  expect(contracts[0].type).toBe(type);
});

Then(
  'contractual.yaml lists exactly two contracts, one {string} and one {string}',
  ({ workspace }, a: string, b: string) => {
    expect(workspace.result.exitCode).toBe(0);
    const { contracts } = config(workspace.dir);
    expect(contracts).toHaveLength(2);
    expect(contracts.map((c) => c.type).sort()).toEqual([a, b].sort());
  }
);

Then('the only contract in contractual.yaml is named {string}', ({ workspace }, name: string) => {
  expect(workspace.result.exitCode).toBe(0);
  const { contracts } = config(workspace.dir);
  expect(contracts).toHaveLength(1);
  expect(contracts[0].name).toBe(name);
});

Then(
  'setup succeeds with an empty contracts list if contractual.yaml was written',
  ({ workspace }) => {
    expect(workspace.result.exitCode).toBe(0);
    if (fileExists(workspace.dir, 'contractual.yaml'))
      expect(config(workspace.dir).contracts).toHaveLength(0);
  }
);

Then('the command succeeds and prints {string}', ({ workspace }, value: string) => {
  expect(workspace.result.exitCode).toBe(0);
  if (/^v\d+\.\d+\.\d+$/.test(value)) expect(workspace.result.stdout).toContain(value);
  else expect(workspace.result.stdout.toLowerCase()).toContain(value.toLowerCase());
});

Then(
  'the first entry in .contractual\\/versions.json records {word}',
  ({ workspace }, version: string) => {
    expect(workspace.result.exitCode).toBe(0);
    const saved = versions(workspace.dir);
    workspace.state.initialContract = Object.keys(saved)[0];
    expect(saved[workspace.state.initialContract].version).toBe(version);
  }
);

Then(
  'the command succeeds and the same contract now records {word}',
  ({ workspace }, version: string) => {
    expect(workspace.result.exitCode).toBe(0);
    expect(versions(workspace.dir)[workspace.state.initialContract!].version).toBe(version);
  }
);

Then(
  '.contractual\\/snapshots contains a .json or .yaml file named for the first contract in contractual.yaml',
  ({ workspace }) => {
    expect(workspace.result.exitCode).toBe(0);
    expect(fileExists(workspace.dir, '.contractual/snapshots')).toBe(true);
    const name = config(workspace.dir).contracts[0].name;
    expect(
      ['.json', '.yaml'].some((ext) =>
        fileExists(workspace.dir, '.contractual/snapshots/' + name + ext)
      )
    ).toBe(true);
  }
);

Then('versioning.mode in contractual.yaml is absent', ({ workspace }) => {
  expect(config(workspace.dir).versioning?.mode).toBeUndefined();
});

Then('versioning.mode in contractual.yaml is {string}', ({ workspace }, mode: string) => {
  expect(config(workspace.dir).versioning?.mode).toBe(mode);
});

Then(
  'the command succeeds and says the project is already initialized or all contracts have snapshots',
  ({ workspace }) => {
    const { exitCode, stdout } = workspace.result;
    expect(exitCode).toBe(0);
    expect(stdout).toMatch(/already initialized|all contracts have snapshots/i);
  }
);

Then('the command succeeds and reports missing versions or initialization', ({ workspace }) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout).toMatch(/without version|uninitialized|initialized/i);
});
