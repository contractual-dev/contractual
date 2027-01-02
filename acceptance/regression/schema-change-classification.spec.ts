import { test as base, expect } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectVersionBump,
  expectVersionComponents,
  expectProposedVersion,
} from './contract-checks.js';
import { compare, type Schema, type BridgeState } from '../steps/bridge-state.js';

const nameField = { name: { type: 'string' } };

function contact(fields: string): Schema {
  switch (fields) {
    case 'an optional string field "name"':
      return { type: 'object', properties: nameField };
    case 'a required string field "name"':
      return { type: 'object', properties: nameField, required: ['name'] };
    case 'optional string fields "name" and "email"':
      return { type: 'object', properties: { ...nameField, email: { type: 'string' } } };
    default:
      throw new Error('Unknown contact fields: ' + fields);
  }
}

function choices(values: string): Schema {
  if (values === 'any string') return { type: 'string' };
  return { type: 'string', enum: Array.from(values.matchAll(/"([^"]+)"/g), (match) => match[1]) };
}

function namedObject(policy: string): Schema {
  const schema: Schema = { type: 'object', properties: nameField };
  if (policy === 'sets additionalProperties to false') schema.additionalProperties = false;
  return schema;
}

function compareIdenticalSchema(bridge: BridgeState) {
  compare(bridge, structuredClone(bridge.schema!));
}

function setupStringVersion(bridge: BridgeState) {
  bridge.version = '1.0.0';
  bridge.schema = { type: 'string' };
}

Feature(
  base,
  'acceptance/features/schema-change-classification.feature',
  ({ test, Scenario, Examples }) => {
    test(
      ...Scenario('An untouched object gives the reviewer an empty change list'),
      async ({ Given, When, Then, And, bridge }) => {
        await Given('the published object declares a single string property "name"', () => {
          bridge.schema = { type: 'object', properties: nameField };
        });
        await When('I compare the published schema with an identical copy', () =>
          compareIdenticalSchema(bridge)
        );
        await Then('the version classification is "equal"', () =>
          expectVersionBump(bridge, 'equal')
        );
        await And('there are no change traces', () => {
          expect(bridge.comparison!.traces).toHaveLength(0);
        });
      }
    );

    test(
      ...Scenario('An unchanged contract retains its published version'),
      async ({ Given, When, Then, And, bridge }) => {
        await Given('version 1.0.0 accepts a string', () => setupStringVersion(bridge));
        await When('I compare the published schema with an identical copy', () =>
          compareIdenticalSchema(bridge)
        );
        await Then('the version classification is "equal"', () =>
          expectVersionBump(bridge, 'equal')
        );
        await And('the proposed version has exactly these components', (table) =>
          expectVersionComponents(bridge, table)
        );
      }
    );

    for (const example of Examples('Decide the next version when a string contract <edit>')) {
      test(...example, async ({ Given, When, Then, And, row, bridge }) => {
        await Given('version 1.0.0 accepts a string', () => setupStringVersion(bridge));
        await When(`I compare it with a proposal that accepts ${row.values}`, () => {
          switch (row.values) {
            case 'strings with the "email" format': {
              const format = 'email';

              compare(bridge, { type: 'string', format });

              break;
            }
            case 'numbers only':
              compare(bridge, { type: 'number' });

              break;
            case 'strings or numbers':
              compare(bridge, { type: ['string', 'number'] });

              break;
            default:
              throw new Error('Unknown values: ' + row.values);
          }
        });
        await Then(`the version classification is "${row.impact}"`, () =>
          expectVersionBump(bridge, row.impact)
        );
        await And(`the proposed version string is "${row.next}"`, () =>
          expectProposedVersion(bridge, row.next)
        );
      });
    }

    for (const example of Examples('A revision of the email format <edit>')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given('version 1.0.0 describes a string with format "email"', () => {
          const format = 'email';

          bridge.version = '1.0.0';
          bridge.schema = { type: 'string', format };
        });
        await When(`I compare it with a string schema ${row.proposal}`, () => {
          switch (row.proposal) {
            case 'without a format':
              compare(bridge, { type: 'string' });

              break;
            case 'with format "uri"': {
              const format = 'uri';

              compare(bridge, { type: 'string', format });

              break;
            }
            default:
              throw new Error('Unknown proposal: ' + row.proposal);
          }
        });
        await Then('the version classification is "patch"', () =>
          expectVersionBump(bridge, 'patch')
        );
      });
    }

    test(
      ...Scenario('Existing clients could have supplied a number'),
      async ({ Given, When, Then, bridge }) => {
        await Given('the published type accepts both strings and numbers', () => {
          bridge.schema = { type: ['string', 'number'] };
        });
        await When('I compare it with a proposal that accepts strings only', () => {
          compare(bridge, { type: 'string' });
        });
        await Then('the version classification is "major"', () =>
          expectVersionBump(bridge, 'major')
        );
      }
    );

    for (const example of Examples('Review a change to the contact fields when <edit>')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given(`the published object has ${row.before}`, () => {
          const fields = row.before;

          bridge.schema = contact(fields);
        });
        await When(`I compare it with an object that has ${row.after}`, () => {
          const fields = row.after;

          compare(bridge, contact(fields));
        });
        await Then(`the version classification is "${row.impact}"`, () =>
          expectVersionBump(bridge, row.impact)
        );
      });
    }

    for (const example of Examples('Reassess the allowed string values when <edit>')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given(`the published schema permits ${row.before}`, () => {
          const values = row.before;

          bridge.schema = choices(values);
        });
        await When(`I compare it with a proposal that permits ${row.after}`, () => {
          const values = row.after;

          compare(bridge, choices(values));
        });
        await Then(`the version classification is "${row.impact}"`, () =>
          expectVersionBump(bridge, row.impact)
        );
      });
    }

    for (const example of Examples('Move the lower bound on a number from <before> to <after>')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given(`the published schema accepts numbers starting at ${row.before}`, () => {
          const minimum = Number(row.before);

          bridge.schema = { type: 'number', minimum };
        });
        await When(`I compare it with a proposal that sets minimum to ${row.after}`, () => {
          const minimum = Number(row.after);

          compare(bridge, { type: 'number', minimum });
        });
        await Then(`the version classification is "${row.impact}"`, () =>
          expectVersionBump(bridge, row.impact)
        );
      });
    }

    for (const example of Examples('Tighten <bound> on a list of strings')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given(`the published array of strings has ${row.bound} set to ${row.before}`, () => {
          const bound = row.bound;
          const limit = Number(row.before);

          bridge.schema = { type: 'array', items: { type: 'string' }, [bound]: limit };
        });
        await When(`I compare it with a proposal that sets ${row.bound} to 5`, () => {
          const bound = row.bound;
          const limit = '5';

          compare(bridge, { ...bridge.schema, [bound]: Number(limit) });
        });
        await Then('the version classification is "major"', () =>
          expectVersionBump(bridge, 'major')
        );
      });
    }

    for (const example of Examples('Review a revision that <after> on an object with a name')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given(`an object declares a string property "name" and ${row.before}`, () => {
          const policy = row.before;

          bridge.schema = namedObject(policy);
        });
        await When(`I compare it with the same object that ${row.after}`, () => {
          const policy = row.after;

          compare(bridge, namedObject(policy));
        });
        await Then(`the version classification is "${row.impact}"`, () =>
          expectVersionBump(bridge, row.impact)
        );
      });
    }

    for (const example of Examples('Editing the <field> of a string affects the patch version')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given(`a published string schema with ${row.field} set to ${row.before}`, () => {
          const field = row.field;
          const value = row.before;

          bridge.schema = { type: 'string', [field]: JSON.parse(value) };
        });
        await When(`I compare it with the same schema where ${row.field} is ${row.after}`, () => {
          const field = row.field;
          const value = row.after;

          compare(bridge, { ...bridge.schema, [field]: JSON.parse(value) });
        });
        await Then('the version classification is "patch"', () =>
          expectVersionBump(bridge, 'patch')
        );
      });
    }

    for (const example of Examples('Mark a string as <annotation> without changing its type')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given('the published string schema has no annotations', () => {
          bridge.schema = { type: 'string' };
        });
        await When(`I compare it with a proposal that sets ${row.annotation} to true`, () => {
          const annotation = row.annotation;

          compare(bridge, { ...bridge.schema, [annotation]: true });
        });
        await Then('the version classification is "patch"', () =>
          expectVersionBump(bridge, 'patch')
        );
      });
    }
  }
);
