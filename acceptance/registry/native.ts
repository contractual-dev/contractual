import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync, readdirSync, realpathSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from './lab.js';
import {
  consume,
  inventory,
  contractPath,
  installed,
  json,
  npm,
  offline,
  payments,
  put,
  scoped,
  seed,
  snapshot,
  source,
} from './packages.js';
import { isolated } from './verdaccio.js';

Given('Payments has a dedicated npm manifest and openapi.yaml at its root', async ({ lab }) => {
  source(lab.producer, payments, '2.4.0');
  put(lab.consumer, 'package.json', { name: 'checkout', private: true });
  lab.reader = isolated(lab.root);
});
When(
  'Checkout links that directory with npm and the developer edits the Payments entrypoint',
  async ({ lab }) => {
    const dir = join(lab.producer, contractPath());
    await npm(lab.consumer, lab.reader, 'link', dir, '--offline');
    put(
      dir,
      'openapi.yaml',
      readFileSync(join(dir, 'openapi.yaml'), 'utf8').replace('payments-api', 'edited Payments')
    );
  }
);
Then(
  'the linked root entrypoint exposes the current edits and resolves the original nested references',
  async ({ lab }) => {
    const dir = installed(lab.consumer);
    expect(realpathSync(dir)).toEqual(realpathSync(join(lab.producer, contractPath())));
    expect(readFileSync(join(dir, 'openapi.yaml'), 'utf8')).toContain('edited Payments');
    offline(dir);
  }
);
Then('no export, watcher or Contractual dependency store is required', async ({ lab }) => {
  expect(readdirSync(join(lab.producer, '.contractual'))).toEqual(['contracts']);
  expect(existsSync(join(lab.producer, 'dist'))).toBe(false);
  expect(existsSync(join(lab.consumer, '.contractual'))).toBe(false);
});
function locked(cwd: string, version: string) {
  expect(json(cwd).dependencies[scoped()]).toBe(version);
  const lock = json(cwd, 'package-lock.json');
  expect(lock.packages[''].dependencies[scoped()]).toBe(version);
  expect(lock.packages['node_modules/' + scoped()].version).toBe(version);
  expect(json(installed(cwd)).version).toBe(version);
}
Given('Checkout uses npm to pin @acme\\/payments-api at 2.4.0 from registry A', async ({ lab }) => {
  await lab.start();
  await seed(lab.registry, '2.4.0');
  put(lab.consumer, 'package.json', { name: 'checkout', private: true });
  await npm(lab.consumer, lab.reader, 'install', '--save-exact', scoped() + '@2.4.0');
  locked(lab.consumer, '2.4.0');
  rmSync(join(lab.consumer, 'node_modules'), { recursive: true });
});
Given('A also offers Payments 3.0.0', async ({ lab }) => {
  await seed(lab.registry, '3.0.0');
});
When('Checkout performs a clean locked install with npm', async ({ lab }) => {
  lab.reader = lab.registry.env('reader');
  expect(readdirSync(lab.reader.npm_config_cache!)).toEqual([]);
  await npm(lab.consumer, lab.reader, 'ci');
});
Then('the resolved version is 2.4.0', async ({ lab }) => {
  locked(lab.consumer, '2.4.0');
});
When(
  'Checkout explicitly updates to 3.0.0 and subsequently removes Payments using npm',
  async ({ lab }) => {
    await npm(lab.consumer, lab.reader, 'install', '--save-exact', scoped() + '@3.0.0');
    locked(lab.consumer, '3.0.0');
    lab.version = json(installed(lab.consumer)).version;
    await npm(lab.consumer, lab.reader, 'uninstall', scoped());
  }
);
Then('the native dependency and lockfile reflect each requested change', async ({ lab }) => {
  expect(lab.version).toBe('3.0.0');
  expect(json(lab.consumer).dependencies?.[scoped()]).toBeUndefined();
  expect(
    json(lab.consumer, 'package-lock.json').packages['node_modules/' + scoped()]
  ).toBeUndefined();
  expect(existsSync(installed(lab.consumer))).toBe(false);
});
Then('no Contractual lockfile or install step is involved', async ({ lab }) => {
  expect(readdirSync(lab.consumer).sort()).toEqual([
    'node_modules',
    'package-lock.json',
    'package.json',
  ]);
  // A clean native consumer can also open nested JSON Schema references.
  await seed(lab.registry, '1.1.0', inventory);
  const dir = installed(await consume(lab.registry, scoped(inventory) + '@1.1.0'), inventory);
  const entry = json(dir, 'schema.json');
  expect(entry.properties.stock.$ref).toBe('components/Stock.json');
  const stock = json(dir, entry.properties.stock.$ref);
  expect(stock.properties.count.$ref).toBe('../common/Count.json');
  expect(json(join(dir, 'components'), stock.properties.count.$ref)).toEqual({
    type: 'integer',
    minimum: 0,
  });
  expect(readdirSync(lab.reader.PATH!).sort()).toEqual(['git', 'node', 'npm']);
});
Given('Reporting can download @acme\\/payments-api at 2.4.0 from registry A', async ({ lab }) => {
  await lab.start();
  lab.archive = await seed(lab.registry, '2.4.0');
  put(lab.consumer, 'package.json', { name: 'reporting', private: true });
  await npm(lab.consumer, lab.reader, 'install', '--package-lock-only');
  lab.saveReader();
});
When('Reporting downloads that exact archive with npm', async ({ lab }) => {
  const file = await npm(lab.root, lab.reader, 'pack', scoped() + '@2.4.0', '--silent');
  expect(readFileSync(join(lab.root, file)).equals(lab.archive)).toBe(true);
  execFileSync('tar', ['-xzf', file], { cwd: lab.root });
});
Then('its root entrypoint and references can be opened together offline', async ({ lab }) => {
  offline(join(lab.root, 'package'));
});
Then("the application's manifest and lockfile are unchanged", async ({ lab }) => {
  expect(snapshot(lab.consumer)).toEqual(lab.beforeConsumer);
});
