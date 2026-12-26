import path from 'node:path';
import { Given, Then, expect } from '../support/bdd.js';
import { copyFixture, fileExists, writeFile } from '../support/helpers.js';
import {
  config,
  order,
  orderFile,
  petstore,
  register,
  saveRelease,
  versions,
} from './project-documents.js';

function secondSchema(dir: string, file: string) {
  register(dir, order);
  copyFixture(orderFile, path.join(dir, file));
}

Given(
  'the project tracks order-schema and I have written a schema in {word}',
  ({ workspace }, file: string) => {
    secondSchema(workspace.dir, file);
  }
);

Given(
  'the project tracks order-schema at 1.0.0 and {word} contains a JSON Schema',
  ({ workspace }, file: string) => {
    secondSchema(workspace.dir, file);
    saveRelease(workspace.dir, order.name);
  }
);

Given(
  'the project tracks order-schema and {word} contains a JSON Schema',
  ({ workspace }, file: string) => {
    secondSchema(workspace.dir, file);
  }
);

Given(
  'the project tracks order-schema at schemas\\/order.json and I have a second schema at schemas\\/other.json',
  ({ workspace }) => {
    secondSchema(workspace.dir, 'schemas/other.json');
  }
);

Given(
  'the project tracks the Order JSON Schema as order-schema and an OpenAPI document as user-api',
  ({ workspace }) => {
    register(workspace.dir, order, { ...petstore, name: 'user-api', path: 'specs/user.yaml' });
  }
);

Given(
  'the project tracks the schemas order-schema and user-schema and the OpenAPI contract product-api',
  ({ workspace }) => {
    register(
      workspace.dir,
      order,
      { ...order, name: 'user-schema', path: 'schemas/user.json' },
      { ...petstore, name: 'product-api', path: 'specs/product.yaml' }
    );
  }
);

Given(
  'the only registered contract is the Order JSON Schema named order-schema',
  ({ workspace }) => {
    register(workspace.dir, order);
  }
);

Given('contractual.yaml declares {string}', ({ workspace }, declaration: string) => {
  writeFile(workspace.dir, 'contractual.yaml', declaration + '\n');
});

Then('the command succeeds and announces that it added {word}', ({ workspace }, name: string) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout).toMatch(new RegExp('added.*' + name, 'i'));
});

Then('contractual.yaml contains two contracts including {word}', ({ workspace }, name: string) => {
  const { contracts } = config(workspace.dir);
  expect(contracts).toHaveLength(2);
  expect(contracts.some((c) => c.name === name)).toBe(true);
});

Then('the command succeeds and writes {word}', ({ workspace }, file: string) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(fileExists(workspace.dir, file)).toBe(true);
});

Then(
  '.contractual\\/versions.json records new-api at 0.5.0 and keeps order-schema at 1.0.0',
  ({ workspace }) => {
    const saved = versions(workspace.dir);
    expect(saved['new-api'].version).toBe('0.5.0');
    expect(saved['order-schema'].version).toBe('1.0.0');
  }
);

Then(
  'the command exits with code {int} and reports that the name is taken',
  ({ workspace }, code: number) => {
    const { exitCode, stdout, stderr } = workspace.result;
    expect(exitCode).toBe(code);
    expect(stdout + stderr).toMatch(/contract exists|already defined|duplicate/i);
  }
);

Then(
  'the command exits with code {int} and prints a type mismatch, validation or detection message',
  ({ workspace }, code: number) => {
    expect(workspace.result.exitCode).toBe(code);
    expect(workspace.result.stdout).toMatch(/type mismatch|invalid|detected/i);
  }
);

Then(
  'the command exits with code {int} and mentions initialization',
  ({ workspace }, code: number) => {
    const { exitCode, stdout, stderr } = workspace.result;
    expect(exitCode).toBe(code);
    expect(stdout + stderr).toMatch(/not initialized|init/i);
  }
);

Then(
  'the command succeeds and lists {string} and {string}',
  ({ workspace }, first: string, second: string) => {
    expect(workspace.result.exitCode).toBe(0);
    expect(workspace.result.stdout).toContain(first);
    expect(workspace.result.stdout).toContain(second);
  }
);

Then(
  'the list includes both {string} and {string}',
  ({ workspace }, first: string, second: string) => {
    expect(workspace.result.stdout).toContain(first);
    expect(workspace.result.stdout).toContain(second);
  }
);

Then('the command succeeds and lists {string}', ({ workspace }, name: string) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout).toContain(name);
});

Then('neither {string} nor {string} appears', ({ workspace }, first: string, second: string) => {
  expect(workspace.result.stdout).not.toContain(first);
  expect(workspace.result.stdout).not.toContain(second);
});

Then('the command succeeds and prints a JSON array', ({ workspace }) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(Array.isArray(JSON.parse(workspace.result.stdout))).toBe(true);
});

Then(
  'its first entry has name {string} and type {string}',
  ({ workspace }, name: string, type: string) => {
    expect(JSON.parse(workspace.result.stdout)[0]).toMatchObject({ name, type });
  }
);

Then(
  'the exit code is positive and the output mentions contracts, invalid input or the minimum list size',
  ({ workspace }) => {
    const { exitCode, stdout, stderr } = workspace.result;
    expect(exitCode).toBeGreaterThan(0);
    expect(stdout + stderr).toMatch(/must NOT have fewer than 1 items|invalid|contracts/i);
  }
);
