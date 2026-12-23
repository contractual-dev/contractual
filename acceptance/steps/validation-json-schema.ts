import type { DataTable } from 'playwright-bdd';
import { Given, When, Then, expect } from '../support/bdd.js';
import { lintJsonSchemaObject } from '../../test-harness/adapters/json-schema-linter.js';
import type { Schema } from './bridge-state.js';

// Loading the rule catalog contacts the native bridge. Defer it until a scenario runs.
const rules = () => import('../../test-harness/adapters/json-schema-rules.js');
const dialect = 'https://json-schema.org/draft/2020-12/schema';
const string = { type: 'string' };
const number = { type: 'number' };

Given("the JSON Schema linter's built-in rule catalog", async ({ bridge }) => {
  bridge.catalog = await rules();
});

When('I ask for the available rule IDs', ({ bridge }) => {
  bridge.ruleIds = bridge.catalog!.getAvailableRules();
});

Then('the list contains at least {int} entries', ({ bridge }, minimum: number) => {
  expect(bridge.ruleIds!.length).toBeGreaterThanOrEqual(minimum);
});

When('I request a description for every rule ID', ({ bridge }) => {
  const { LINT_RULES, getRuleDescription } = bridge.catalog!;
  bridge.descriptions = LINT_RULES.map((rule) => ({
    expected: rule.description,
    actual: getRuleDescription(rule.id),
  }));
});

Then('every rule in the catalog has a nonempty description', ({ bridge }) => {
  for (const { expected } of bridge.descriptions!) expect(expected).toBeTruthy();
});

Then('every returned description matches the catalog entry for that ID', ({ bridge }) => {
  for (const { actual, expected } of bridge.descriptions!) expect(actual).toBe(expected);
});

When('I read the severity of every registered rule', ({ bridge }) => {
  bridge.severities = bridge.catalog!.LINT_RULES.map((rule) => rule.severity);
});

Then(
  'every severity is either {string} or {string}',
  ({ bridge }, first: string, second: string) => {
    for (const severity of bridge.severities!) expect([first, second]).toContain(severity);
  }
);

When('I check the schema against the style rules', async ({ bridge }) => {
  bridge.findings = (await rules()).runLintRules(bridge.schema!);
});

Then('the findings include {string}', ({ bridge }, rule: string) => {
  bridge.finding = bridge.findings!.find((issue) => issue.rule === rule);
  expect(bridge.finding).toBeDefined();
});

Then('the findings omit {string}', ({ bridge }, rule: string) => {
  expect(bridge.findings!.find((issue) => issue.rule === rule)).toBeUndefined();
});

Then('that finding is a warning', ({ bridge }) => {
  expect(bridge.finding!.severity).toBe('warning');
});

Then('that finding is an error', ({ bridge }) => {
  expect(bridge.finding!.severity).toBe('error');
});

Then('the severity of that finding is {string}', ({ bridge }, severity: string) => {
  expect(bridge.finding!.severity).toBe(severity);
});

Then('its path is {string}', ({ bridge }, expected: string) => {
  expect(bridge.finding!.path).toBe(expected);
});

Then('the reported path contains {string}', ({ bridge }, part: string) => {
  expect(bridge.finding!.path).toContain(part);
});

Then('the explanation mentions {string}', ({ bridge }, text: string) => {
  expect(bridge.finding!.message).toContain(text);
});

Then('the explanation identifies the applicable type as {string}', ({ bridge }, type: string) => {
  expect(bridge.finding!.message).toContain(type);
});

Given(
  'an object with a string field {string} and no $schema declaration',
  ({ bridge }, field: string) => {
    bridge.schema = { type: 'object', properties: { [field]: string } };
  }
);

Given('a string schema declaring draft 2020-12', ({ bridge }) => {
  bridge.schema = { $schema: dialect, ...string };
});

Given(
  'a draft 2020-12 object whose string field "nested" repeats the root $schema',
  ({ bridge }) => {
    bridge.schema = { $schema: dialect, type: 'object' };
    bridge.nestedField = { $schema: dialect, ...string };
  }
);

Given('the field has no $id', ({ bridge }) => {
  bridge.schema!.properties = { nested: bridge.nestedField };
});

Given('the field declares its own $id {string}', ({ bridge }, id: string) => {
  bridge.schema!.properties = { nested: { $id: id, ...bridge.nestedField } };
});

Given(/^a draft 2020-12 string schema without a (?:title|description)$/, ({ bridge }) => {
  bridge.schema = { $schema: dialect, ...string };
});

Given(
  'a draft 2020-12 string schema with {word} {string}',
  ({ bridge }, field: string, value: string) => {
    bridge.schema = { $schema: dialect, [field]: value, ...string };
  }
);

Given('a string enum containing only {string}', ({ bridge }, value: string) => {
  bridge.schema = { ...string, enum: [value] };
});

Given(
  'a string enum containing {string}, {string} and {string}',
  ({ bridge }, a: string, b: string, c: string) => {
    bridge.schema = { ...string, enum: [a, b, c] };
  }
);

