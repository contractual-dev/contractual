import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  chmodSync,
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  readlinkSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { expect } from '@playwright/test';
import { parse } from 'yaml';
import { member } from '../support/approval.js';
import type { Registry } from './verdaccio.js';

export const payments = 'payments-api',
  orders = 'orders-api',
  inventory = 'inventory-api';
export const scoped = (name = payments) => '@acme/' + name;
export const contractPath = (name = payments) => '.contractual/contracts/' + name;
export const installed = (cwd: string, name = payments) => join(cwd, 'node_modules', scoped(name));
export const json = (dir: string, file = 'package.json') =>
  JSON.parse(readFileSync(join(dir, file), 'utf8'));
export const sha = (data: Buffer) => createHash('sha256').update(data).digest('hex');
export function put(dir: string, path: string, value: unknown) {
  mkdirSync(dirname(join(dir, path)), { recursive: true });
  writeFileSync(
    join(dir, path),
    typeof value === 'string' || Buffer.isBuffer(value)
      ? value
      : JSON.stringify(value, null, 2) + '\n'
  );
}
export function snapshot(dir: string) {
  const files: Record<string, string> = {};
  for (const name of readdirSync(dir, { recursive: true, encoding: 'utf8' }).sort()) {
    if (name === '.git' || name.startsWith('.git/')) continue;
    const path = join(dir, name);
    const stat = lstatSync(path);
    files[name] =
      stat.mode +
      '/' +
      (stat.isSymbolicLink()
        ? readlinkSync(path)
        : stat.isDirectory()
          ? 'dir'
          : sha(readFileSync(path)));
  }
  return files;
}

