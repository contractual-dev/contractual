import { execFileSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { expect } from '@playwright/test';
import { createBdd, test as base } from 'playwright-bdd';
import { member } from '../support/approval.js';
import { type Approval, type Result, payments, put, run, snapshot, source } from './packages.js';
import { type Actor, type Hit, Registry } from './verdaccio.js';

export function git(cwd: string, ...args: string[]) {
  return execFileSync(
    'git',
    ['-c', 'user.name=Acme', '-c', 'user.email=acme@example.invalid', ...args],
    {
      cwd,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
      env: {
        PATH: '/usr/bin:/bin:/opt/homebrew/bin',
        HOME: cwd,
        GIT_CONFIG_NOSYSTEM: '1',
        GIT_CONFIG_GLOBAL: '/dev/null',
        GIT_ALLOW_PROTOCOL: 'file',
        GIT_OPTIONAL_LOCKS: '0',
      },
    }
  ).trim();
}
export function state(dir: string, remote?: string) {
  return {
    files: snapshot(dir),
    index: git(dir, 'ls-files', '--stage'),
    refs: git(dir, 'show-ref', '--head'),
    remote: remote ? git(remote, 'show-ref', '--head') : undefined,
  };
}
export function commit(dir: string, message: string) {
  git(dir, 'add', '-A');
  git(dir, 'commit', '-m', message);
  return git(dir, 'rev-parse', 'HEAD');
}
export function machine(result: Result) {
  expect(result.stdout.trim(), result.stderr).not.toBe('');
  return JSON.parse(result.stdout);
}
export function success(result: Result) {
  expect(result.code, result.stderr).toBe(0);
  return machine(result);
}
export function failure(result: Result, diagnostic: RegExp) {
  expect(result.code).not.toBe(0);
  expect(result.stderr).not.toMatch(/unknown command|unknown flag|unrecognized option/i);
  expect(result.stdout + result.stderr).toMatch(diagnostic);
  return machine(result);
}
export function invoke(dir: string, env: NodeJS.ProcessEnv, ...args: string[]) {
  const bin = process.env.CONTRACTUAL_NATIVE_CLI;
  if (!bin) throw Error('Set CONTRACTUAL_NATIVE_CLI to a compiled binary');
  return run(bin, [...args, '--format', 'json'], dir, env);
}
export type Attempt = {
  cwd: string;
  env: NodeJS.ProcessEnv;
  hits: Hit[];
  result: Result;
  evidence: string;
  trace: string[];
};
export class Lab {
  readonly root = mkdtempSync(join(tmpdir(), 'acme-'));
  readonly remote = join(this.root, 'producer.git');
  readonly producer = join(this.root, 'producer');
  readonly consumer = mkdtempSync(join(this.root, 'checkout-'));
  readonly sentinel = join(this.root, 'sentinel');
  registry!: Registry;
  other?: Registry;
  reader!: NodeJS.ProcessEnv;
  publisher!: NodeJS.ProcessEnv;
  approvals: Approval[] = [];
  readonly landed: Record<string, { pr: number; commit: string }[]> = {};
  proposalBytes!: Buffer;
  proposalTree!: string;
  reviewed: Approval['members'] = [];
  attempts: Attempt[] = [];
  last!: Attempt;
  prior!: Attempt;
  before!: ReturnType<typeof state>;
  beforeConsumer!: ReturnType<typeof snapshot>;
  credentials!: Buffer;
  original!: Record<string, string>;
  checkout!: string;
  fault = '';
  observed = false;
  held?: Hit;
  olderExited = false;
  actor: Actor = 'publisher';
  version = '';
  archive!: Buffer;
  packed!: Buffer;
  integrity = '';
  submitted!: Buffer;
  blockers: (() => void)[] = [];
  tasks: Promise<Attempt>[] = [];
  fork?: Lab;
  get r1() {
    return this.approvals[0];
  }
  get r2() {
    return this.approvals[1];
  }
  get requests() {
    return this.registry.requests;
  }
  get report() {
    return this.last.result;
  }
  constructor() {
    put(this.root, 'sentinel', 'outside approved inputs\n');
    git(this.root, 'init', '--bare', '--initial-branch=main', this.remote);
    git(this.root, 'clone', this.remote, this.producer);
    put(this.producer, '.gitignore', 'dist/\n');
    commit(this.producer, 'Initialize producer');
    git(this.producer, 'push', 'origin', 'main');
  }
  async start(registry?: Registry) {
    this.registry = registry ?? (await Registry.start(this.root));
    this.reader = this.registry.env('reader');
    this.publisher = this.registry.env('publisher');
  }
  approve(
    versions: Record<string, string>,
    options: {
      tag?: boolean;
      extra?: Record<string, unknown>;
      alternative?: boolean;
    } = {}
  ) {
    const tag = options.tag ?? true;
    const words = ['brave-silver-ocean', 'calm-blue-river', 'swift-green-mountain'][
      this.approvals.length
    ];
    if (!existsSync(join(this.producer, 'contractual.yaml'))) {
      put(this.producer, 'contractual.yaml', {
        release: { branch: 'main', tag, github: false },
        contracts: {
          [payments]: { documentation: { 'guide.md': 'docs/usage.md' }, license: 'LICENSE' },
        },
      });
    }
    const contracts = Object.entries(versions).map(([name, version]) => {
      source(this.producer, name, version, options.extra, options.alternative);
      return { ...member(this.producer, name, this.registry.url), changesets: [] };
    });
    put(this.producer, '.contractual/release.json', { words, producer: this.remote, contracts });
    const sha = commit(this.producer, 'Approve ' + words);
    const id = sha.slice(0, 7) + '-' + words;
    if (tag) git(this.producer, 'tag', id);
    git(this.producer, 'push', 'origin', 'main', '--tags');
    const approval = { commit: sha, id, producer: this.remote, members: contracts };
    this.approvals.push(approval);
    this.before = state(this.producer, this.remote);
    return approval;
  }
  clone(approval = this.r1) {
    const dir = mkdtempSync(join(this.root, 'runner-'));
    git(dir, 'clone', '--no-local', approval.producer, dir);
    return dir;
  }
  async command(cwd: string, env: NodeJS.ProcessEnv, ...args: string[]) {
    const start = this.requests.length;
    const trace: string[] = [];
    const evidence = mkdtempSync(join(this.root, 'witness-'));
    const local = { ...env };
    if (args[0] === 'release' && args[1] === 'publish') {
      local.NODE_OPTIONS =
        '--import=' + pathToFileURL(join(import.meta.dirname, '../fixtures/npm-observer.ts')).href;
      local.ACME_EVIDENCE = evidence;
      local.ACME_SUBSTITUTION = this.fault;
      local.ACME_SENTINEL = this.sentinel;
      this.registry.observer = (hit) => {
        if (!hit.upload || !existsSync(env.GIT_TRACE2_EVENT!)) return;
        trace.push(readFileSync(env.GIT_TRACE2_EVENT!, 'utf8'));
      };
    }
    const result = await invoke(cwd, local, ...args);
    this.redacted(result.stdout + result.stderr);
    const attempt = { cwd, env, hits: this.requests.slice(start), result, evidence, trace };
    this.attempts.push(attempt);
    this.prior = this.last;
    this.last = attempt;
    return attempt;
  }
  publish(approval = this.r1, cwd = this.clone(approval), env = this.registry.env(this.actor)) {
    return this.command(cwd, env, 'release', 'publish', approval.id);
  }
  saveReader() {
    this.beforeConsumer = snapshot(this.consumer);
    this.credentials = readFileSync(this.reader.npm_config_userconfig!);
  }
  protected() {
    expect(snapshot(this.consumer)).toEqual(this.beforeConsumer);
    expect(this.credentials.equals(readFileSync(this.reader.npm_config_userconfig!))).toBe(true);
    for (const { result } of this.attempts) this.redacted(result.stdout + result.stderr);
  }
  redacted(text: string) {
    expect(
      this.registry.secrets.some((secret) => text.includes(secret)),
      'leaked credential'
    ).toBe(false);
  }
  async close() {
    this.blockers.forEach((resume) => resume());
    await Promise.allSettled(this.tasks);
    try {
      await Promise.all([
        this.other?.close(),
        this.registry?.root === this.root ? this.registry.close() : undefined,
        this.fork?.close(),
      ]);
    } finally {
      rmSync(this.root, { recursive: true, force: true });
    }
  }
}

// Shared only by the three J4 checkpoints. Each can also initiate the journey alone.
export const test = base.extend<{ lab: Lab }, { journey: Lab }>({
  lab: async ({}, use) => {
    const lab = new Lab();
    try {
      await use(lab);
    } finally {
      await lab.close();
    }
  },
  journey: [
    async ({}, use) => {
      const journey = new Lab();
      try {
        await use(journey);
      } finally {
        await journey.close();
      }
    },
    { scope: 'worker' },
  ],
});
export const { Given, When, Then } = createBdd(test);