Given('an enum containing "a", 1, "b" and 2 with type set to string or number', ({ bridge }) => {
  bridge.schema = { type: ['string', 'number'], enum: ['a', 1, 'b', 2] };
});

Given('the constant {string} with type set to string', ({ bridge }, value: string) => {
  bridge.schema = { ...string, const: value };
});

Given('the constant {string} with type set to string or null', ({ bridge }, value: string) => {
  bridge.schema = { type: ['string', 'null'], const: value };
});

Given(
  'an object whose "if" checks whether the type field equals {string}',
  ({ bridge }, value: string) => {
    bridge.condition = { properties: { type: { const: value } } };
  }
);

Given('neither branch is present', ({ bridge }) => {
  bridge.schema = { type: 'object', if: bridge.condition };
});

Given(
  'only the {string} branch is present and requires {string}',
  ({ bridge }, branch: string, field: string) => {
    bridge.schema = { type: 'object', if: bridge.condition, [branch]: { required: [field] } };
  }
);

Given(
  'an object with a {string} branch requiring {string} and no "if"',
  ({ bridge }, branch: string, field: string) => {
    bridge.schema = { type: 'object', [branch]: { required: [field] } };
  }
);

Given(
  'an array uses one string schema for all items and a numeric schema for additionalItems',
  ({ bridge }) => {
    bridge.schema = { type: 'array', items: string, additionalItems: number };
  }
);

Given(
  'the items tuple starts with a string and a number and additionalItems permits booleans',
  ({ bridge }) => {
    bridge.schema = {
      type: 'array',
      items: [string, number],
      additionalItems: { type: 'boolean' },
    };
  }
);

Given(
  'an array sets {word} to {int} without a contains schema',
  ({ bridge }, keyword: string, count: number) => {
    bridge.schema = { type: 'array', [keyword]: count };
  }
);

Given(
  'an array uses contains to match strings with minContains {int} and maxContains {int}',
  ({ bridge }, minContains: number, maxContains: number) => {
    bridge.schema = { type: 'array', contains: string, minContains, maxContains };
  }
);

Given(
  'the schema declares type {string} and sets {word} to {int}',
  ({ bridge }, type: string, key: string, value: number) => {
    bridge.schema = { type, [key]: value };
  }
);

Given(
  'a string with minLength {int}, maxLength {int} and pattern {string}',
  ({ bridge }, minLength: number, maxLength: number, pattern: string) => {
    bridge.schema = { ...string, minLength, maxLength, pattern };
  }
);

Given(
  'a string or number with minLength {int} and minimum {int}',
  ({ bridge }, minLength: number, minimum: number) => {
    bridge.schema = { type: ['string', 'number'], minLength, minimum };
  }
);

Given(
  'a number with minimum {int} and maximum {int}',
  ({ bridge }, minimum: number, maximum: number) => {
    bridge.schema = { ...number, minimum, maximum };
  }
);

Given(
  'a number with exclusiveMinimum {int} and exclusiveMaximum {int}',
  ({ bridge }, exclusiveMinimum: number, exclusiveMaximum: number) => {
    bridge.schema = { ...number, exclusiveMinimum, exclusiveMaximum };
  }
);

Given(
  'a schema of type {string} with {word} set to {int} and {word} set to {int}',
  ({ bridge }, type: string, lower: string, min: number, upper: string, max: number) => {
    bridge.schema = { type, [lower]: min, [upper]: max };
  }
);

Given('a string with format {string}', ({ bridge }, format: string) => {
  bridge.schema = { ...string, format };
});

Given('one string schema for each of these formats', ({ bridge }, table: DataTable) => {
  bridge.formats = table.hashes().map((row) => row.format);
});

When('I check each schema against the style rules', async ({ bridge }) => {
  const { runLintRules } = await rules();
  bridge.reports = bridge.formats!.map((format) => runLintRules({ ...string, format }));
});

Then('every report omits {string}', ({ bridge }, rule: string) => {
  for (const report of bridge.reports!)
    expect(report.find((issue) => issue.rule === rule)).toBeUndefined();
});

Given('a string schema with an empty enum', ({ bridge }) => {
  bridge.schema = { ...string, enum: [] };
});

Given(
  'an object declares a string field {string} and an empty required list',
  ({ bridge }, field: string) => {
    bridge.schema = { type: 'object', properties: { [field]: string }, required: [] };
  }
);

Given(
  'the only keyword is {string} with an empty list of schemas',
  ({ bridge }, keyword: string) => {
    bridge.schema = { [keyword]: [] };
  }
);

Given(
  'a contact declares only the string field "name" but requires both "name" and "email"',
  ({ bridge }) => {
    bridge.schema = { type: 'object', properties: { name: string }, required: ['name', 'email'] };
  }
);

Given(
  'a contact declares one string field "name" and lists "name" twice in required',
  ({ bridge }) => {
    bridge.schema = { type: 'object', properties: { name: string }, required: ['name', 'name'] };
  }
);

Given(
  'a contact declares string fields "name" and "email" and requires each exactly once',
  ({ bridge }) => {
    bridge.schema = {
      type: 'object',
      properties: { name: string, email: string },
      required: ['name', 'email'],
    };
  }
);

