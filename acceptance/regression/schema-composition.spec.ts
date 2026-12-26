import { test as base } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectVersionBump } from './contract-checks.js';
import { compare } from '../steps/bridge-state.js';

const alternatives = [{ type: 'string' }, { type: 'number' }];

const extended = [...alternatives, { type: 'boolean' }];

const first = { type: 'object', properties: { a: { type: 'string' } } };

const second = { type: 'object', properties: { b: { type: 'number' } } };

const payment = {
  type: 'object',
  properties: { creditCard: { type: 'string' }, billingAddress: { type: 'string' } },
};

Feature(base, 'acceptance/features/schema-composition.feature', ({ test, Scenario, Examples }) => {
  for (const example of Examples(
    'Introduce a boolean branch alongside the string and number branches of <choice>'
  )) {
    test(...example, async ({ Given, When, Then, row, bridge }) => {
      await Given(`the published ${row.choice} lists a string schema and a number schema`, () => {
        const choice = row.choice as 'anyOf' | 'oneOf';

        bridge.choice = choice;
        bridge.schema = { [choice]: alternatives };
      });
      await When('I compare it with a proposal that appends a boolean schema', () => {
        compare(bridge, { [bridge.choice!]: extended });
      });
      await Then('the version classification is "major"', () => expectVersionBump(bridge, 'major'));
    });
  }

  for (const example of Examples('Withdraw the boolean branch from <choice>')) {
    test(...example, async ({ Given, When, Then, row, bridge }) => {
      await Given(
        `the published ${row.choice} lists a string schema, a number schema and a boolean schema`,
        () => {
          const choice = row.choice as 'anyOf' | 'oneOf';

          bridge.choice = choice;
          bridge.schema = { [choice]: extended };
        }
      );
      await When('I compare it with a proposal that keeps the first two branches', () => {
        compare(bridge, { [bridge.choice!]: alternatives });
      });
      await Then('the version classification is "minor"', () => expectVersionBump(bridge, 'minor'));
    });
  }

  test(
    ...Scenario('Apply a second object schema to every value'),
    async ({ Given, When, Then, bridge }) => {
      await Given('allOf contains one object schema declaring "a" as a string', () => {
        bridge.schema = { allOf: [first] };
      });
      await When(
        'I compare it with a revision that also applies an object schema declaring "b" as a number',
        () => {
          compare(bridge, { allOf: [first, second] });
        }
      );
      await Then('the version classification is "major"', () => expectVersionBump(bridge, 'major'));
    }
  );

  test(
    ...Scenario('Stop applying the constraint on the second property'),
    async ({ Given, When, Then, bridge }) => {
      await Given(
        'allOf combines an object schema declaring "a" as a string with another declaring "b" as a number',
        () => {
          bridge.schema = { allOf: [first, second] };
        }
      );
      await When('I compare it with a revision that keeps only the schema for "a"', () => {
        compare(bridge, { allOf: [first] });
      });
      await Then('the version classification is "minor"', () => expectVersionBump(bridge, 'minor'));
    }
  );

  test(
    ...Scenario('A different set of values would be excluded'),
    async ({ Given, When, Then, bridge }) => {
      await Given('the published schema excludes strings with the "not" keyword', () => {
        bridge.schema = { not: { type: 'string' } };
      });
      await When('I compare it with a revision that excludes numbers instead', () => {
        compare(bridge, { not: { type: 'number' } });
      });
      await Then('the version classification is "major"', () => expectVersionBump(bridge, 'major'));
    }
  );

  test(
    ...Scenario('Card payments start requiring an address'),
    async ({ Given, When, Then, bridge }) => {
      await Given(
        'a payment has independent string fields "creditCard" and "billingAddress"',
        () => {
          bridge.schema = payment;
        }
      );
      await When(
        'I compare it with a proposal that uses dependentRequired to require "billingAddress" whenever "creditCard" is present',
        () => {
          const required = 'billingAddress';
          const trigger = 'creditCard';

          compare(bridge, { ...payment, dependentRequired: { [trigger]: [required] } });
        }
      );
      await Then('the version classification is "major"', () => expectVersionBump(bridge, 'major'));
    }
  );

  test(
    ...Scenario('A client may now provide a card without an address'),
    async ({ Given, And, When, Then, bridge }) => {
      await Given(
        'a payment has string fields "creditCard" and "billingAddress" linked by dependentRequired',
        () => {
          bridge.schema = { ...payment, dependentRequired: {} };
        }
      );
      await And('supplying "creditCard" requires "billingAddress"', () => {
        const trigger = 'creditCard';
        const required = 'billingAddress';

        bridge.schema!.dependentRequired = { [trigger]: [required] };
      });
      await When(
        'I compare it with a proposal that drops that dependency and retains both fields',
        () => {
          compare(bridge, payment);
        }
      );
      await Then('the version classification is "minor"', () => expectVersionBump(bridge, 'minor'));
    }
  );
});
