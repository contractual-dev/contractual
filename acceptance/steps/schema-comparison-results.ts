import type { DataTable } from 'playwright-bdd';
import { Given, When, Then, expect } from '../support/bdd.js';
import { checkCompatibility } from '../../test-harness/adapters/json-schema-differ.js';
import { compare, type Schema } from './bridge-state.js';

Given('a contract currently accepts strings', ({ bridge }) => {
  bridge.schema = { type: 'string' };
});

When('I compare it with a revision accepting only numbers', ({ bridge }) => {
  compare(bridge, { type: 'number' });
});

When('I compare it with a revision accepting strings or numbers', ({ bridge }) => {
  compare(bridge, { type: ['string', 'number'] });
});

Then('the comparison provides at least one change trace', ({ bridge }) => {
  expect(bridge.comparison!.traces.length).toBeGreaterThan(0);
});

Then('each trace contains a {string} field', ({ bridge }, key: string) => {
  for (const trace of bridge.comparison!.traces) expect(trace).toHaveProperty(key);
});

Then(
  'each compatibility value is {string}, {string} or {string}',
  ({ bridge }, first: string, second: string, third: string) => {
    for (const trace of bridge.comparison!.traces) {
      expect([first, second, third]).toContain(trace.compatibility);
    }
  }
);

Then('at least one change trace is marked {string}', ({ bridge }, verdict: string) => {
  expect(bridge.comparison!.traces.some((trace) => trace.compatibility === verdict)).toBe(true);
});

function scalar(description: string): Schema {
  if (description === 'a string') return { type: 'string' };
  if (description === 'a number') return { type: 'number' };
  if (description === 'a string or a number') return { type: ['string', 'number'] };
  const match = /^a string with description "([^"]+)"$/.exec(description);
  if (match) return { type: 'string', description: match[1] };
  throw new Error('Unknown value definition: ' + description);
}

Given(
  /^version (\d+\.\d+\.\d+) of the contract describes (.+)$/,
  ({ bridge }, version: string, published: string) => {
    bridge.version = version;
    bridge.schema = scalar(published);
  }
);

When(/^I compare it with a proposal describing (.+)$/, ({ bridge }, proposed: string) => {
  compare(bridge, scalar(proposed));
});

Then('the proposed version has exactly these components', ({ bridge }, table: DataTable) => {
  const [{ major, minor, patch, version }] = table.hashes();
  expect(bridge.comparison!.newVersion).toEqual({
    major: Number(major),
    minor: Number(minor),
    patch: Number(patch),
    version,
  });
});

Given('a string contract whose current version is {string}', ({ bridge }, version: string) => {
  bridge.schema = { type: 'string' };
  bridge.version = version;
});

Then('the proposed version string is {string}', ({ bridge }, expected: string) => {
  expect(bridge.comparison!.newVersion?.version).toBe(expected);
});

Given('a string contract with no current version', ({ bridge }) => {
  bridge.schema = { type: 'string' };
  delete bridge.version;
});

Then('the comparison returns null for "newVersion"', ({ bridge }) => {
  expect(bridge.comparison!.newVersion).toBeNull();
});

Given(/^the current contract describes (.+)$/, ({ bridge }, description: string) => {
  bridge.schema = scalar(description);
});

When(
  /^I request the compatibility verdict for a revision describing (.+)$/,
  ({ bridge }, description: string) => {
    bridge.verdict = checkCompatibility(bridge.schema!, scalar(description));
  }
);

Then('the verdict is {string}', ({ bridge }, verdict: string) => {
  expect(bridge.verdict).toBe(verdict);
});
