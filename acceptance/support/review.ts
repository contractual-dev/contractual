import path from 'node:path';
import { expect } from '@playwright/test';
import {
  copyFixture,
  listFiles,
  readFile,
  readJSON,
  setupRepoWithConfig,
  writeFile,
} from './helpers.js';

type Versions = Record<string, { version: string; released?: string }>;
export type Contract = Parameters<typeof setupRepoWithConfig>[1][number];

export function versions(dir: string): Versions {
  return readJSON(dir, '.contractual/versions.json') as Versions;
}

export function record(dir: string, current: Record<string, string>) {
  const entries: Versions = {};
  for (const [name, version] of Object.entries(current)) {
    entries[name] = { version, released: '2026-01-01T00:00:00Z' };
  }
  writeFile(dir, '.contractual/versions.json', JSON.stringify(entries));
}

export function fixture(dir: string, source: string, target: string) {
  copyFixture(source, path.join(dir, target));
}

export function schema(name: string, file = name.replace(/-schema$/, '')): Contract {
  return { name, type: 'json-schema', path: 'schemas/' + file + '.json' };
}

export function schemas(dir: string, current: Record<string, string>, snapshots = false) {
  const contracts = Object.keys(current).map((name) => schema(name));
  setupRepoWithConfig(dir, contracts);
  for (const contract of contracts) {
    fixture(dir, 'json-schema/order-base.json', contract.path);
    if (snapshots)
      fixture(
        dir,
        'json-schema/order-base.json',
        '.contractual/snapshots/' + contract.name + '.json'
      );
  }
  record(dir, current);
}

export function order(dir: string, variant = 'base', breaking?: false) {
  setupRepoWithConfig(dir, [{ ...schema('order-schema'), breaking }]);
  fixture(dir, 'json-schema/order-base.json', '.contractual/snapshots/order-schema.json');
  editOrder(dir, variant);
  record(dir, { 'order-schema': '1.0.0' });
}

export function editOrder(dir: string, variant: string) {
  fixture(dir, 'json-schema/order-' + variant + '.json', 'schemas/order.json');
}

export function propose(
  dir: string,
  file: string,
  bumps: Record<string, string>,
  description: string
) {
  const lines = Object.entries(bumps).map(([name, bump]) => JSON.stringify(name) + ': ' + bump);
  writeFile(
    dir,
    '.contractual/changesets/' + file,
    ['---', ...lines, '---', description, ''].join('\n')
  );
}

export function pending(dir: string) {
  return listFiles(dir, '.contractual/changesets').filter((name) => name.endsWith('.md'));
}

export function proposal(dir: string) {
  const files = pending(dir);
  expect(files.length).toBeGreaterThan(0);
  return readFile(dir, '.contractual/changesets/' + files[0]);
}
