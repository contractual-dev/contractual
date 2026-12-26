import { test as base, expect } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectNoWarning } from './contract-checks.js';
import { lintJsonSchemaObject } from '../../test-harness/adapters/json-schema-linter.js';
import { type Schema, type BridgeState } from '../steps/bridge-state.js';

// Loading the rule catalog contacts the native bridge. Defer it until a scenario runs.
const rules = () => import('../../test-harness/adapters/json-schema-rules.js');

const dialect = 'https://json-schema.org/draft/2020-12/schema';

const string = { type: 'string' };

const number = { type: 'number' };

async function loadRules(bridge: BridgeState) {
  bridge.catalog = await rules();
}

async function lintSchema(bridge: BridgeState) {
  bridge.findings = (await rules()).runLintRules(bridge.schema!);
}

function expectFinding(bridge: BridgeState, rule: string) {
  bridge.finding = bridge.findings!.find((issue) => issue.rule === rule);
  expect(bridge.finding).toBeDefined();
}

function expectWarningSeverity(bridge: BridgeState) {
  expect(bridge.finding!.severity).toBe('warning');
}

function expectNoFinding(bridge: BridgeState, rule: string) {
  expect(bridge.findings!.find((issue) => issue.rule === rule)).toBeUndefined();
}

function repeatRootSchema(bridge: BridgeState) {
  bridge.schema = { $schema: dialect, type: 'object' };
  bridge.nestedField = { $schema: dialect, ...string };
}

function expectPath(bridge: BridgeState, part: string) {
  expect(bridge.finding!.path).toContain(part);
}

function setupDraftString(bridge: BridgeState) {
  bridge.schema = { $schema: dialect, ...string };
}

function setupSingleValueEnum(bridge: BridgeState, value: string) {
  bridge.schema = { ...string, enum: [value] };
}

function expectExplanation(bridge: BridgeState, text: string) {
  expect(bridge.finding!.message).toContain(text);
}

function setupEnum(bridge: BridgeState, a: string, b: string, c: string) {
  bridge.schema = { ...string, enum: [a, b, c] };
}

function setupConditional(bridge: BridgeState, value: string) {
  bridge.condition = { properties: { type: { const: value } } };
}

function setupLimit(bridge: BridgeState, type: string, key: string, value: number) {
  bridge.schema = { type, [key]: value };
}

function setupNumberRange(bridge: BridgeState, minimum: number, maximum: number) {
  bridge.schema = { ...number, minimum, maximum };
}

function expectErrorSeverity(bridge: BridgeState) {
  expect(bridge.finding!.severity).toBe('error');
}

async function lintDocument(bridge: BridgeState) {
  bridge.report = await lintJsonSchemaObject(bridge.schema!);
}