Given(
  'a draft 2020-12 document titled {string} with description {string}',
  ({ bridge }, title: string, description: string) => {
    bridge.schema = { $schema: dialect, title, description };
  }
);

Given(
  'the root contains an object "nested" whose numeric field "value" has minimum {int} and maximum {int}',
  ({ bridge }, minimum: number, maximum: number) => {
    const value = { ...number, minimum, maximum };
    const nested = { type: 'object', properties: { value } };
    bridge.schema = { ...bridge.schema, type: 'object', properties: { nested } };
  }
);

Given(
  'the root is an array whose string items have an enum containing only {string}',
  ({ bridge }, value: string) => {
    bridge.schema = { ...bridge.schema, type: 'array', items: { ...string, enum: [value] } };
  }
);

Given(
  'the root uses anyOf to permit a string with minLength {int} and maxLength {int} or a number',
  ({ bridge }, minLength: number, maxLength: number) => {
    bridge.schema = { ...bridge.schema, anyOf: [{ ...string, minLength, maxLength }, number] };
  }
);

Given(
  'the root refers to {string} where the array has minItems {int} and maxItems {int}',
  ({ bridge }, $ref: string, minItems: number, maxItems: number) => {
    bridge.schema = {
      ...bridge.schema,
      $defs: { BadDef: { type: 'array', minItems, maxItems } },
      $ref,
    };
  }
);

Given(
  'a string enum containing only {string} with minLength {int} and maxLength {int}',
  ({ bridge }, value: string, minLength: number, maxLength: number) => {
    bridge.schema = { ...string, enum: [value], minLength, maxLength };
  }
);

When('I check the schema with only {string} enabled', async ({ bridge }, rule: string) => {
  bridge.findings = (await rules()).runLintRules(bridge.schema!, new Set([rule]));
});

Then('the report contains exactly one finding', ({ bridge }) => {
  expect(bridge.findings).toHaveLength(1);
});

Then('its rule ID is {string}', ({ bridge }, rule: string) => {
  expect(bridge.findings![0].rule).toBe(rule);
});

When(
  'I check the schema with {string} and {string} disabled',
  async ({ bridge }, first: string, second: string) => {
    bridge.disabled = new Set([first, second]);
    bridge.findings = (await rules()).runLintRules(bridge.schema!, undefined, bridge.disabled);
  }
);

Then('no finding belongs to either disabled rule', ({ bridge }) => {
  expect(
    bridge.findings!.filter((issue) => issue.rule && bridge.disabled!.has(issue.rule))
  ).toHaveLength(0);
});

Given(
  'a schema declares the invalid type {string} and permits only {string} in its enum',
  ({ bridge }, type: string, value: string) => {
    bridge.schema = { type, enum: [value] };
  }
);

Given('a schema declares the invalid type {string}', ({ bridge }, type: string) => {
  bridge.schema = { type };
});

When('I lint the document with both checks enabled', async ({ bridge }) => {
  bridge.report = await lintJsonSchemaObject(bridge.schema!);
});

When('I lint the document with meta-validation disabled', async ({ bridge }) => {
  bridge.report = await lintJsonSchemaObject(bridge.schema!, { skipMetaValidation: true });
});

When('I lint the document with style checks disabled', async ({ bridge }) => {
  bridge.report = await lintJsonSchemaObject(bridge.schema!, { skipStyleRules: true });
});

Then('the report contains at least one error', ({ bridge }) => {
  expect(bridge.report!.errors.length).toBeGreaterThan(0);
});

Then('the report contains at least one warning', ({ bridge }) => {
  expect(bridge.report!.warnings.length).toBeGreaterThan(0);
});

Then('no error has a rule ID starting with {string}', ({ bridge }, prefix: string) => {
  expect(bridge.report!.errors.filter((issue) => issue.rule?.startsWith(prefix))).toHaveLength(0);
});

Given(
  'a draft-07 object titled {string} with description {string} and no additional properties',
  ({ bridge }, title: string, description: string) => {
    bridge.schema = {
      $schema: 'http://json-schema.org/draft-07/schema#',
      title,
      description,
      type: 'object',
      additionalProperties: false,
    };
  }
);

Given('the object declares the following fields', ({ bridge }, table: DataTable) => {
  const properties: Record<string, Schema> = {};
  const required: string[] = [];
  for (const { field, type, constraint, required: mandatory } of table.hashes()) {
    if (mandatory === 'yes') required.push(field);
    const format = /^(\w+) format$/.exec(constraint);
    const range = /^(\d+) to (\d+) (characters|inclusive)$/.exec(constraint);
    if (format) {
      properties[field] = { type, format: format[1] };
    } else if (range) {
      const [, min, max, unit] = range;
      properties[field] =
        unit === 'characters'
          ? { type, minLength: Number(min), maxLength: Number(max) }
          : { type, minimum: Number(min), maximum: Number(max) };
    } else {
      throw new Error('Unknown field constraint: ' + constraint);
    }
  }
  bridge.schema = { ...bridge.schema, properties, required };
});

Then('the report contains no errors', ({ bridge }) => {
  expect(bridge.report!.errors).toHaveLength(0);
});
