// Provisional review record shared by the producer and registry journeys.
// Only the Acme fixture's known payload is selected, independently of the CLI.
import { createHash } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { readJSON } from './helpers.js';

function sha256(bytes: Buffer | string) {
  return createHash('sha256').update(bytes).digest('hex');
}

// Fixture metadata has string keys, simple JSON values and safe integers.
function canonical(value: unknown): string {
  if (Array.isArray(value)) return '[' + value.map(canonical).join(',') + ']';
  if (value && typeof value === 'object') {
    const object = value as Record<string, unknown>;
    return (
      '{' +
      Object.keys(object)
        .sort()
        .map((key) => JSON.stringify(key) + ':' + canonical(object[key]))
        .join(',') +
      '}'
    );
  }
  return JSON.stringify(value);
}

export function member(dir: string, name: string, registry?: string) {
  const root = join(dir, '.contractual/contracts', name);
  const { version } = readJSON(root, 'version.json') as { version: string };
  const entrypoint = ['openapi.yaml', 'openapi.json', 'schema.json'].find((file) =>
    existsSync(join(root, file))
  );
  if (!entrypoint) throw new Error('Missing fixture entrypoint for ' + name);
  const type = entrypoint === 'schema.json' ? 'json-schema' : 'openapi';
  const files = [
    [entrypoint, 'entrypoint'],
    ['components/Money.yaml', 'reference'],
    ['common/Currency.yaml', 'reference'],
    ['components/Stock.json', 'reference'],
    ['common/Count.json', 'reference'],
    ['guide.md', 'documentation'],
    ['LICENSE', 'license'],
  ]
    .filter(([file]) => existsSync(join(root, file)))
    .map(([file, role]) => {
      const bytes = readFileSync(join(root, file));
      const path = file === 'guide.md' ? 'docs/usage.md' : file;
      return { path, role, size: bytes.length, sha256: sha256(bytes) };
    })
    .sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0));
  const payload = { name, version, type, entrypoint, files };
  const metadata = existsSync(join(root, 'package.json'))
    ? (readJSON(root, 'package.json') as Record<string, unknown>)
    : {};
  for (const key of ['files', 'private', 'scripts', 'dependencies', 'contractual'])
    delete metadata[key];
  const digest = sha256(canonical({ ...payload, metadata }));
  const npm = metadata.name ? { name: String(metadata.name), registry } : undefined;
  return { ...payload, digest, ...(npm && { npm }) };
}
