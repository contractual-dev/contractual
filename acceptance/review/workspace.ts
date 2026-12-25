import { existsSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { stringify } from 'yaml';
import { Registry, writes } from '../registry/verdaccio.js';
import { seed, download } from '../registry/packages.js';
import {
  Given,
  When,
  Then,
  expect,
  api,
  root,
  payments,
  orders,
  inventory,
  propose,
  quiet,
  success,
  type Checkout,
} from './acme.js';

const manifest = root(payments) + 'package.json',
  document = root(payments) + 'openapi.yaml';
const other = root(orders) + 'package.json',
  currency = root(payments) + 'common/Currency.yaml';
const money = root(payments) + 'components/Money.yaml';
const sync = ['contract', 'sync', payments];

Given('the native CLI runs without Node or npm in a clean checkout', ({ acme }) => {
  expect(readdirSync(acme.dir)).toEqual(['.git']);
});
Given(
  'Payments and Orders have version files declaring 2.4.0 and 1.8.2 respectively',
  ({ acme }) => {
    acme.pair();
    acme.config();
    acme.commit('Start Acme');
    acme.approve([payments, orders]);
  }
);
Given(/^Payments openapi\.yaml references components\/Money\.yaml$/, ({ acme }) => {
  expect(acme.read(document)).toContain('./components/Money.yaml');
});
Given(/^Money references \.\.\/common\/Currency\.yaml$/, ({ acme }) => acme.money(['currency']));
When('I lint Payments with "contractual contract lint"', ({ acme }) => {
  acme.run(['contract', 'lint', payments]);
});
Then('the valid documents pass the configured rules', ({ acme }) => {
  success(acme.result);
});
When('I remove Currency and lint Payments again', ({ acme }) => {
  acme.remember();
  acme.remove(currency);
  acme.run(['contract', 'lint', payments]);
});
Then('lint fails and points to the broken Currency reference in Money.yaml', ({ acme }) => {
  expect(acme.result.status).not.toBe(0);
  const text = acme.result.stderr + acme.result.stdout;
  const lines = acme.before.files[money].split('\n');
  const line = lines.findIndex((s) => s.includes('../common/Currency.yaml')) + 1;
  expect(line).toBeGreaterThan(0);
  // Either the exact source line or a pointer to the referencing property locates this error.
  const sourceLine = '(?:[:(]|#L|[ ,:]+line\\s+)' + line + '\\b';
  const pointer = '[^\\n]*properties[./]currency\\b';
  expect(text).toMatch(new RegExp('Money\\.yaml(?:' + sourceLine + '|' + pointer + ')', 'i'));
  expect(text).toContain('Currency.yaml');
  expect(text).toMatch(/missing|resolve|not found|no such file/i);
});
Then('neither run attempts a network lookup', ({ acme }) => acme.expectOffline(2));

Given('the Payments and Orders manifests still say 2.3.0 and 1.8.1 respectively', ({ acme }) => {
  acme.json(manifest, {
    name: '@acme/payments-api',
    version: '2.3.0',
    description: 'Payments contract',
    files: ['openapi.yaml', 'components'],
  });
  acme.json(other, { name: '@acme/orders-api', version: '1.8.1', license: 'MIT' });
  propose(acme.dir, 'later.md', { [payments]: 'patch', [orders]: 'minor' }, 'Review jointly');
});
Given(
  /^the Payments OpenAPI version is 1\.0\.0 with synchronization (enabled|disabled)$/,
  ({ acme }, setting) => {
    acme.write(document, stringify(api(payments, '1.0.0')));
    acme.config({ [payments]: { syncVersion: setting === 'enabled' } });
  }
);
Given('both contracts have pending changesets', ({ acme }) => {
  const pending = acme.read('.contractual/changesets/later.md');
  expect(pending).toContain(payments);
  expect(pending).toContain(orders);
});
When(/^I run "contractual contract sync (payments-api|--all)"$/, ({ acme }, target) => {
  acme.remember();
  acme.run(['contract', 'sync', target]);
});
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
Then('the only edit is the Payments manifest version changing to 2.4.0', ({ acme }) => {
  success(acme.result);
  expectManifestVersion(acme, manifest, '2.4.0');
  onlyChanged(acme, manifest);
});
When('I repeat the same sync', ({ acme }) => {
  acme.remember();
  acme.run(sync);
});
Then('every file remains byte-for-byte identical to the result of the first sync', ({ acme }) => {
  success(acme.result);
  expect(acme.state()).toEqual(acme.before);
});
Then('neither run makes a registry request', ({ acme }) => acme.expectOffline(2));
Then('the Payments manifest and OpenAPI version become 2.4.0', ({ acme }) => {
  success(acme.result);
  expectManifestVersion(acme, manifest, '2.4.0');
  expect(acme.data(document)).toEqual(api(payments, '2.4.0'));
});
Then('the Orders manifest version becomes 1.8.2', ({ acme }) => {
  expectManifestVersion(acme, other, '1.8.2');
});
Then('no other file, pending changeset or approval changes', ({ acme }) =>
  onlyChanged(acme, manifest, document, other)
);
Then('the CLI makes no registry request', ({ acme }) => acme.expectOffline(1));
Given('the Payments manifest version needs repair', ({ acme }) => acme.manifest(payments, '2.3.0'));
When(
  /^I request a sync (without a name or --all|for Payments with malformed version.json|for Payments with no version.json)$/,
  ({ acme }, condition: string) => {
    const path = root(payments) + 'version.json';
    if (condition.includes('malformed')) acme.write(path, '{"version":');
    if (condition.includes('with no')) acme.remove(path);
    acme.run(condition.startsWith('without') ? sync.slice(0, 2) : sync);
  }
);
Then(
  /^the command fails for (missing selection|invalid version authority|missing version authority) without editing files or contacting a registry$/,
  ({ acme }, reason: string) => {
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

Given(
  'Payments has nested documents, previous approvals and a published package',
  async ({ acme }) => {
    const registry = (acme.registry = await Registry.start(acme.base));
    acme.payload = await seed(registry, '2.4.0');
    acme.money(['currency']);
    acme.manifest(payments, '2.4.0');
    acme.write(root(payments) + '.notes', 'keep\r\n');
    registry.requests.length = 0;
  }
);
Given('no pending change or service declaration references Payments', ({ acme }) => {
  propose(acme.dir, 'later.md', { [orders]: 'patch' }, 'Orders only');
  acme.remember();
});
When(
  /^I use "contractual contract remove" for Payments (with the default destination|with the destination archive\/payments-api\/)$/,
  async ({ acme }, choice: string) => {
    const destination = choice.includes('archive')
      ? ['--destination', 'archive/payments-api/']
      : [];
    await acme.online(
      ['contract', 'remove', payments, ...destination],
      acme.registry!.env('reader', ['git'])
    );
  }
);
Then(
  /^every relative path and byte from Payments is preserved under (\S+) at the repository root$/,
  ({ acme }, destination: string) => {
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
Then('only Orders is still discovered and its files are unchanged', async ({ acme }) => {
  const out = success(
    await acme.online(['contract', 'list'], acme.registry!.env('reader', ['git']))
  );
  expect(out).toContain(orders);
  expect(out).not.toContain(payments);
  expect(readdirSync(join(acme.dir, '.contractual/contracts'))).toEqual([orders]);
});
Then('prior approvals remain intact and no registry write was attempted', async ({ acme }) => {
  expect(acme.refs()).toEqual(acme.before.refs);
  expect(writes(acme.registry!.requests)).toEqual([]);
  expect((await download(acme.registry!, payments, '2.4.0')).bytes.equals(acme.payload!)).toBe(
    true
  );
});
const blockers = {
  'a missing local Inventory contract': /missing|unknown|not found|no .*contract/i,
  'a destination file that would be overwritten': /exist|overwrite|destination|conflict/i,
  'a pending changeset shared with Orders': /changeset|shared\.md/i,
  'a service declaration referring to Payments': /service|checkout/i,
};
Given(/^the only blocker is (.+)$/, ({ acme }, blocker: string) => {
  if (blocker.includes('destination')) acme.write('payments-api/openapi.yaml', 'keep me');
  if (blocker.includes('changeset'))
    propose(acme.dir, 'shared.md', { [payments]: 'minor', [orders]: 'patch' }, 'Joint');
  if (blocker.includes('service'))
    acme.write(
      'contractual.yaml',
      stringify({ services: [{ name: 'checkout', consumes: [payments] }] })
    );
});
When(/^I request removal of (Inventory|Payments)$/, ({ acme }, name) => {
  acme.run(['contract', 'remove', name === 'Inventory' ? inventory : payments]);
});
Then(/^removal fails and identifies (.+)$/, ({ acme }, blocker: keyof typeof blockers) => {
  expect(acme.result.status).not.toBe(0);
  expect(acme.result.stderr).toContain(blocker.includes('Inventory') ? inventory : payments);
  expect(acme.result.stderr).toMatch(blockers[blocker]);
});
Then(
  'neither contract directory, the destination, contractual.yaml nor any changeset changes',
  ({ acme }) => acme.expectUnchanged()
);
Then('the CLI makes no registry write', ({ acme }) => acme.expectOffline(1));

const init = ['package', 'init', payments];
Given('Payments at 2.4.0 and Orders at 1.8.2 are Git-only', ({ acme }) => {
  acme.pair();
  acme.config();
  acme.commit('Acme');
  acme.approve([payments, orders]);
});
Given('I monitor registry writes and the existing approval history', ({ acme }) => acme.remember());
When('I run "contractual package init" for Payments', async ({ acme }) => {
  acme.begin(init);
  await acme.prompt(/@[\w.-]+\/payments-api/);
});
When('I replace its suggestion with {string} and confirm', async ({ acme }, name) => {
  acme.answer(name);
  await acme.prompt(/confirm|[yn]\/[yn]/i);
  expect(existsSync(join(acme.dir, manifest))).toBe(false);
  await acme.complete('y');
});
Then('only the Payments directory gains a package.json', ({ acme }) => {
  success(acme.result);
  onlyChanged(acme, manifest);
});
Then('it names {string} at version 2.4.0', ({ acme }, name) => {
  expect(acme.data(manifest)).toMatchObject({ name, version: '2.4.0' });
});
Then('there are no registry writes or new approvals', ({ acme }) => {
  acme.expectOffline(1);
  expect(acme.refs()).toEqual(acme.before.refs);
});
When(
  /^I run "contractual package init" for Payments (without confirming the suggested name|unattended without an explicit package name|with the unscoped package name payments-api)$/,
  async ({ acme }, choice: string) => {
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
  }
);
Then('neither contract opts into npm', ({ acme }) => expect(acme.state()).toEqual(acme.before));
When('I initialize the Payments package unattended as {string}', ({ acme }, name) => {
  acme.run([...init, '-y', '--package-name', name]);
});
Then('only Payments gets a package manifest for {string} at 2.4.0', ({ acme }, name) => {
  success(acme.result);
  onlyChanged(acme, manifest);
  expect(acme.data(manifest)).toMatchObject({ name, version: '2.4.0' });
});
Then('there are no prompts, registry writes or new approvals', ({ acme }) => {
  expect(acme.result.stdout + acme.result.stderr).not.toMatch(quiet);
  acme.expectOffline(1);
  expect(acme.refs()).toEqual(acme.before.refs);
});
