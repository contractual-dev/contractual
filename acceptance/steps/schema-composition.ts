import { Given, When } from '../support/bdd.js';
import { compare } from './bridge-state.js';

const alternatives = [{ type: 'string' }, { type: 'number' }];
const extended = [...alternatives, { type: 'boolean' }];

Given(
  /^the published (anyOf|oneOf) lists a string schema and a number schema$/,
  ({ bridge }, choice: 'anyOf' | 'oneOf') => {
    bridge.choice = choice;
    bridge.schema = { [choice]: alternatives };
  }
);

Given(
  /^the published (anyOf|oneOf) lists a string schema, a number schema and a boolean schema$/,
  ({ bridge }, choice: 'anyOf' | 'oneOf') => {
    bridge.choice = choice;
    bridge.schema = { [choice]: extended };
  }
);

When('I compare it with a proposal that appends a boolean schema', ({ bridge }) => {
  compare(bridge, { [bridge.choice!]: extended });
});

When('I compare it with a proposal that keeps the first two branches', ({ bridge }) => {
  compare(bridge, { [bridge.choice!]: alternatives });
});

const first = { type: 'object', properties: { a: { type: 'string' } } };
const second = { type: 'object', properties: { b: { type: 'number' } } };

Given('allOf contains one object schema declaring "a" as a string', ({ bridge }) => {
  bridge.schema = { allOf: [first] };
});

When(
  'I compare it with a revision that also applies an object schema declaring "b" as a number',
  ({ bridge }) => {
    compare(bridge, { allOf: [first, second] });
  }
);

Given(
  'allOf combines an object schema declaring "a" as a string with another declaring "b" as a number',
  ({ bridge }) => {
    bridge.schema = { allOf: [first, second] };
  }
);

When('I compare it with a revision that keeps only the schema for "a"', ({ bridge }) => {
  compare(bridge, { allOf: [first] });
});

Given('the published schema excludes strings with the "not" keyword', ({ bridge }) => {
  bridge.schema = { not: { type: 'string' } };
});

When('I compare it with a revision that excludes numbers instead', ({ bridge }) => {
  compare(bridge, { not: { type: 'number' } });
});

const payment = {
  type: 'object',
  properties: { creditCard: { type: 'string' }, billingAddress: { type: 'string' } },
};

Given('a payment has independent string fields "creditCard" and "billingAddress"', ({ bridge }) => {
  bridge.schema = payment;
});

When(
  'I compare it with a proposal that uses dependentRequired to require {string} whenever {string} is present',
  ({ bridge }, required: string, trigger: string) => {
    compare(bridge, { ...payment, dependentRequired: { [trigger]: [required] } });
  }
);

Given(
  'a payment has string fields "creditCard" and "billingAddress" linked by dependentRequired',
  ({ bridge }) => {
    bridge.schema = { ...payment, dependentRequired: {} };
  }
);

Given('supplying {string} requires {string}', ({ bridge }, trigger: string, required: string) => {
  bridge.schema!.dependentRequired = { [trigger]: [required] };
});

When(
  'I compare it with a proposal that drops that dependency and retains both fields',
  ({ bridge }) => {
    compare(bridge, payment);
  }
);
