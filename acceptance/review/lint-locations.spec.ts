import { join } from 'node:path';
import { Feature } from '../mapper/mapper.js';
import { copyFixture } from '../support/helpers.js';
import { type Checkout, expect, orders, payments, root, success, test as base } from './acme.js';

const order = 'schemas/order.schema.json';
const money = root(payments) + 'components/Money.yaml';

function registerOrders(acme: Checkout) {
  success(
    acme.run([
      'project',
      'init',
      '--path',
      order,
      '--name',
      orders,
      '--initial-version',
      '1.0.0',
      '--yes',
    ])
  );
}

function lint(acme: Checkout, name: string) {
  const args = ['contract', 'lint', name];
  const text = acme.run(args);
  const json = acme.run([...args, '--format', 'json']);
  const report = JSON.parse(json.stdout);
  return (code: string, file: string, pointer: string, expected: unknown) => {
    const severity = code === 'struct' ? 'error' : 'warning';
    const exit = severity === 'error' ? 1 : 0;
    expect([text.status, json.status]).toEqual([exit, exit]);
    expect(report).toMatchObject({
      command: 'contract lint',
      reportVersion: '1',
      success: exit === 0,
    });
    const finding = report.findings.find((item: { code: string }) => item.code === code);
    expect(finding).toMatchObject({ severity, location: file + '#' + pointer });
    expect(
      (text.stdout + text.stderr)
        .split('\n')
        .some((line) => line.startsWith(finding.location + ':'))
    ).toBe(true);

    // Preserve empty tokens. A slash after the fragment marker selects an empty key.
    const [source, fragment] = finding.location.split('#');
    let node = acme.data(source);
    for (const token of fragment.split('/').slice(1)) {
      node = node[token.replaceAll('~1', '/').replaceAll('~0', '~')];
    }
    expect(node).toEqual(expected);
  };
}

Feature(base, 'acceptance/features/lint-locations.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Open the Order warnings in the original JSON Schema'),
    async ({ acme, Given, When, Then }) => {
      const schema = await Given(
        'the Order schema declares a typed status enum and a custom currency format',
        () => {
          copyFixture('json-schema/order-base.json', join(acme.dir, order));
          registerOrders(acme);
          return acme.data(order);
        }
      );
      const check = await When('I lint Orders in the terminal and as JSON', () =>
        lint(acme, orders)
      );
      await Then(
        'both reports point to the status and currency definitions that caused the warnings',
        () => {
          check('enum-with-type', order, '/properties/status', schema.properties.status);
          check('unknown-format', order, '/properties/currency', schema.properties.currency);
        }
      );
    }
  );

  test(
    ...Scenario('Distinguish the document root from an empty property name'),
    async ({ acme, Given, When, Then, And }) => {
      const field = { type: 'string', format: 'currency-code' };
      const schema = {
        $schema: 'http://json-schema.org/draft-07/schema#',
        description: 'Order',
        type: 'object',
        properties: { '': { type: 'object', properties: { 'a/b~c': field } } },
      };
      await Given(
        'an untitled schema with a custom format under an empty property and "a/b~c"',
        () => {
          acme.json(order, schema);
          registerOrders(acme);
        }
      );
      const check = await When('I lint Orders in the terminal and as JSON', () =>
        lint(acme, orders)
      );
      await Then('the missing title points to the whole document', () =>
        check('missing-title', order, '', schema)
      );
      await And('the format warning resolves through both literal property names', () => {
        check('unknown-format', order, '/properties//properties/a~1b~0c', field);
      });
    }
  );

  test(
    ...Scenario('Follow an OpenAPI error into a referenced file'),
    async ({ acme, Given, When, Then }) => {
      await Given('Payments references a Money document with a nonnumeric minimum length', () => {
        acme.contract(payments, '2.4.0');
        acme.config();
        acme.write(money, 'type: object\nproperties:\n  a/b~c: {type: string, minLength: nope}\n');
        acme.commit('Describe Payments');
      });
      const check = await When('I lint Payments in the terminal and as JSON', () =>
        lint(acme, payments)
      );
      await Then('both reports identify the invalid value in Money.yaml', () => {
        check('struct', money, '/properties/a~1b~0c/minLength', 'nope');
      });
    }
  );
});
