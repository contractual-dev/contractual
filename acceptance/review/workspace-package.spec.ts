import {
  test as base,
  expect,
  root,
  payments,
  orders,
  quiet,
  success,
  type Checkout,
} from './acme.js';
import { Feature } from '../mapper/mapper.js';
import { existsSync } from 'node:fs';
import { join } from 'node:path';

const manifest = root(payments) + 'package.json';

function onlyChanged(acme: Checkout, ...targets: string[]) {
  const after = acme.state();
  const expected = { ...acme.before.files };
  for (const target of targets) {
    expect(after.files[target]).not.toEqual(expected[target]);
    expected[target] = after.files[target];
  }
  expect(after).toEqual({ ...acme.before, files: expected });
}

const init = ['package', 'init', payments];

function expectNoNewApprovalsOrWrites(acme: Checkout) {
  acme.expectOffline(1);
  expect(acme.refs()).toEqual(acme.before.refs);
}

Feature(
  base,
  'acceptance/features/workspace-package.feature',
  ({ test, Background, Scenario, Examples }) => {
    Background(async ({ Given, And, acme }) => {
      await Given('Payments at 2.4.0 and Orders at 1.8.2 are Git-only', () => {
        acme.pair();
        acme.config();
        acme.commit('Acme');
        acme.approve([payments, orders]);
      });
      await And('I monitor registry writes and the existing approval history', () =>
        acme.remember()
      );
    });

    test(
      ...Scenario('Choose a different package name from the suggestion'),
      async ({ When, And, Then, acme }) => {
        await When('I run "contractual package init" for Payments', async () => {
          acme.begin(init);
          await acme.prompt(/@[\w.-]+\/payments-api/);
        });
        await And('I replace its suggestion with "@acme/payments-public" and confirm', async () => {
          const name = '@acme/payments-public';

          acme.answer(name);
          await acme.prompt(/confirm|[yn]\/[yn]/i);
          expect(existsSync(join(acme.dir, manifest))).toBe(false);
          await acme.complete('y');
        });
        await Then('only the Payments directory gains a package.json', () => {
          success(acme.result);
          onlyChanged(acme, manifest);
        });
        await And('it names "@acme/payments-public" at version 2.4.0', () => {
          const name = '@acme/payments-public';

          expect(acme.data(manifest)).toMatchObject({ name, version: '2.4.0' });
        });
        await And('there are no registry writes or new approvals', () =>
          expectNoNewApprovalsOrWrites(acme)
        );
      }
    );

    for (const example of Examples('No implicit publication identity')) {
      test(...example, async ({ When, Then, And, row, acme }) => {
        await When(`I run "contractual package init" for Payments ${row.choice}`, async () => {
          const choice = row.choice;

          if (choice.startsWith('without')) {
            acme.begin(init);
            await acme.prompt(/@[\w.-]+\/payments-api/);
            await acme.complete();
          } else {
            acme.run([
              ...init,
              '-y',
              ...(choice.includes('unscoped') ? ['--package-name', payments] : []),
            ]);
            expect(acme.result.status).not.toBe(0);
            expect(acme.result.stderr).toMatch(/scope|package.name/i);
          }
        });
        await Then('neither contract opts into npm', () =>
          expect(acme.state()).toEqual(acme.before)
        );
        await And('there are no registry writes or new approvals', () =>
          expectNoNewApprovalsOrWrites(acme)
        );
      });
    }

    test(
      ...Scenario('Supply an explicit scoped name in automation'),
      async ({ When, Then, And, acme }) => {
        await When('I initialize the Payments package unattended as "@acme/payments-api"', () => {
          const name = '@acme/payments-api';

          acme.run([...init, '-y', '--package-name', name]);
        });
        await Then(
          'only Payments gets a package manifest for "@acme/payments-api" at 2.4.0',
          () => {
            const name = '@acme/payments-api';

            success(acme.result);
            onlyChanged(acme, manifest);
            expect(acme.data(manifest)).toMatchObject({ name, version: '2.4.0' });
          }
        );
        await And('there are no prompts, registry writes or new approvals', () => {
          expect(acme.result.stdout + acme.result.stderr).not.toMatch(quiet);
          acme.expectOffline(1);
          expect(acme.refs()).toEqual(acme.before.refs);
        });
      }
    );
  }
);
