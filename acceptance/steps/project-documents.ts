import path from 'node:path';
import {
  copyFixture,
  readJSON,
  readYAML,
  setupRepoWithConfig,
  writeFile,
} from '../support/helpers.js';

export const orderFile = 'json-schema/order-base.json';
export const petstoreFile = 'openapi/petstore-base.yaml';
export const order = { name: 'order-schema', type: 'json-schema', path: 'schemas/order.json' };
export const petstore = { name: 'petstore', type: 'openapi', path: 'specs/petstore.yaml' };
type Contract = Parameters<typeof setupRepoWithConfig>[1][number];

export function register(dir: string, ...contracts: Contract[]) {
  setupRepoWithConfig(dir, contracts);
  for (const contract of contracts) {
    const fixture = contract.type === 'openapi' ? petstoreFile : orderFile;
    copyFixture(fixture, path.join(dir, contract.path));
  }
}

export function saveRelease(dir: string, ...names: string[]) {
  const version = { version: '1.0.0', released: '2026-01-01T00:00:00Z' };
  const versions = Object.fromEntries(names.map((name) => [name, version]));
  writeFile(dir, '.contractual/versions.json', JSON.stringify(versions));
}

export function compareWithRelease(
  dir: string,
  contract: Contract,
  saved: string,
  current?: string
) {
  setupRepoWithConfig(dir, [contract]);
  const extension = contract.type === 'openapi' ? 'yaml' : 'json';
  copyFixture(saved, path.join(dir, '.contractual/snapshots', contract.name + '.' + extension));
  saveRelease(dir, contract.name);
  if (current) copyFixture(current, path.join(dir, contract.path));
}

export function versions(dir: string) {
  return readJSON(dir, '.contractual/versions.json') as Record<string, { version: string }>;
}

export function config(dir: string) {
  return readYAML(dir, 'contractual.yaml') as {
    contracts: (Contract & { generate?: string[] })[];
    versioning?: { mode?: string };
    changeset?: { autoDetect: boolean; requireOnPR: boolean };
    ai?: { provider: string; model?: string; features: Record<string, boolean> };
  };
}