export type Result = { code: number; stdout: string; stderr: string };
export async function run(
  file: string,
  args: string[],
  cwd: string,
  env: NodeJS.ProcessEnv
): Promise<Result> {
  return new Promise((resolve, reject) => {
    const child = spawn(file, args, {
      cwd,
      env,
      timeout: 40_000,
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    let stdout = '',
      stderr = '';
    child.stdout.setEncoding('utf8').on('data', (data) => {
      stdout += data;
    });
    child.stderr.setEncoding('utf8').on('data', (data) => {
      stderr += data;
    });
    child.once('error', reject);
    child.once('close', (code, signal) => {
      if (code === null) reject(Error('Child terminated by ' + signal));
      else resolve({ code, stdout, stderr });
    });
  });
}
export async function npm(cwd: string, env: NodeJS.ProcessEnv, ...args: string[]) {
  if (new URL(env.npm_config_registry!).hostname !== '127.0.0.1')
    throw Error('Expected loopback registry');
  const result = await run('npm', args, cwd, env);
  expect(result.code, 'npm ' + args[0] + ' failed: ' + result.stderr).toBe(0);
  return result.stdout.trim();
}

export function source(
  dir: string,
  name: string,
  version: string,
  extra = {},
  alternative = false
) {
  const root = join(dir, contractPath(name));
  put(root, 'version.json', { version });
  put(root, 'package.json', {
    name: scoped(name),
    version,
    description: 'Acme ' + name,
    license: 'MIT',
    ...extra,
  });
  if (name === inventory) {
    put(root, 'schema.json', {
      $schema: 'https://json-schema.org/draft/2020-12/schema',
      type: 'object',
      properties: { stock: { $ref: 'components/Stock.json' } },
    });
    put(root, 'components/Stock.json', {
      type: 'object',
      properties: { count: { $ref: '../common/Count.json' } },
    });
    put(root, 'common/Count.json', { type: 'integer', minimum: 0 });
    return root;
  }
  const legacy =
    version === '2.4.0'
      ? { '/legacy-payments': { get: { responses: { '200': { description: 'OK' } } } } }
      : {};
  put(root, 'openapi.yaml', {
    openapi: '3.0.3',
    info: { title: name, version: '1.0.0' },
    paths: legacy,
    components: { schemas: { Money: { $ref: './components/Money.yaml' } } },
  });
  put(
    root,
    'components/Money.yaml',
    'type: object\nproperties:\n  currency:\n    $ref: ../common/Currency.yaml\n'
  );
  put(root, 'common/Currency.yaml', 'type: string\nenum: [USD, EUR]\n');
  if (name === payments) {
    put(root, 'guide.md', alternative ? '# Alternative\n' : '# Use Payments\n');
    put(root, 'LICENSE', 'SPDX-License-Identifier: MIT\n');
  }
  return root;
}

// Only the checked-in Acme paths are opened. No fetching or Contractual resolver.
export function offline(root: string) {
  const open = (path: string) => parse(readFileSync(path, 'utf8'));
  const entry = open(join(root, 'openapi.yaml'));
  const money = entry.components.schemas.Money.$ref;
  expect(money).toBe('./components/Money.yaml');
  const path = resolve(root, money);
  const currency = open(path).properties.currency.$ref;
  expect(currency).toBe('../common/Currency.yaml');
  expect(open(resolve(dirname(path), currency))).toEqual({ type: 'string', enum: ['USD', 'EUR'] });
}
export function guide(name: string, version: string) {
  const file = name === inventory ? 'schema.json' : 'openapi.yaml';
  return (
    '# ' + name + ' ' + version + '\n\nOpen `' + file + '`. Keep all referenced files together.\n'
  );
}

export type Approval = {
  producer: string;
  id: string;
  commit: string;
  members: ReturnType<typeof member>[];
};
export function manifest(approval: Approval, name: string) {
  const item = approval.members.find((m) => m.name === name)!;
  const marker = {
    formatVersion: '0.1.0',
    type: item.type,
    contract: name,
    entrypoint: item.entrypoint,
  };
  const source = {
    repository: approval.producer,
    path: contractPath(name),
    commit: approval.commit,
    releaseId: approval.id,
  };
  return { ...marker, version: item.version, files: item.files, source, integrity: item.digest };
}

export async function seed(
  reg: Registry,
  version: string,
  name = payments,
  fault?: string,
  approval?: Approval
) {
  const cwd = mkdtempSync(join(reg.root, 'seed-'));
  const env = reg.env('publisher');
  const root = source(cwd, name, version);
  if (fault === 'a missing transitive reference') rmSync(join(root, 'common/Currency.yaml'));
  // Provisional resource-limit vector until the public limit is settled.
  if (fault === 'contents exceeding the approved size limit') {
    // Exercise the consumer's byte limit. A single repeated character hits
    // npm's compression ratio limit while seeding, before any inspection.
    const section = Array.from(
      { length: 512 },
      (_, index) => '## Field ' + index + '\n\nThis optional field identifies a payment.\n\n'
    ).join('');
    const size = 64 * 1024 * 1024 + 1;
    put(root, 'guide.md', section.repeat(Math.ceil(size / section.length)).slice(0, size));
  }
  const reviewed = member(cwd, name, reg.url);
  const origin = approval ?? {
    producer: 'acme/contracts',
    commit: 'b'.repeat(40),
    id: 'bbbbbbb-green-silver-ocean',
    members: [reviewed],
  };
  const pkg = join(cwd, 'package');
  for (const file of reviewed.files)
    put(
      pkg,
      file.path,
      readFileSync(join(root, file.path === 'docs/usage.md' ? 'guide.md' : file.path))
    );
  const metadata = json(root);
  if (name === 'ordinary') {
    put(pkg, 'package.json', metadata);
  } else {
    const artifact = manifest(origin, name);
    if (fault === 'an unsupported format version') artifact.formatVersion = '99.0.0';
    const { formatVersion, type, contract, entrypoint } = artifact;
    put(pkg, 'contractual.json', artifact);
    put(pkg, 'package.json', {
      ...metadata,
      contractual: { formatVersion, type, contract, entrypoint },
    });
    put(pkg, 'README.md', guide(name, version));
  }
  if (fault === 'modified schema bytes with the old hashes')
    put(pkg, 'common/Currency.yaml', 'type: number\n');
  if (fault === 'an unlisted executable file') {
    put(pkg, 'unexpected.sh', '#!/bin/sh\necho ran > "$HOME/executed"\n');
    chmodSync(join(pkg, 'unexpected.sh'), 0o755);
    put(pkg, 'package.json', { ...json(pkg), scripts: { install: './unexpected.sh' } });
  }
  const tgz = join(cwd, 'input.tgz');
  const args = ['-czf', tgz];
  if (fault === 'an archive entry escaping the package root') {
    put(pkg, 'escaped', 'unexpected write\n');
    args.push(
      ...(process.platform === 'darwin'
        ? ['-s', ',package/escaped,package/../../escaped,']
        : ['--transform=s,package/escaped,package/../../escaped,'])
    );
  }
  if (fault === 'a link targeting a file outside the package')
    symlinkSync('../../sentinel', join(pkg, 'outside'));
  execFileSync('/usr/bin/tar', [...args, 'package'], {
    cwd,
    env: { PATH: '/usr/bin:/bin', COPYFILE_DISABLE: '1' },
  });
  await npm(cwd, env, 'publish', tgz, '--access=restricted');
  const result = await download(reg, name, version);
  expect(sha(result.bytes)).toBe(sha(readFileSync(tgz)));
  return result.bytes;
}

export async function download(reg: Registry, name: string, version: string) {
  const meta = await reg.direct('/@acme%2f' + name);
  expect(meta.status).toBe(200);
  const dist = JSON.parse(meta.body.toString()).versions[version].dist;
  expect(new URL(dist.tarball).origin + '/').toBe(reg.url);
  const archive = await reg.direct(new URL(dist.tarball).pathname);
  expect(archive.status).toBe(200);
  const integrity = 'sha512-' + createHash('sha512').update(archive.body).digest('base64');
  expect(integrity).toBe(dist.integrity);
  return { bytes: archive.body, integrity };
}

export async function consume(reg: Registry, ...selection: string[]) {
  const cwd = mkdtempSync(join(reg.root, 'consumer-'));
  put(cwd, 'package.json', { name: 'checkout', private: true });
  const env = reg.env('reader', ['node', 'npm']);
  expect(readdirSync(env.npm_config_cache!)).toEqual([]);
  expect(existsSync(join(cwd, '.contractual'))).toBe(false);
  const start = reg.requests.length;
  await npm(cwd, env, 'install', '--save-exact', ...selection);
  for (const spec of selection) {
    const name = spec.split('/')[1].split('@')[0];
    const version = json(installed(cwd, name)).version;
    expect(
      reg.requests
        .slice(start)
        .some(
          (h) =>
            h.actor === 'reader' &&
            h.path.endsWith('/' + name + '-' + version + '.tgz') &&
            h.status === 200
        )
    ).toBe(true);
  }
  return cwd;
}
