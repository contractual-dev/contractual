import { test as base } from './lab.js';
import { Feature } from '../mapper/mapper.js';
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync, readdirSync, realpathSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import {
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

function locked(cwd: string, version: string) {
  expect(json(cwd).dependencies[scoped()]).toBe(version);
  const lock = json(cwd, 'package-lock.json');
  expect(lock.packages[''].dependencies[scoped()]).toBe(version);
  expect(lock.packages['node_modules/' + scoped()].version).toBe(version);
  expect(json(installed(cwd)).version).toBe(version);
}

Feature(base, 'acceptance/features/registry-native-tools.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Open a live local edit through an npm link'),
    async ({ Given, When, Then, And, lab }) => {
      await Given(
        'Payments has a dedicated npm manifest and openapi.yaml at its root',
        async () => {
          source(lab.producer, payments, '2.4.0');
          put(lab.consumer, 'package.json', { name: 'checkout', private: true });
          lab.reader = isolated(lab.root);
        }
      );
      await When(
        'Checkout links that directory with npm and the developer edits the Payments entrypoint',
        async () => {
          const dir = join(lab.producer, contractPath());
          await npm(lab.consumer, lab.reader, 'link', dir, '--offline');
          put(
            dir,
            'openapi.yaml',
            readFileSync(join(dir, 'openapi.yaml'), 'utf8').replace(
              'payments-api',
              'edited Payments'
            )
          );
        }
      );
      await Then(
        'the linked root entrypoint exposes the current edits and resolves the original nested references',
        async () => {
          const dir = installed(lab.consumer);
          expect(realpathSync(dir)).toEqual(realpathSync(join(lab.producer, contractPath())));
          expect(readFileSync(join(dir, 'openapi.yaml'), 'utf8')).toContain('edited Payments');
          offline(dir);
        }
      );
      await And('no export, watcher or Contractual dependency store is required', async () => {
        expect(readdirSync(join(lab.producer, '.contractual'))).toEqual(['contracts']);
        expect(existsSync(join(lab.producer, 'dist'))).toBe(false);
        expect(existsSync(join(lab.consumer, '.contractual'))).toBe(false);
      });
    }
  );

  test(
    ...Scenario("The application's native manifest and lockfile control dependency resolution"),
    async ({ Given, And, When, Then, lab }) => {
      await Given(
        'Checkout uses npm to pin @acme/payments-api at 2.4.0 from registry A',
        async () => {
          await lab.start();
          await seed(lab.registry, '2.4.0');
          put(lab.consumer, 'package.json', { name: 'checkout', private: true });
          await npm(lab.consumer, lab.reader, 'install', '--save-exact', scoped() + '@2.4.0');
          locked(lab.consumer, '2.4.0');
          rmSync(join(lab.consumer, 'node_modules'), { recursive: true });
        }
      );
      await And('A also offers Payments 3.0.0', async () => {
        await seed(lab.registry, '3.0.0');
      });
      await When('Checkout performs a clean locked install with npm', async () => {
        lab.reader = lab.registry.env('reader');
        expect(readdirSync(lab.reader.npm_config_cache!)).toEqual([]);
        await npm(lab.consumer, lab.reader, 'ci');
      });
      await Then('the resolved version is 2.4.0', async () => {
        locked(lab.consumer, '2.4.0');
      });
      await When(
        'Checkout explicitly updates to 3.0.0 and subsequently removes Payments using npm',
        async () => {
          await npm(lab.consumer, lab.reader, 'install', '--save-exact', scoped() + '@3.0.0');
          locked(lab.consumer, '3.0.0');
          lab.version = json(installed(lab.consumer)).version;
          await npm(lab.consumer, lab.reader, 'uninstall', scoped());
        }
      );
      await Then('the native dependency and lockfile reflect each requested change', async () => {
        expect(lab.version).toBe('3.0.0');
        expect(json(lab.consumer).dependencies?.[scoped()]).toBeUndefined();
        expect(
          json(lab.consumer, 'package-lock.json').packages['node_modules/' + scoped()]
        ).toBeUndefined();
        expect(existsSync(installed(lab.consumer))).toBe(false);
      });
      await And('no Contractual lockfile or install step is involved', async () => {
        expect(readdirSync(lab.consumer).sort()).toEqual([
          'node_modules',
          'package-lock.json',
          'package.json',
        ]);
        expect(readdirSync(lab.reader.PATH!).sort()).toEqual(['git', 'node', 'npm']);
      });
    }
  );

  test(
    ...Scenario('Read one version without adding a dependency'),
    async ({ Given, When, Then, And, lab }) => {
      await Given(
        'Reporting can download @acme/payments-api at 2.4.0 from registry A',
        async () => {
          await lab.start();
          lab.archive = await seed(lab.registry, '2.4.0');
          put(lab.consumer, 'package.json', { name: 'reporting', private: true });
          await npm(lab.consumer, lab.reader, 'install', '--package-lock-only');
          lab.saveReader();
        }
      );
      await When('Reporting downloads that exact archive with npm', async () => {
        const file = await npm(lab.root, lab.reader, 'pack', scoped() + '@2.4.0', '--silent');
        expect(readFileSync(join(lab.root, file)).equals(lab.archive)).toBe(true);
        execFileSync('tar', ['-xzf', file], { cwd: lab.root });
      });
      await Then('its root entrypoint and references can be opened together offline', async () => {
        offline(join(lab.root, 'package'));
      });
      await And("the application's manifest and lockfile are unchanged", async () => {
        expect(snapshot(lab.consumer)).toEqual(lab.beforeConsumer);
      });
    }
  );
});