Feature(
  base,
  'acceptance/features/validation-json-schema.feature',
  ({ test, Rule, Background, Scenario, Examples }) => {
    Rule('Authors can identify a rule and understand its importance', () => {
      test(
        ...Scenario('Discover which rules can be selected'),
        async ({ Given, When, Then, bridge }) => {
          await Given("the JSON Schema linter's built-in rule catalog", () => loadRules(bridge));
          await When('I ask for the available rule IDs', () => {
            bridge.ruleIds = bridge.catalog!.getAvailableRules();
          });
          await Then('the list contains at least 16 entries', () => {
            const minimum = 16;

            expect(bridge.ruleIds!.length).toBeGreaterThanOrEqual(minimum);
          });
        }
      );

      test(
        ...Scenario('Use an ID from the catalog to retrieve its explanation'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given("the JSON Schema linter's built-in rule catalog", () => loadRules(bridge));
          await When('I request a description for every rule ID', () => {
            const { LINT_RULES, getRuleDescription } = bridge.catalog!;
            bridge.descriptions = LINT_RULES.map((rule) => ({
              expected: rule.description,
              actual: getRuleDescription(rule.id),
            }));
          });
          await Then('every rule in the catalog has a nonempty description', () => {
            for (const { expected } of bridge.descriptions!) expect(expected).toBeTruthy();
          });
          await And('every returned description matches the catalog entry for that ID', () => {
            for (const { actual, expected } of bridge.descriptions!) expect(actual).toBe(expected);
          });
        }
      );

      test(
        ...Scenario('Distinguish errors from warnings before selecting rules'),
        async ({ Given, When, Then, bridge }) => {
          await Given("the JSON Schema linter's built-in rule catalog", () => loadRules(bridge));
          await When('I read the severity of every registered rule', () => {
            bridge.severities = bridge.catalog!.LINT_RULES.map((rule) => rule.severity);
          });
          await Then('every severity is either "warning" or "error"', () => {
            const first = 'warning';
            const second = 'error';

            for (const severity of bridge.severities!) expect([first, second]).toContain(severity);
          });
        }
      );
    });

    Rule('The dialect declaration belongs at the root of a schema resource', () => {
      test(
        ...Scenario('The author omitted the dialect for the whole document'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('an object with a string field "name" and no $schema declaration', () => {
            const field = 'name';

            bridge.schema = { type: 'object', properties: { [field]: string } };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "missing-schema"', () =>
            expectFinding(bridge, 'missing-schema')
          );
          await And('that finding is a warning', () => expectWarningSeverity(bridge));
          await And('its path is "/"', () => {
            const expected = '/';

            expect(bridge.finding!.path).toBe(expected);
          });
        }
      );

      test(
        ...Scenario('The document identifies its dialect'),
        async ({ Given, When, Then, bridge }) => {
          await Given('a string schema declaring draft 2020-12', () => {
            bridge.schema = { $schema: dialect, ...string };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "missing-schema"', () =>
            expectNoFinding(bridge, 'missing-schema')
          );
        }
      );

      test(
        ...Scenario("An ordinary property repeats the document's dialect"),
        async ({ Given, And, When, Then, bridge }) => {
          await Given(
            'a draft 2020-12 object whose string field "nested" repeats the root $schema',
            () => repeatRootSchema(bridge)
          );
          await And('the field has no $id', () => {
            bridge.schema!.properties = { nested: bridge.nestedField };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "schema-not-at-root"', () =>
            expectFinding(bridge, 'schema-not-at-root')
          );
          await And('the reported path contains "nested"', () => expectPath(bridge, 'nested'));
        }
      );

      test(
        ...Scenario('A property can introduce a separate schema resource'),
        async ({ Given, And, When, Then, bridge }) => {
          await Given(
            'a draft 2020-12 object whose string field "nested" repeats the root $schema',
            () => repeatRootSchema(bridge)
          );
          await And('the field declares its own $id "https://example.com/nested"', () => {
            const id = 'https://example.com/nested';

            bridge.schema!.properties = { nested: { $id: id, ...bridge.nestedField } };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "schema-not-at-root"', () =>
            expectNoFinding(bridge, 'schema-not-at-root')
          );
        }
      );
    });

    Rule('A title and a description help readers understand the schema', () => {
      test(
        ...Scenario('A string document has no title'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('a draft 2020-12 string schema without a title', () =>
            setupDraftString(bridge)
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "missing-title"', () =>
            expectFinding(bridge, 'missing-title')
          );
          await And('that finding is a warning', () => expectWarningSeverity(bridge));
        }
      );

      test(
        ...Scenario('A string document has no description'),
        async ({ Given, When, Then, bridge }) => {
          await Given('a draft 2020-12 string schema without a description', () =>
            setupDraftString(bridge)
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "missing-description"', () =>
            expectFinding(bridge, 'missing-description')
          );
        }
      );

      for (const example of Examples('Provide the missing <field>')) {
        test(...example, async ({ Given, When, Then, row, bridge }) => {
          await Given(`a draft 2020-12 string schema with ${row.field} "${row.value}"`, () => {
            const field = row.field;
            const value = row.value;

            bridge.schema = { $schema: dialect, [field]: value, ...string };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then(`the findings omit "${row.rule}"`, () => expectNoFinding(bridge, row.rule));
        });
      }
    });

    Rule('A fixed value and a list of choices have different uses', () => {
      test(
        ...Scenario('A list with one possible value can be expressed more simply'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('a string enum containing only "only-value"', () =>
            setupSingleValueEnum(bridge, 'only-value')
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "enum-to-const"', () =>
            expectFinding(bridge, 'enum-to-const')
          );
          await And('the explanation mentions "const"', () => expectExplanation(bridge, 'const'));
        }
      );

      test(
        ...Scenario('A real choice needs more than a constant'),
        async ({ Given, When, Then, bridge }) => {
          await Given('a string enum containing "a", "b" and "c"', () =>
            setupEnum(bridge, 'a', 'b', 'c')
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "enum-to-const"', () =>
            expectNoFinding(bridge, 'enum-to-const')
          );
        }
      );

      test(
        ...Scenario('The list itself establishes the string type'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('a string enum containing "a", "b" and "c"', () =>
            setupEnum(bridge, 'a', 'b', 'c')
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "enum-with-type"', () =>
            expectFinding(bridge, 'enum-with-type')
          );
          await And('the explanation mentions "redundant"', () =>
            expectExplanation(bridge, 'redundant')
          );
        }
      );

      test(
        ...Scenario('The list already covers both declared types'),
        async ({ Given, When, Then, bridge }) => {
          await Given(
            'an enum containing "a", 1, "b" and 2 with type set to string or number',
            () => {
              bridge.schema = { type: ['string', 'number'], enum: ['a', 1, 'b', 2] };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "enum-with-type"', () =>
            expectFinding(bridge, 'enum-with-type')
          );
        }
      );

      test(
        ...Scenario('The constant already establishes the string type'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('the constant "fixed-value" with type set to string', () => {
            const value = 'fixed-value';

            bridge.schema = { ...string, const: value };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "const-with-type"', () =>
            expectFinding(bridge, 'const-with-type')
          );
          await And('the explanation mentions "redundant"', () =>
            expectExplanation(bridge, 'redundant')
          );
        }
      );

      test(
        ...Scenario('The type also permits null, which the constant does not'),
        async ({ Given, When, Then, bridge }) => {
          await Given('the constant "fixed-value" with type set to string or null', () => {
            const value = 'fixed-value';

            bridge.schema = { type: ['string', 'null'], const: value };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "const-with-type"', () =>
            expectNoFinding(bridge, 'const-with-type')
          );
        }
      );
    });

    Rule('A conditional needs a test and at least one consequence', () => {
      test(
        ...Scenario('The author wrote only the condition'),
        async ({ Given, And, When, Then, bridge }) => {
          await Given('an object whose "if" checks whether the type field equals "a"', () =>
            setupConditional(bridge, 'a')
          );
          await And('neither branch is present', () => {
            bridge.schema = { type: 'object', if: bridge.condition };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "if-without-then-else"', () =>
            expectFinding(bridge, 'if-without-then-else')
          );
          await And('the explanation mentions "no effect"', () =>
            expectExplanation(bridge, 'no effect')
          );
        }
      );

      for (const example of Examples('The condition works with just the "<branch>" branch')) {
        test(...example, async ({ Given, And, When, Then, row, bridge }) => {
          await Given('an object whose "if" checks whether the type field equals "a"', () =>
            setupConditional(bridge, 'a')
          );
          await And(
            `only the "${row.branch}" branch is present and requires "${row.field}"`,
            () => {
              const branch = row.branch;
              const field = row.field;

              bridge.schema = {
                type: 'object',
                if: bridge.condition,
                [branch]: { required: [field] },
              };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "if-without-then-else"', () =>
            expectNoFinding(bridge, 'if-without-then-else')
          );
        });
      }

      for (const example of Examples(
        'The "<branch>" requirement has no condition to activate it'
      )) {
        test(...example, async ({ Given, When, Then, And, row, bridge }) => {
          await Given(
            `an object with a "${row.branch}" branch requiring "${row.field}" and no "if"`,
            () => {
              const branch = row.branch;
              const field = row.field;

              bridge.schema = { type: 'object', [branch]: { required: [field] } };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "then-else-without-if"', () =>
            expectFinding(bridge, 'then-else-without-if')
          );
          await And(`the explanation mentions "${row.branch}"`, () =>
            expectExplanation(bridge, row.branch)
          );
        });
      }
    });

    Rule('Array constraints need a clear target', () => {
      test(
        ...Scenario('A rule for every item leaves no extra positions to validate'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given(
            'an array uses one string schema for all items and a numeric schema for additionalItems',
            () => {
              bridge.schema = { type: 'array', items: string, additionalItems: number };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "additional-items-redundant"', () =>
            expectFinding(bridge, 'additional-items-redundant')
          );
          await And('the explanation mentions "ignored"', () =>
            expectExplanation(bridge, 'ignored')
          );
        }
      );

      test(
        ...Scenario('Extra positions after a tuple can have their own type'),
        async ({ Given, When, Then, bridge }) => {
          await Given(
            'the items tuple starts with a string and a number and additionalItems permits booleans',
            () => {
              bridge.schema = {
                type: 'array',
                items: [string, number],
                additionalItems: { type: 'boolean' },
              };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "additional-items-redundant"', () =>
            expectNoFinding(bridge, 'additional-items-redundant')
          );
        }
      );

      for (const example of Examples('The <limit> limit needs a schema to match against')) {
        test(...example, async ({ Given, When, Then, And, row, bridge }) => {
          await Given(
            `an array sets ${row.limit} to ${row.count} without a contains schema`,
            () => {
              const keyword = row.limit;
              const count = Number(row.count);

              bridge.schema = { type: 'array', [keyword]: count };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "contains-required"', () =>
            expectFinding(bridge, 'contains-required')
          );
          await And(`the explanation mentions "${row.limit}"`, () =>
            expectExplanation(bridge, row.limit)
          );
        });
      }

      test(
        ...Scenario('Count only the strings in the array'),
        async ({ Given, When, Then, bridge }) => {
          await Given(
            'an array uses contains to match strings with minContains 2 and maxContains 5',
            () => {
              const minContains = 2;
              const maxContains = 5;

              bridge.schema = { type: 'array', contains: string, minContains, maxContains };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "contains-required"', () =>
            expectNoFinding(bridge, 'contains-required')
          );
        }
      );
    });

    Rule('A constraint must apply to at least one declared type', () => {
      for (const example of Examples('Explain why <keyword> does not apply to type <type>')) {
        test(...example, async ({ Given, When, Then, And, row, bridge }) => {
          await Given(
            `the schema declares type "${row.type}" and sets ${row.keyword} to ${row.value}`,
            () => setupLimit(bridge, row.type, row.keyword, Number(row.value))
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "type-incompatible-keywords"', () =>
            expectFinding(bridge, 'type-incompatible-keywords')
          );
          await And(`the explanation mentions "${row.keyword}"`, () =>
            expectExplanation(bridge, row.keyword)
          );
          await And(`the explanation identifies the applicable type as "${row.target}"`, () => {
            const type = row.target;

            expect(bridge.finding!.message).toContain(type);
          });
        });
      }

      test(
        ...Scenario('A numeric lower bound cannot constrain text'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('the schema declares type "string" and sets minimum to 0', () =>
            setupLimit(bridge, 'string', 'minimum', 0)
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "type-incompatible-keywords"', () =>
            expectFinding(bridge, 'type-incompatible-keywords')
          );
          await And('the explanation mentions "minimum"', () =>
            expectExplanation(bridge, 'minimum')
          );
        }
      );

      test(
        ...Scenario('A length range and a pattern can constrain the same text'),
        async ({ Given, When, Then, bridge }) => {
          await Given('a string with minLength 1, maxLength 100 and pattern "^[a-z]+$"', () => {
            const minLength = 1;
            const maxLength = 100;
            const pattern = '^[a-z]+$';

            bridge.schema = { ...string, minLength, maxLength, pattern };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "type-incompatible-keywords"', () =>
            expectNoFinding(bridge, 'type-incompatible-keywords')
          );
        }
      );

      test(
        ...Scenario('Different constraints can apply to different members of a union'),
        async ({ Given, When, Then, bridge }) => {
          await Given('a string or number with minLength 1 and minimum 0', () => {
            const minLength = 1;
            const minimum = 0;

            bridge.schema = { type: ['string', 'number'], minLength, minimum };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "type-incompatible-keywords"', () =>
            expectNoFinding(bridge, 'type-incompatible-keywords')
          );
        }
      );
    });

    Rule('At least one value must fit between the bounds', () => {
      test(
        ...Scenario('The minimum number is larger than the maximum'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('a number with minimum 100 and maximum 10', () =>
            setupNumberRange(bridge, 100, 10)
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "invalid-numeric-range"', () =>
            expectFinding(bridge, 'invalid-numeric-range')
          );
          await And('that finding is an error', () => expectErrorSeverity(bridge));
          await And('the explanation mentions "maximum"', () =>
            expectExplanation(bridge, 'maximum')
          );
          await And('the explanation mentions "minimum"', () =>
            expectExplanation(bridge, 'minimum')
          );
        }
      );

      test(
        ...Scenario('An inclusive interval leaves numbers to choose from'),
        async ({ Given, When, Then, bridge }) => {
          await Given('a number with minimum 0 and maximum 100', () =>
            setupNumberRange(bridge, 0, 100)
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings omit "invalid-numeric-range"', () =>
            expectNoFinding(bridge, 'invalid-numeric-range')
          );
        }
      );

      test(
        ...Scenario('Both endpoints exclude the only possible number'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('a number with exclusiveMinimum 10 and exclusiveMaximum 10', () => {
            const exclusiveMinimum = 10;
            const exclusiveMaximum = 10;

            bridge.schema = { ...number, exclusiveMinimum, exclusiveMaximum };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "invalid-numeric-range"', () =>
            expectFinding(bridge, 'invalid-numeric-range')
          );
          await And('the explanation mentions "exclusiveMaximum"', () =>
            expectExplanation(bridge, 'exclusiveMaximum')
          );
        }
      );

      for (const example of Examples('A minimum of ten <units> conflicts with a maximum of five')) {
        test(...example, async ({ Given, When, Then, And, row, bridge }) => {
          await Given(
            `a schema of type "${row.kind}" with ${row.lower} set to 10 and ${row.upper} set to 5`,
            () => {
              const type = row.kind;
              const lower = row.lower;
              const min = 10;
              const upper = row.upper;
              const max = 5;

              bridge.schema = { type, [lower]: min, [upper]: max };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then(`the findings include "${row.rule}"`, () => expectFinding(bridge, row.rule));
          await And('that finding is an error', () => expectErrorSeverity(bridge));
        });
      }
    });

    Rule('Authors can tell which string formats the linter recognizes', () => {
      test(
        ...Scenario('A project introduces a private format'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('a string with format "custom-format"', () => {
            const format = 'custom-format';

            bridge.schema = { ...string, format };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "unknown-format"', () =>
            expectFinding(bridge, 'unknown-format')
          );
          await And('the explanation mentions "custom-format"', () =>
            expectExplanation(bridge, 'custom-format')
          );
        }
      );

      test(
        ...Scenario('Check the supported formats used across several documents'),
        async ({ Given, When, Then, bridge }) => {
          await Given('one string schema for each of these formats', (table) => {
            bridge.formats = table.hashes().map((row) => row.format);
          });
          await When('I check each schema against the style rules', async () => {
            const { runLintRules } = await rules();
            bridge.reports = bridge.formats!.map((format) => runLintRules({ ...string, format }));
          });
          await Then('every report omits "unknown-format"', () => {
            const rule = 'unknown-format';

            for (const report of bridge.reports!)
              expect(report.find((issue) => issue.rule === rule)).toBeUndefined();
          });
        }
      );
    });

    Rule('The meaning of an empty list depends on its keyword', () => {
      test(
        ...Scenario('A list of permitted values leaves no possible choice'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('a string schema with an empty enum', () => {
            bridge.schema = { ...string, enum: [] };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "empty-enum"', () =>
            expectFinding(bridge, 'empty-enum')
          );
          await And('that finding is an error', () => expectErrorSeverity(bridge));
          await And('the explanation mentions "never validate"', () =>
            expectExplanation(bridge, 'never validate')
          );
        }
      );

      test(
        ...Scenario('The author wrote a requirement list without naming any fields'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given('an object declares a string field "name" and an empty required list', () => {
            const field = 'name';

            bridge.schema = { type: 'object', properties: { [field]: string }, required: [] };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "empty-required"', () =>
            expectFinding(bridge, 'empty-required')
          );
          await And('that finding is a warning', () => expectWarningSeverity(bridge));
        }
      );

      for (const example of Examples(
        'Review an empty <keyword> before publishing a compound schema'
      )) {
        test(...example, async ({ Given, When, Then, And, row, bridge }) => {
          await Given(`the only keyword is "${row.keyword}" with an empty list of schemas`, () => {
            const keyword = row.keyword;

            bridge.schema = { [keyword]: [] };
          });
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "empty-allof-anyof-oneof"', () =>
            expectFinding(bridge, 'empty-allof-anyof-oneof')
          );
          await And(`the severity of that finding is "${row.severity}"`, () => {
            const severity = row.severity;

            expect(bridge.finding!.severity).toBe(severity);
          });
        });
      }
    });

    Rule('A required field should be declared and listed only once', () => {
      test(
        ...Scenario('The contact requires an email that has no definition'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given(
            'a contact declares only the string field "name" but requires both "name" and "email"',
            () => {
              bridge.schema = {
                type: 'object',
                properties: { name: string },
                required: ['name', 'email'],
              };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "required-undefined-property"', () =>
            expectFinding(bridge, 'required-undefined-property')
          );
          await And('the explanation mentions "email"', () => expectExplanation(bridge, 'email'));
        }
      );

      test(
        ...Scenario('The contact requires its name twice'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given(
            'a contact declares one string field "name" and lists "name" twice in required',
            () => {
              bridge.schema = {
                type: 'object',
                properties: { name: string },
                required: ['name', 'name'],
              };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "duplicate-required"', () =>
            expectFinding(bridge, 'duplicate-required')
          );
          await And('the explanation mentions "name"', () => expectExplanation(bridge, 'name'));
        }
      );

      for (const example of Examples('A fully specified contact has no <problem>')) {
        test(...example, async ({ Given, When, Then, row, bridge }) => {
          await Given(
            'a contact declares string fields "name" and "email" and requires each exactly once',
            () => {
              bridge.schema = {
                type: 'object',
                properties: { name: string, email: string },
                required: ['name', 'email'],
              };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then(`the findings omit "${row.rule}"`, () => expectNoFinding(bridge, row.rule));
        });
      }
    });

    Rule('A finding points to the part of the document the author can fix', () => {
      Background(async ({ Given, bridge }) => {
        await Given('a draft 2020-12 document titled "Root" with description "Root schema"', () => {
          const title = 'Root';
          const description = 'Root schema';

          bridge.schema = { $schema: dialect, title, description };
        });
      });

      test(
        ...Scenario('Trace inconsistent bounds through two levels of properties'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given(
            'the root contains an object "nested" whose numeric field "value" has minimum 100 and maximum 10',
            () => {
              const minimum = 100;
              const maximum = 10;

              const value = { ...number, minimum, maximum };
              const nested = { type: 'object', properties: { value } };
              bridge.schema = { ...bridge.schema, type: 'object', properties: { nested } };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "invalid-numeric-range"', () =>
            expectFinding(bridge, 'invalid-numeric-range')
          );
          await And('the reported path contains "nested"', () => expectPath(bridge, 'nested'));
          await And('the reported path contains "value"', () => expectPath(bridge, 'value'));
        }
      );

      test(
        ...Scenario('Find a single choice in the item definition'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given(
            'the root is an array whose string items have an enum containing only "only"',
            () => {
              const value = 'only';

              bridge.schema = {
                ...bridge.schema,
                type: 'array',
                items: { ...string, enum: [value] },
              };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "enum-to-const"', () =>
            expectFinding(bridge, 'enum-to-const')
          );
          await And('the reported path contains "items"', () => expectPath(bridge, 'items'));
        }
      );

      test(
        ...Scenario('Find a contradictory string length inside an alternative'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given(
            'the root uses anyOf to permit a string with minLength 10 and maxLength 5 or a number',
            () => {
              const minLength = 10;
              const maxLength = 5;

              bridge.schema = {
                ...bridge.schema,
                anyOf: [{ ...string, minLength, maxLength }, number],
              };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "invalid-length-range"', () =>
            expectFinding(bridge, 'invalid-length-range')
          );
          await And('the reported path contains "anyOf"', () => expectPath(bridge, 'anyOf'));
        }
      );

      test(
        ...Scenario('Find a contradictory item count inside a referenced definition'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given(
            'the root refers to "#/$defs/BadDef" where the array has minItems 10 and maxItems 5',
            () => {
              const $ref = '#/$defs/BadDef';
              const minItems = 10;
              const maxItems = 5;

              bridge.schema = {
                ...bridge.schema,
                $defs: { BadDef: { type: 'array', minItems, maxItems } },
                $ref,
              };
            }
          );
          await When('I check the schema against the style rules', () => lintSchema(bridge));
          await Then('the findings include "invalid-items-range"', () =>
            expectFinding(bridge, 'invalid-items-range')
          );
          await And('the reported path contains "$defs"', () => expectPath(bridge, '$defs'));
        }
      );
    });

    Rule('Teams can choose which style advice to see', () => {
      test(
        ...Scenario('Focus on a single rule even when the document has other problems'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given(
            'a string enum containing only "only" with minLength 10 and maxLength 5',
            () => {
              const value = 'only';
              const minLength = 10;
              const maxLength = 5;

              bridge.schema = { ...string, enum: [value], minLength, maxLength };
            }
          );
          await When('I check the schema with only "enum-to-const" enabled', async () => {
            const rule = 'enum-to-const';

            bridge.findings = (await rules()).runLintRules(bridge.schema!, new Set([rule]));
          });
          await Then('the report contains exactly one finding', () => {
            expect(bridge.findings).toHaveLength(1);
          });
          await And('its rule ID is "enum-to-const"', () => {
            const rule = 'enum-to-const';

            expect(bridge.findings![0].rule).toBe(rule);
          });
        }
      );

      test(
        ...Scenario('Suppress both suggestions about a single-choice enum'),
        async ({ Given, When, Then, bridge }) => {
          await Given('a string enum containing only "only"', () =>
            setupSingleValueEnum(bridge, 'only')
          );
          await When(
            'I check the schema with "enum-to-const" and "enum-with-type" disabled',
            async () => {
              const first = 'enum-to-const';
              const second = 'enum-with-type';

              bridge.disabled = new Set([first, second]);
              bridge.findings = (await rules()).runLintRules(
                bridge.schema!,
                undefined,
                bridge.disabled
              );
            }
          );
          await Then('no finding belongs to either disabled rule', () => {
            expect(
              bridge.findings!.filter((issue) => issue.rule && bridge.disabled!.has(issue.rule))
            ).toHaveLength(0);
          });
        }
      );
    });

    Rule('Schema validity and style advice can be checked independently', () => {
      test(
        ...Scenario('A broken declaration still gets style feedback'),
        async ({ Given, When, Then, And, bridge }) => {
          await Given(
            'a schema declares the invalid type "objekt" and permits only "only" in its enum',
            () => {
              const type = 'objekt';
              const value = 'only';

              bridge.schema = { type, enum: [value] };
            }
          );
          await When('I lint the document with both checks enabled', () => lintDocument(bridge));
          await Then('the report contains at least one error', () => {
            expect(bridge.report!.errors.length).toBeGreaterThan(0);
          });
          await And('the report contains at least one warning', () => {
            expect(bridge.report!.warnings.length).toBeGreaterThan(0);
          });
        }
      );

      test(
        ...Scenario('Review style while the type declaration is unfinished'),
        async ({ Given, When, Then, bridge }) => {
          await Given('a schema declares the invalid type "objekt"', () => {
            const type = 'objekt';

            bridge.schema = { type };
          });
          await When('I lint the document with meta-validation disabled', async () => {
            bridge.report = await lintJsonSchemaObject(bridge.schema!, {
              skipMetaValidation: true,
            });
          });
          await Then('no error has a rule ID starting with "meta:"', () => {
            const prefix = 'meta:';

            expect(
              bridge.report!.errors.filter((issue) => issue.rule?.startsWith(prefix))
            ).toHaveLength(0);
          });
        }
      );

      test(
        ...Scenario('Check validity without suggesting a shorter way to express one value'),
        async ({ Given, When, Then, bridge }) => {
          await Given('a string enum containing only "only"', () =>
            setupSingleValueEnum(bridge, 'only')
          );
          await When('I lint the document with style checks disabled', async () => {
            bridge.report = await lintJsonSchemaObject(bridge.schema!, { skipStyleRules: true });
          });
          await Then('the warnings omit "enum-to-const"', () =>
            expectNoWarning(bridge, 'enum-to-const')
          );
        }
      );

      test(
        ...Scenario('Review the complete user document before sharing it'),
        async ({ Given, And, When, Then, bridge }) => {
          await Given(
            'a draft-07 object titled "User" with description "A user object" and no additional properties',
            () => {
              const title = 'User';
              const description = 'A user object';

              bridge.schema = {
                $schema: 'http://json-schema.org/draft-07/schema#',
                title,
                description,
                type: 'object',
                additionalProperties: false,
              };
            }
          );
          await And('the object declares the following fields', (table) => {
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
          await When('I lint the document with both checks enabled', () => lintDocument(bridge));
          await Then('the report contains no errors', () => {
            expect(bridge.report!.errors).toHaveLength(0);
          });
        }
      );
    });
  }
);
