import { Given, When, Then, expect } from '../support/bdd.js';
import { compare, type Schema } from './bridge-state.js';

const nameField = { name: { type: 'string' } };
Given('the published object declares a single string property "name"', ({ bridge }) => {
  bridge.schema = { type: 'object', properties: nameField };
});

When('I compare the published schema with an identical copy', ({ bridge }) => {
  compare(bridge, structuredClone(bridge.schema!));
});

Then('the version classification is {string}', ({ bridge }, impact: string) => {
  expect(bridge.comparison!.version).toBe(impact);
});

Then('there are no change traces', ({ bridge }) => {
  expect(bridge.comparison!.traces).toHaveLength(0);
});

Given('version 1.0.0 accepts a string', ({ bridge }) => {
  bridge.version = '1.0.0';
  bridge.schema = { type: 'string' };
});

When(
  'I compare it with a proposal that accepts strings with the {string} format',
  ({ bridge }, format: string) => {
    compare(bridge, { type: 'string', format });
  }
);

When('I compare it with a proposal that accepts numbers only', ({ bridge }) => {
  compare(bridge, { type: 'number' });
});

When('I compare it with a proposal that accepts strings or numbers', ({ bridge }) => {
  compare(bridge, { type: ['string', 'number'] });
});

Given('version 1.0.0 describes a string with format {string}', ({ bridge }, format: string) => {
  bridge.version = '1.0.0';
  bridge.schema = { type: 'string', format };
});

When('I compare it with a string schema without a format', ({ bridge }) => {
  compare(bridge, { type: 'string' });
});

When('I compare it with a string schema with format {string}', ({ bridge }, format: string) => {
  compare(bridge, { type: 'string', format });
});

Given('the published type accepts both strings and numbers', ({ bridge }) => {
  bridge.schema = { type: ['string', 'number'] };
});

When('I compare it with a proposal that accepts strings only', ({ bridge }) => {
  compare(bridge, { type: 'string' });
});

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

Given(/^the published object has (.+)$/, ({ bridge }, fields: string) => {
  bridge.schema = contact(fields);
});

When(/^I compare it with an object that has (.+)$/, ({ bridge }, fields: string) => {
  compare(bridge, contact(fields));
});

function choices(values: string): Schema {
  if (values === 'any string') return { type: 'string' };
  return { type: 'string', enum: Array.from(values.matchAll(/"([^"]+)"/g), (match) => match[1]) };
}

Given(
  /^the published schema permits (any string|only "a"(?:, "b")? or "[bc]")$/,
  ({ bridge }, values: string) => {
    bridge.schema = choices(values);
  }
);

When(
  /^I compare it with a proposal that permits (any string|only "a"(?:, "b")? or "[bc]")$/,
  ({ bridge }, values: string) => {
    compare(bridge, choices(values));
  }
);

Given('the published schema accepts numbers starting at {int}', ({ bridge }, minimum: number) => {
  bridge.schema = { type: 'number', minimum };
});

When('I compare it with a proposal that sets minimum to {int}', ({ bridge }, minimum: number) => {
  compare(bridge, { type: 'number', minimum });
});

Given(
  'the published array of strings has {word} set to {int}',
  ({ bridge }, bound: string, limit: number) => {
    bridge.schema = { type: 'array', items: { type: 'string' }, [bound]: limit };
  }
);

When(
  /^I compare it with a proposal that sets (minItems|maxItems) to (\d+)$/,
  ({ bridge }, bound: string, limit: string) => {
    compare(bridge, { ...bridge.schema, [bound]: Number(limit) });
  }
);

function namedObject(policy: string): Schema {
  const schema: Schema = { type: 'object', properties: nameField };
  if (policy === 'sets additionalProperties to false') schema.additionalProperties = false;
  return schema;
}

Given(
  /^an object declares a string property "name" and (omits additionalProperties|sets additionalProperties to false)$/,
  ({ bridge }, policy: string) => {
    bridge.schema = namedObject(policy);
  }
);

When(
  /^I compare it with the same object that (omits additionalProperties|sets additionalProperties to false)$/,
  ({ bridge }, policy: string) => {
    compare(bridge, namedObject(policy));
  }
);

Given(
  /^a published string schema with (description|title|default|examples) set to (.+)$/,
  ({ bridge }, field: string, value: string) => {
    bridge.schema = { type: 'string', [field]: JSON.parse(value) };
  }
);

When(
  /^I compare it with the same schema where (description|title|default|examples) is (.+)$/,
  ({ bridge }, field: string, value: string) => {
    compare(bridge, { ...bridge.schema, [field]: JSON.parse(value) });
  }
);

Given('the published string schema has no annotations', ({ bridge }) => {
  bridge.schema = { type: 'string' };
});

When('I compare it with a proposal that sets {word} to true', ({ bridge }, annotation: string) => {
  compare(bridge, { ...bridge.schema, [annotation]: true });
});
