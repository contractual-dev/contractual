import {
  test as base,
  expect,
  api,
  root,
  payments,
  orders,
  inventory,
  propose,
  success,
  type Checkout,
} from './acme.js';
import { Feature } from '../mapper/mapper.js';
import { readdirSync } from 'node:fs';
import { join } from 'node:path';
import { stringify } from 'yaml';
import { Registry, writes } from '../registry/verdaccio.js';
import { seed, download } from '../registry/packages.js';

const manifest = root(payments) + 'package.json',
  document = root(payments) + 'openapi.yaml';

const other = root(orders) + 'package.json',
  currency = root(payments) + 'common/Currency.yaml';

const money = root(payments) + 'components/Money.yaml';

const sync = ['contract', 'sync', payments];

function onlyChanged(acme: Checkout, ...targets: string[]) {
  const after = acme.state();
  const expected = { ...acme.before.files };
  for (const target of targets) {
    expect(after.files[target]).not.toEqual(expected[target]);
    expected[target] = after.files[target];
  }
  expect(after).toEqual({ ...acme.before, files: expected });
}

function expectManifestVersion(acme: Checkout, path: string, version: string) {
  expect(acme.data(path)).toEqual({ ...JSON.parse(acme.before.files[path]), version });
}

const blockers = {
  'a missing local Inventory contract': /missing|unknown|not found|no .*contract/i,
  'a destination file that would be overwritten': /exist|overwrite|destination|conflict/i,
  'a pending changeset shared with Orders': /changeset|shared\.md/i,
  'a service declaration referring to Payments': /service|checkout/i,
};

function setupStaleManifests(acme: Checkout) {
  acme.json(manifest, {
    name: '@acme/payments-api',
    version: '2.3.0',
    description: 'Payments contract',
    files: ['openapi.yaml', 'components'],
  });
  acme.json(other, { name: '@acme/orders-api', version: '1.8.1', license: 'MIT' });
  propose(acme.dir, 'later.md', { [payments]: 'patch', [orders]: 'minor' }, 'Review jointly');
}

function configureVersionSync(acme: Checkout, setting: string) {
  acme.write(document, stringify(api(payments, '1.0.0')));
  acme.config({ [payments]: { syncVersion: setting === 'enabled' } });
}

function syncContracts(acme: Checkout, target: string) {
  acme.remember();
  acme.run(['contract', 'sync', target]);
}

