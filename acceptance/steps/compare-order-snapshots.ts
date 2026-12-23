import path from 'node:path';
import { stringify } from 'yaml';
import { Given, Then, expect } from '../support/bdd.js';
import { copyFixture, writeFile } from '../support/helpers.js';
import { compareWithRelease, config, order, orderFile, saveRelease } from './project-documents.js';

Given(
  'order-schema at schemas\\/order.json has a saved copy of the original Order schema at 1.0.0',
  ({ workspace }) => {
    compareWithRelease(workspace.dir, order, orderFile);
  }
);

Given('the working file contains the original Order schema', ({ workspace }) => {
  copyFixture(orderFile, path.join(workspace.dir, order.path));
});

Given('the working Order schema omits customer_email', ({ workspace }) => {
  copyFixture('json-schema/order-field-removed.json', path.join(workspace.dir, order.path));
});

Given('the working Order schema adds optional tracking_number', ({ workspace }) => {
  copyFixture('json-schema/order-optional-field-added.json', path.join(workspace.dir, order.path));
});

Given(
  'user-schema also starts from the Order snapshot at 1.0.0 but adds an optional tracking_number',
  ({ workspace }) => {
    const user = { ...order, name: 'user-schema', path: 'schemas/user.json' };
    writeFile(workspace.dir, 'contractual.yaml', stringify({ contracts: [order, user] }));
    copyFixture(orderFile, path.join(workspace.dir, '.contractual/snapshots/user-schema.json'));
    saveRelease(workspace.dir, order.name, user.name);
    copyFixture('json-schema/order-optional-field-added.json', path.join(workspace.dir, user.path));
  }
);

Given('order-schema has "breaking: false" in contractual.yaml', ({ workspace }) => {
  const current = config(workspace.dir);
  current.contracts[0].breaking = false;
  writeFile(workspace.dir, 'contractual.yaml', stringify(current));
});

Then('the terminal output mentions {string}', ({ workspace }, term: string) => {
  expect(workspace.result.stdout.toLowerCase()).toContain(term.toLowerCase());
});

Then(
  'the command succeeds and the output includes {string} but omits {string}',
  ({ workspace }, included: string, omitted: string) => {
    const { exitCode, stdout } = workspace.result;
    expect(exitCode).toBe(0);
    expect(stdout.toLowerCase()).toContain(included.toLowerCase());
    expect(stdout.toLowerCase()).not.toContain(omitted.toLowerCase());
  }
);

Then(
  'the JSON report has a contracts object whose first entry, if present, has changes, summary and suggestedBump',
  ({ workspace }) => {
    const report = JSON.parse(workspace.result.stdout);
    expect(report).toHaveProperty('contracts');
    expect(typeof report.contracts).toBe('object');
    const entries = Object.values(report.contracts);
    if (entries.length)
      for (const field of ['changes', 'summary', 'suggestedBump'])
        expect(entries[0]).toHaveProperty(field);
  }
);

Then(
  'the command succeeds and any changes in the JSON report have severity {string}',
  ({ workspace }, severity: string) => {
    expect(workspace.result.exitCode).toBe(0);
    const contracts: Record<string, { changes: { severity: string }[] }> = JSON.parse(
      workspace.result.stdout
    ).contracts;
    for (const contract of Object.values(contracts)) {
      for (const change of contract.changes) expect(change.severity).toBe(severity);
    }
  }
);

Then('the command succeeds and prints a {string} label', ({ workspace }, label: string) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout.toLowerCase()).toContain(label.toLowerCase());
});

Then(
  'the command succeeds and mentions a disabled check, a skip or no changes',
  ({ workspace }) => {
    expect(workspace.result.exitCode).toBe(0);
    expect(workspace.result.stdout).toMatch(/disabled|skipped|no changes/i);
  }
);

Then('the command succeeds and reports that it created a changeset', ({ workspace }) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout).toMatch(/created changeset/i);
});

Then('the command succeeds and the output contains {string}', ({ workspace }, message: string) => {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout.toLowerCase()).toContain(message.toLowerCase());
});
