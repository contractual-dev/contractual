import type { Registry } from '../registry/verdaccio.js';
import { run as execute } from '../registry/packages.js';
import { mkdirSync, readdirSync, readFileSync, unlinkSync } from 'node:fs';
import { join, relative } from 'node:path';
import { pathToFileURL } from 'node:url';
import { expect, test as base, type TestInfo } from '@playwright/test';
import { parse, stringify } from 'yaml';
import { member } from '../support/approval.js';
import { createTempRepo, readFile, writeFile } from '../support/helpers.js';
import { Project } from '../support/project.js';
import { propose } from '../support/review.js';

export { expect, member, propose };
export const payments = 'payments-api',
  orders = 'orders-api',
  inventory = 'inventory-api';
export const record = '.contractual/release.json';
export const changes = '.contractual/changesets/';
export const words = 'brave-silver-ocean',
  nextWords = 'calm-blue-river';
export const registryA = 'https://a.example.invalid/',
  registryB = 'https://b.example.invalid/';
export const root = (name: string) => '.contractual/contracts/' + name + '/';
export const quiet =
  /[\u2801-\u28ff]|\r(?!\n)|\x1b\[|\b[yn]\/[yn]\b|press (?:enter|return)|^\s*\?/im;
export const shallowHint = /(?:git fetch|unshallow|deepen|fetch .*history|full (?:clone|history))/i;
export type Run = Project['result'];
export type Approval = { sha: string; id: string };
export function identity(sha: string, label: string): Approval {
  return { sha, id: sha.slice(0, 7) + '-' + label };
}
export function success(result: Run) {
  expect(result.status, result.stderr + '\n' + result.stdout).toBe(0);
  return result.stdout;
}

function files(dir: string) {
  return Object.fromEntries(
    readdirSync(dir, { recursive: true, withFileTypes: true })
      .filter((entry) => entry.isFile())
      .map((entry) => join(entry.parentPath, entry.name))
      .filter((path) => !relative(dir, path).startsWith('.git/'))
      .map((path) => [relative(dir, path), readFileSync(path, 'utf8')])
  ) as Record<string, string>;
}

export function api(name: string, version: string, legacy = true) {
  const ok = { responses: { '200': { description: 'OK' } } };
  const paths: Record<string, unknown> = {
    '/payments': {
      post: {
        ...ok,
        operationId: 'createPayment',
        requestBody: {
          required: true,
          content: { 'application/json': { schema: { $ref: './components/Money.yaml' } } },
        },
      },
    },
  };
  if (legacy) paths['/legacy-payments'] = { get: { ...ok, operationId: 'legacyPayments' } };
  return {
    openapi: '3.0.3',
    info: { title: name, version },
    paths:
      name === payments ? paths : { ['/' + name]: { get: { ...ok, operationId: 'readItems' } } },
  };
}

export class Checkout extends Project {
  registry?: Registry;
  readonly remote: string;
  r1!: Approval;
  r2!: Approval;
  other!: Checkout;
  runs: Run[] = [];
  reports: { command: string; expected: 0 | 1 | 2; run: Run }[] = [];
  selector = '';
  sources: { pr: number; commit: string }[] = [];
  payload?: Buffer;
  before!: ReturnType<Checkout['state']>;
  constructor(
    public base: string,
    info: TestInfo,
    label = 'producer',
    source?: string,
    options: string[] = []
  ) {
    const home = join(base, label);
    mkdirSync(home);
    super(home, info, label);
    this.remote = join(base, 'acme.git');
    this.env.GIT_ALLOW_PROTOCOL = 'file';
    this.env.GIT_CONFIG_GLOBAL = '/dev/null';
    this.init(source && pathToFileURL(source).href, options);
    this.git('config', 'user.name', 'Acme');
    this.git('config', 'user.email', 'review@example.invalid');
    if (!source) {
      this.git('init', '--bare', '--initial-branch=main', '--template=', this.remote);
      this.git('remote', 'add', 'origin', this.remote);
    }
  }
  read(path: string) {
    return readFile(this.dir, path);
  }
  data(path: string) {
    return path.endsWith('.json') ? JSON.parse(this.read(path)) : parse(this.read(path));
  }
  write(path: string, bytes: string) {
    writeFile(this.dir, path, bytes);
  }
  json(path: string, value: unknown) {
    this.write(path, JSON.stringify(value, null, 2) + '\n');
  }
  remove(path: string) {
    unlinkSync(join(this.dir, path));
  }
  config(contracts: Record<string, unknown> = {}, tag = false, branch = 'main') {
    this.write(
      'contractual.yaml',
      stringify({ release: { branch, tag, github: false }, contracts })
    );
  }
  contract(name: string, version: string, npm = false) {
    const dir = root(name);
    this.json(dir + 'version.json', { version });
    if (name === inventory)
      this.json(dir + 'schema.json', {
        type: 'object',
        properties: { stock: { type: 'integer' } },
      });
    else this.write(dir + 'openapi.yaml', stringify(api(name, version)));
    if (name === payments) this.money();
    if (npm) this.manifest(name, version);
  }
  money(fields: string[] = [], required = false) {
    const properties: Record<string, unknown> = {
      amount: { type: 'number' },
      note: { type: 'string' },
    };
    for (const field of fields)
      properties[field] =
        field === 'currency' ? { $ref: '../common/Currency.yaml' } : { type: 'number' };
    this.write(
      root(payments) + 'components/Money.yaml',
      // A typed optional property on a previously open request can reject existing clients.
      stringify({
        type: 'object',
        additionalProperties: false,
        properties,
        ...(required && { required: ['note'] }),
      })
    );
    if (fields.includes('currency'))
      this.write(root(payments) + 'common/Currency.yaml', 'type: string\nenum: [USD, EUR]\n');
  }
  manifest(name: string, version: string) {
    this.json(root(name) + 'package.json', { name: '@acme/' + name, version });
  }
  pair(npm = false) {
    this.contract(payments, '2.4.0', npm);
    this.contract(orders, '1.8.2', npm);
  }
  commit(message: string) {
    this.git('add', '-A');
    this.git('commit', '-qm', message);
    return this.git('rev-parse', 'HEAD');
  }
  share(branch = 'main') {
    this.git('push', '--quiet', '-u', 'origin', branch);
  }
  proposal(names: string[], label = words, registry = registryA) {
    this.json(record, {
      producer: this.remote,
      words: label,
      contracts: names.map((name) => ({ ...member(this.dir, name, registry), changesets: [] })),
    });
  }
  approve(names: string[], label = words, registry = registryA) {
    this.proposal(names, label, registry);
    const sha = this.commit('Approve ' + names.join(' and '));
    this.share();
    return identity(sha, label);
  }
  refs() {
    return {
      local: this.git('show-ref', '--head'),
      remote: this.git('--git-dir=' + this.remote, 'show-ref'),
      index: this.git('ls-files', '--stage'),
    };
  }
  state() {
    return { files: files(this.dir), refs: this.refs() };
  }
  remember() {
    this.before = this.state();
  }
  // Only for tests with their own disposable Verdaccio observer.
  async online(args: string[], env: NodeJS.ProcessEnv) {
    const cli = process.env.CONTRACTUAL_NATIVE_CLI;
    if (!cli) throw new Error('Native CLI required');
    const { code, stdout, stderr } = await execute(cli, args, this.dir, env);
    return (this.result = { status: code, stdout, stderr });
  }
}

export const test = base.extend<{
  acme: Checkout;
  clone: (label: string, ...args: string[]) => Checkout;
}>({
  acme: async ({}, use, info) => {
    const temp = createTempRepo();
    try {
      const acme = new Checkout(temp.dir, info);
      try {
        await use(acme);
      } finally {
        await acme.complete();
        await acme.registry?.close();
      }
    } finally {
      temp.cleanup();
    }
  },
  clone: async ({ acme }, use, info) =>
    use((label, ...args) => new Checkout(acme.base, info, label, acme.remote, args)),
});
