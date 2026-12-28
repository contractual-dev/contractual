import {
  test as base,
  expect,
  success,
  root,
  payments,
  orders,
  inventory,
  propose,
  type Checkout,
} from './acme.js';
import { Feature } from '../mapper/mapper.js';
import { setupApprovedContracts, applyChangesets } from './changeset-setup.js';
import { stringify } from 'yaml';
import { pending } from '../support/review.js';

const document = root(payments) + 'openapi.yaml';

const guide = root(payments) + 'guide.md';

function patch(acme: Checkout) {
  acme.write(guide, '# Guide correction\n');
  propose(acme.dir, 'correction.md', { [payments]: 'patch' }, 'Correct Payments guide');
}

Feature(base, 'acceptance/features/review-managed-versions.feature', ({ test, Examples }) => {
  for (const example of Examples('A stale document with synchronization <setting>')) {
    test(...example, async ({ Given, And, When, Then, row, acme }) => {
      await Given('Payments is at 2.4.0, Orders is at 1.8.2 and Inventory is unchanged', () =>
        setupApprovedContracts(acme)
      );
      await And(
        `Payments OpenAPI info.version is 1.0.0 with synchronization ${row.setting}`,
        () => {
          const setting = row.setting;

          const config = acme.data('contractual.yaml');
          config.contracts[payments].syncVersion = setting === 'enabled';
          acme.write('contractual.yaml', stringify(config));
          const openapi = acme.data(document);
          openapi.info.version = '1.0.0';
          acme.write(document, stringify(openapi));
          acme.commit('Existing document declares its own version');
          acme.approve([payments, orders, inventory], 'quiet-summer-day');
        }
      );
      await And('Payments has a documentation patch and npm version 2.4.0', () => {
        patch(acme);
        expect(acme.data(root(payments) + 'version.json').version).toBe('2.4.0');
        expect(acme.data(root(payments) + 'package.json').version).toBe('2.4.0');
        expect(acme.data(document).info.version).toBe('1.0.0');
      });
      await When('I run "contractual changeset apply"', () => applyChangesets(acme));
      await Then(`the command ${row.outcome}`, () => {
        switch (row.outcome) {
          case 'exits with a nonzero status, reports the OpenAPI mismatch and makes no edits':
            expect(acme.result.status).toBeGreaterThan(0);
            expect(acme.result.stderr).toMatch(/openapi|info\.version/i);
            expect(acme.result.stderr).toContain(payments);
            expect(acme.result.stderr).toMatch(/mismatch|sync|disagree/i);
            acme.expectUnchanged();
            expect(acme.state()).toEqual(acme.before);

            break;
          case 'succeeds and updates both Payments version.json and the npm package.json to 2.4.1':
            success(acme.result);
            expect(acme.data(root(payments) + 'version.json')).toEqual({ version: '2.4.1' });
            expect(acme.data(root(payments) + 'package.json')).toEqual({
              name: '@acme/payments-api',
              version: '2.4.1',
            });
            expect(pending(acme.dir)).toEqual([]);

            break;
          default:
            throw new Error('Unknown outcome: ' + row.outcome);
        }
      });
      await And('the Payments OpenAPI document remains byte-for-byte unchanged', () =>
        expect(acme.read(document)).toBe(acme.before.files[document])
      );
    });
  }
});