Feature(
  base,
  'acceptance/features/workspace-edit.feature',
  ({ test, Background, Scenario, Examples }) => {
    Background(async ({ Given, And, acme }) => {
      await Given('the native CLI runs without Node or npm in a clean checkout', () => {
        expect(readdirSync(acme.dir)).toEqual(['.git']);
      });
      await And(
        'Payments and Orders have version files declaring 2.4.0 and 1.8.2 respectively',
        () => {
          acme.pair();
          acme.config();
          acme.commit('Start Acme');
          acme.approve([payments, orders]);
        }
      );
    });

    test(
      ...Scenario('Lint a nested reference relative to its own document'),
      async ({ Given, And, When, Then, acme }) => {
        await Given('Payments openapi.yaml references components/Money.yaml', () => {
          expect(acme.read(document)).toContain('./components/Money.yaml');
        });
        await And('Money references ../common/Currency.yaml', () => acme.money(['currency']));
        await When('I lint Payments with "contractual contract lint"', () => {
          acme.run(['contract', 'lint', payments]);
        });
        await Then('the valid documents pass the configured rules', () => {
          success(acme.result);
        });
        await When('I remove Currency and lint Payments again', () => {
          acme.remember();
          acme.remove(currency);
          acme.run(['contract', 'lint', payments]);
        });
        await Then('lint fails and points to the broken Currency reference in Money.yaml', () => {
          expect(acme.result.status).not.toBe(0);
          const text = acme.result.stderr + acme.result.stdout;
          const lines = acme.before.files[money].split('\n');
          const line = lines.findIndex((s) => s.includes('../common/Currency.yaml')) + 1;
          expect(line).toBeGreaterThan(0);
          // Either the exact source line or a pointer to the referencing property locates this error.
          const sourceLine = '(?:[:(]|#L|[ ,:]+line\\s+)' + line + '\\b';
          const pointer = '[^\\n]*properties[./]currency\\b';
          expect(text).toMatch(
            new RegExp('Money\\.yaml(?:' + sourceLine + '|' + pointer + ')', 'i')
          );
          expect(text).toContain('Currency.yaml');
          expect(text).toMatch(/missing|resolve|not found|no such file/i);
        });
        await And('neither run attempts a network lookup', () => acme.expectOffline(2));
      }
    );

    test(
      ...Scenario('Repair only the selected contract'),
      async ({ Given, And, When, Then, acme }) => {
        await Given(
          'the Payments and Orders manifests still say 2.3.0 and 1.8.1 respectively',
          () => setupStaleManifests(acme)
        );
        await And('the Payments OpenAPI version is 1.0.0 with synchronization disabled', () =>
          configureVersionSync(acme, 'disabled')
        );
        await And('both contracts have pending changesets', () => {
          const pending = acme.read('.contractual/changesets/later.md');
          expect(pending).toContain(payments);
          expect(pending).toContain(orders);
        });
        await When('I run "contractual contract sync payments-api"', () =>
          syncContracts(acme, 'payments-api')
        );
        await Then('the only edit is the Payments manifest version changing to 2.4.0', () => {
          success(acme.result);
          expectManifestVersion(acme, manifest, '2.4.0');
          onlyChanged(acme, manifest);
        });
        await When('I repeat the same sync', () => {
          acme.remember();
          acme.run(sync);
        });
        await Then(
          'every file remains byte-for-byte identical to the result of the first sync',
          () => {
            success(acme.result);
            expect(acme.state()).toEqual(acme.before);
          }
        );
        await And('neither run makes a registry request', () => acme.expectOffline(2));
      }
    );

    test(
      ...Scenario('Repair all contracts from their individual version files'),
      async ({ Given, And, When, Then, acme }) => {
        await Given(
          'the Payments and Orders manifests still say 2.3.0 and 1.8.1 respectively',
          () => setupStaleManifests(acme)
        );
        await And('the Payments OpenAPI version is 1.0.0 with synchronization enabled', () =>
          configureVersionSync(acme, 'enabled')
        );
        await When('I run "contractual contract sync --all"', () => syncContracts(acme, '--all'));
        await Then('the Payments manifest and OpenAPI version become 2.4.0', () => {
          success(acme.result);
          expectManifestVersion(acme, manifest, '2.4.0');
          expect(acme.data(document)).toEqual(api(payments, '2.4.0'));
        });
        await And('the Orders manifest version becomes 1.8.2', () => {
          expectManifestVersion(acme, other, '1.8.2');
        });
        await And('no other file, pending changeset or approval changes', () =>
          onlyChanged(acme, manifest, document, other)
        );
        await And('the CLI makes no registry request', () => acme.expectOffline(1));
      }
    );

    for (const example of Examples('Refuse repair without a valid selection and authority')) {
      test(...example, async ({ Given, When, Then, row, acme }) => {
        await Given('the Payments manifest version needs repair', () =>
          acme.manifest(payments, '2.3.0')
        );
        await When(`I request a sync ${row.condition}`, () => {
          const condition = row.condition;

          const path = root(payments) + 'version.json';
          if (condition.includes('malformed')) acme.write(path, '{"version":');
          if (condition.includes('with no')) acme.remove(path);
          acme.run(condition.startsWith('without') ? sync.slice(0, 2) : sync);
        });
        await Then(
          `the command fails for ${row.reason} without editing files or contacting a registry`,
          () => {
            const reason = row.reason;

            expect(acme.result.status).not.toBe(0);
            if (reason === 'missing selection') expect(acme.result.stderr).toContain('--all');
            else {
              expect(acme.result.stderr).toContain('version.json');
              expect(acme.result.stderr).toMatch(
                reason.startsWith('invalid')
                  ? /invalid|malformed|parse|unexpected/i
                  : /missing|no such|not found|required/i
              );
            }
            acme.expectUnchanged();
            acme.expectOffline(1);
          }
        );
      });
    }

    for (const example of Examples('Move Payments out of discovery without losing its files')) {
      test(...example, async ({ Given, And, When, Then, row, acme }) => {
        await Given(
          'Payments has nested documents, previous approvals and a published package',
          async () => {
            const registry = (acme.registry = await Registry.start(acme.base));
            acme.payload = await seed(registry, '2.4.0');
            acme.money(['currency']);
            acme.manifest(payments, '2.4.0');
            acme.write(root(payments) + '.notes', 'keep\r\n');
            registry.requests.length = 0;
          }
        );
        await And('no pending change or service declaration references Payments', () => {
          propose(acme.dir, 'later.md', { [orders]: 'patch' }, 'Orders only');
          acme.remember();
        });
        await When(`I use "contractual contract remove" for Payments ${row.choice}`, async () => {
          const choice = row.choice;

          const destination = choice.includes('archive')
            ? ['--destination', 'archive/payments-api/']
            : [];
          await acme.online(
            ['contract', 'remove', payments, ...destination],
            acme.registry!.env('reader', ['git'])
          );
        });
        await Then(
          `every relative path and byte from Payments is preserved under ${row.destination} at the repository root`,
          () => {
            const destination = row.destination;

            success(acme.result);
            const expected = Object.fromEntries(
              Object.entries(acme.before.files).map(([path, value]) => [
                path.replace(root(payments), destination),
                value,
              ])
            );
            expect(acme.state().files).toEqual(expected);
          }
        );
        await And('only Orders is still discovered and its files are unchanged', async () => {
          const out = success(
            await acme.online(['contract', 'list'], acme.registry!.env('reader', ['git']))
          );
          expect(out).toContain(orders);
          expect(out).not.toContain(payments);
          expect(readdirSync(join(acme.dir, '.contractual/contracts'))).toEqual([orders]);
        });
        await And('prior approvals remain intact and no registry write was attempted', async () => {
          expect(acme.refs()).toEqual(acme.before.refs);
          expect(writes(acme.registry!.requests)).toEqual([]);
          expect(
            (await download(acme.registry!, payments, '2.4.0')).bytes.equals(acme.payload!)
          ).toBe(true);
        });
      });
    }

    for (const example of Examples('Stop before a destructive or unresolved move')) {
      test(...example, async ({ Given, When, Then, And, row, acme }) => {
        await Given(`the only blocker is ${row.blocker}`, () => {
          const blocker = row.blocker;

          if (blocker.includes('destination')) acme.write('payments-api/openapi.yaml', 'keep me');
          if (blocker.includes('changeset'))
            propose(acme.dir, 'shared.md', { [payments]: 'minor', [orders]: 'patch' }, 'Joint');
          if (blocker.includes('service'))
            acme.write(
              'contractual.yaml',
              stringify({ services: [{ name: 'checkout', consumes: [payments] }] })
            );
        });
        await When(`I request removal of ${row.contract}`, () => {
          const name = row.contract;

          acme.run(['contract', 'remove', name === 'Inventory' ? inventory : payments]);
        });
        await Then(`removal fails and identifies ${row.blocker}`, () => {
          const blocker = row.blocker as keyof typeof blockers;

          expect(acme.result.status).not.toBe(0);
          expect(acme.result.stderr).toContain(
            blocker.includes('Inventory') ? inventory : payments
          );
          expect(acme.result.stderr).toMatch(blockers[blocker]);
        });
        await And(
          'neither contract directory, the destination, contractual.yaml nor any changeset changes',
          () => acme.expectUnchanged()
        );
        await And('the CLI makes no registry write', () => acme.expectOffline(1));
      });
    }
  }
);
