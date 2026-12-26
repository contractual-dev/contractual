import { Given, Then, expect, type Workspace } from '../support/bdd.js';
import { readFile, writeFile } from '../support/helpers.js';
import { compareWithRelease, order, orderFile } from './project-documents.js';

const edits: Record<string, string> = {
  'drops customer_email': 'field-removed',
  'disallows extra fields in metadata': 'additional-props-denied',
  'makes customer_email mandatory': 'required-added',
  'changes amount from string to number': 'type-changed',
  'removes the status "delivered"': 'enum-value-removed',
  'adds the status "cancelled"': 'enum-value-added',
  'cuts ZIP codes from 10 to 5 characters and notes from 500 to 200': 'constraint-tightened',
  'adds an optional tracking_number': 'optional-field-added',
  'revises the description only': 'description-changed',
};

function propose(dir: string, edit: string) {
  if (Object.hasOwn(edits, edit)) {
    compareWithRelease(dir, order, orderFile, 'json-schema/order-' + edits[edit] + '.json');
    return;
  }
  compareWithRelease(dir, order, orderFile, orderFile);
  const schema = JSON.parse(readFile(dir, order.path));
  const fields = schema.properties;
  switch (edit) {
    case 'cuts the ZIP code limit alone from 10 to 5 characters':
      fields.shipping_address.properties.zip.maxLength = 5;
      break;
    case 'changes each item SKU from text to number':
      fields.items.items.properties.sku.type = 'number';
      break;
    case 'makes id numeric, drops amount and removes the shipped and delivered statuses':
      fields.id.type = 'number';
      fields.status.enum = ['pending', 'processing'];
      for (const field of ['amount', 'shipping_address', 'customer_email', 'notes', 'metadata'])
        delete fields[field];
      schema.required = ['id', 'status', 'currency', 'items', 'created_at', 'customer_email'];
      break;
    case 'makes id numeric while adding tracking_number and the cancelled status':
      schema.description = 'An order in the e-commerce system';
      fields.id.type = 'number';
      fields.status.enum.push('cancelled');
      fields.tracking_number = { type: 'string', description: 'Shipment tracking number' };
      break;
    default:
      throw new Error('Missing Order edit: ' + edit);
  }
  writeFile(dir, order.path, JSON.stringify(schema, null, 2));
}

Given(/^the proposed Order schema (.+)$/, ({ workspace }, edit: string) => {
  propose(workspace.dir, edit);
});

Given('the working Order schema matches the saved version', ({ workspace }) => {
  compareWithRelease(workspace.dir, order, orderFile, 'json-schema/order-identical.json');
});

Given(
  'the project disables breaking checks for order-schema and the proposed schema drops customer_email',
  ({ workspace }) => {
    compareWithRelease(
      workspace.dir,
      { ...order, breaking: false },
      orderFile,
      'json-schema/order-field-removed.json'
    );
  }
);

type Change = { category: string; severity: string; path: string; message: string };
type Comparison = {
  changes: Change[];
  summary: { breaking: number; nonBreaking: number; patch: number };
};

function comparison(workspace: Workspace): Comparison {
  return JSON.parse(workspace.result.stdout).results[0];
}

function finding(workspace: Workspace, category: string) {
  const change = comparison(workspace).changes.find((item) => item.category === category);
  expect(change, 'Expected a ' + category + ' finding').toBeDefined();
  workspace.state.findingMessage = change!.message;
  return change!;
}

Then(
  'the command exits with code {int} and reports hasBreaking as {word}',
  ({ workspace }, code: number, breaks: string) => {
    expect(workspace.result.exitCode).toBe(code);
    expect(JSON.parse(workspace.result.stdout).hasBreaking).toBe(breaks === 'true');
  }
);

Then(
  'a {word} {string} finding points to a path containing {string}',
  ({ workspace }, severity: string, category: string, field: string) => {
    const change = finding(workspace, category);
    expect(change.severity).toBe(severity);
    expect(change.path).toContain(field);
  }
);

Then(
  'a breaking {string} finding at {string} names {string} in its message',
  ({ workspace }, category: string, path: string, field: string) => {
    const change = finding(workspace, category);
    expect(change.severity).toBe('breaking');
    expect(change.path).toBe(path);
    expect(change.message).toContain(field);
  }
);

Then(
  'its message mentions the type or describes a string followed by a number',
  ({ workspace }) => {
    expect(workspace.state.findingMessage).toMatch(/string.*number|type/i);
  }
);

Then(
  'the {string} finding has severity {string} and a path containing {string}',
  ({ workspace }, category: string, severity: string, path: string) => {
    const change = finding(workspace, category);
    expect(change.severity).toBe(severity);
    expect(change.path).toContain(path);
  }
);

Then('its message names {string}', ({ workspace }, value: string) => {
  expect(workspace.state.findingMessage?.toLowerCase()).toContain(value.toLowerCase());
});

Then(
  'a breaking "constraint-tightened" finding mentions "maxLength" or a constraint',
  ({ workspace }) => {
    const change = finding(workspace, 'constraint-tightened');
    expect(change.severity).toBe('breaking');
    expect(change.message).toMatch(/maxLength|constraint/i);
  }
);

Then(
  'the path for {string} contains both {string} and {string}',
  ({ workspace }, category: string, container: string, field: string) => {
    const { path } = finding(workspace, category);
    expect(path).toContain(container);
    expect(path).toContain(field);
  }
);

Then('the summary counts at least one non-breaking change and no breaks', ({ workspace }) => {
  const { summary } = comparison(workspace);
  expect(summary.nonBreaking).toBeGreaterThan(0);
  expect(summary.breaking).toBe(0);
});

Then(
  'the {string} finding has severity {string}',
  ({ workspace }, category: string, severity: string) => {
    expect(finding(workspace, category).severity).toBe(severity);
  }
);

Then('the summary counts at least one patch and no breaks', ({ workspace }) => {
  const { summary } = comparison(workspace);
  expect(summary.patch).toBeGreaterThan(0);
  expect(summary.breaking).toBe(0);
});

Then(
  'at least two breaking findings include {string} plus {string} or {string}',
  ({ workspace }, type: string, enumRemoval: string, fieldRemoval: string) => {
    const categories = comparison(workspace)
      .changes.filter((change) => change.severity === 'breaking')
      .map((change) => change.category);
    expect(categories.length).toBeGreaterThanOrEqual(2);
    expect(categories).toContain(type);
    expect(categories.includes(enumRemoval) || categories.includes(fieldRemoval)).toBe(true);
  }
);

Then('the summary counts both breaking and non-breaking changes', ({ workspace }) => {
  const { summary } = comparison(workspace);
  expect(summary.breaking).toBeGreaterThan(0);
  expect(summary.nonBreaking).toBeGreaterThan(0);
});

Then(
  'the first result has no changes and zero counts for breaking, non-breaking and patch',
  ({ workspace }) => {
    const { changes, summary } = comparison(workspace);
    expect(changes).toHaveLength(0);
    expect(summary).toMatchObject({ breaking: 0, nonBreaking: 0, patch: 0 });
  }
);

Then(
  'the report sets hasBreaking to false with no changes in the first result, if present',
  ({ workspace }) => {
    const report = JSON.parse(workspace.result.stdout);
    expect(report.hasBreaking).toBe(false);
    if (report.results.length) expect(report.results[0].changes).toHaveLength(0);
  }
);
