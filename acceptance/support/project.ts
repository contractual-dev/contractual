import { execFileSync, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  lstatSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  readlinkSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs';
import { join, relative } from 'node:path';
import { expect, type TestInfo } from '@playwright/test';
import { createBdd, test as base } from 'playwright-bdd';
import { createTempRepo } from './helpers.js';

export { expect };

// Include .git, ignored and untracked files, directories and links without following them.
function snapshot(root: string) {
  return Object.fromEntries(
    readdirSync(root, { recursive: true, withFileTypes: true }).map((entry) => {
      const path = join(entry.parentPath, entry.name);
      const { mode, ctimeNs } = lstatSync(path, { bigint: true });
      const bytes = entry.isFile()
        ? createHash('sha256').update(readFileSync(path)).digest('hex')
        : '';
      return [
        relative(root, path),
        [mode, ctimeNs, entry.isSymbolicLink() ? readlinkSync(path) : bytes],
      ];
    })
  );
}

type Result = { status: number; stdout: string; stderr: string };

class Project {
  readonly dir: string;
  private readonly env: NodeJS.ProcessEnv;
  private readonly checks: {
    before: ReturnType<typeof snapshot>;
    after: ReturnType<typeof snapshot>;
    trace: string[];
  }[] = [];
  private tracer = '';
  result!: Result;

  constructor(
    private root: string,
    private info: TestInfo
  ) {
    this.dir = join(root, 'checkout');
    this.env = {
      PATH: join(root, 'bin'),
      HOME: join(root, 'home'),
      XDG_CACHE_HOME: join(root, 'home', 'cache'),
      TMPDIR: join(root, 'tmp'),
      LC_ALL: 'C',
      TZ: 'UTC',
      GIT_CONFIG_NOSYSTEM: '1',
      GIT_OPTIONAL_LOCKS: '0',
      GIT_TERMINAL_PROMPT: '0',
    };
  }

  init() {
    mkdirSync(this.env.PATH!);
    symlinkSync(
      execFileSync('which', ['git'], { encoding: 'utf8' }).trim(),
      join(this.env.PATH!, 'git')
    );
    mkdirSync(this.dir);
    this.git('init', '--quiet', '--initial-branch=main', '--template=');
    mkdirSync(join(this.dir, '.git/info'), { recursive: true });
    writeFileSync(join(this.dir, '.git/info/exclude'), 'node_modules/\n');
  }

  isolate() {
    mkdirSync(this.env.XDG_CACHE_HOME!, { recursive: true });
    mkdirSync(this.env.TMPDIR!);
  }

  monitor() {
    if (process.platform !== 'linux') throw new Error('Project status requires Linux with strace');
    this.tracer = execFileSync('which', ['strace'], { encoding: 'utf8' }).trim();
  }

  private git(...args: string[]) {
    execFileSync('git', args, { cwd: this.dir, env: this.env });
  }

  run(args: string[]): Result {
    const cli = process.env.CONTRACTUAL_NATIVE_CLI;
    if (!cli || !this.tracer) throw new Error('Native CLI and strace required for project status');
    if (!this.checks.length) {
      this.git('add', '--all');
      this.git(
        '-c',
        'user.name=Acme',
        '-c',
        'user.email=test@example.invalid',
        'commit',
        '-qm',
        'Set up project'
      );
    }

    const before = snapshot(this.root);
    const output = this.info.outputPath('status-' + (this.checks.length + 1));
    // Deny every network syscall even if the CLI swallows the error. Follow descendants.
    const run = spawnSync(
      this.tracer,
      [
        '-f',
        '-qq',
        '-o',
        output + '.trace',
        '-e',
        'signal=none',
        '-e',
        'trace=%network,execve',
        '-e',
        'inject=%network:error=ENETUNREACH',
        '--',
        cli,
        ...args,
      ],
      {
        cwd: this.dir,
        env: this.env,
        encoding: 'utf8',
        timeout: 5000,
        stdio: ['ignore', 'pipe', 'pipe'],
      }
    );
    if (run.error) throw run.error;
    if (run.status === null) throw new Error('Project status terminated by ' + run.signal);
    this.result = { status: run.status, stdout: run.stdout, stderr: run.stderr };
    writeFileSync(output + '.json', JSON.stringify(this.result));
    const trace = readFileSync(output + '.trace', 'utf8')
      .trim()
      .split('\n');
    if (!/execve\(.*= 0$/.test(trace[0]))
      throw new Error('Native CLI was not traced: ' + run.stderr);
    this.checks.push({ before, after: snapshot(this.root), trace });
    return this.result;
  }

  expectOffline(count: number) {
    expect(this.checks).toHaveLength(count);
    for (const { trace } of this.checks) {
      expect(
        trace.filter((line) => !/^\s*\d*\s*(?:execve\(|<\.\.\. execve resumed)/.test(line))
      ).toEqual([]);
    }
  }

  expectNoInstall() {
    for (const { after } of this.checks) {
      expect(
        Object.keys(after).filter(
          (path) => path.includes('node_modules') || path.startsWith('home/cache/')
        )
      ).toEqual([]);
    }
  }

  expectUnchanged() {
    for (const { before, after } of this.checks) expect(after).toEqual(before);
  }
}

export const test = base.extend<{ project: Project }>({
  project: async ({}, use, info) => {
    const root = createTempRepo();
    try {
      await use(new Project(root.dir, info));
    } finally {
      root.cleanup();
    }
  },
});

export const { Given, When, Then } = createBdd(test, { tags: '@C02' });
