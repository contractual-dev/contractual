import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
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
import { expect, test as base, type TestInfo } from '@playwright/test';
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

export class Project {
  readonly dir: string;
  protected readonly env: NodeJS.ProcessEnv;
  private readonly checks: {
    before: ReturnType<typeof snapshot>;
    after: ReturnType<typeof snapshot>;
    trace: string[];
  }[] = [];
  private tracer = '';
  result!: Result;

  constructor(
    private root: string,
    private info: TestInfo,
    private checkoutLabel?: string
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

  init(source?: string, options: string[] = []) {
    mkdirSync(this.env.PATH!);
    symlinkSync(
      execFileSync('which', ['git'], { encoding: 'utf8' }).trim(),
      join(this.env.PATH!, 'git')
    );
    mkdirSync(this.dir);
    if (source) this.git('clone', '--quiet', '--template=', ...options, source, '.');
    else this.git('init', '--quiet', '--initial-branch=main', '--template=');
    // Keep Git's background maintenance from changing .git during the read-only snapshot.
    this.git('config', 'maintenance.auto', 'false');
    mkdirSync(join(this.dir, '.git/info'), { recursive: true });
    writeFileSync(join(this.dir, '.git/info/exclude'), 'node_modules/\n');
  }

  isolate() {
    mkdirSync(this.env.XDG_CACHE_HOME!, { recursive: true });
    mkdirSync(this.env.TMPDIR!);
  }

  monitor() {
    if (process.platform !== 'linux') throw new Error('Workspace checks require Linux with strace');
    this.tracer = execFileSync('which', ['strace'], { encoding: 'utf8' }).trim();
  }

  git(...args: string[]) {
    return execFileSync('git', args, { cwd: this.dir, env: this.env, encoding: 'utf8' }).trim();
  }

  private prepare(args: string[]) {
    if (!this.tracer) {
      this.isolate();
      this.monitor();
    }
    const cli = process.env.CONTRACTUAL_NATIVE_CLI;
    if (!cli) throw new Error('Native CLI required for workspace checks');
    if (!this.checkoutLabel && !this.checks.length) {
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
    const output = this.info.outputPath(
      (this.checkoutLabel ?? 'status') + '-' + (this.checks.length + 1)
    );
    // Deny every network syscall even if the CLI swallows the error. Follow descendants.
    const traced = [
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
    ];
    const options = { cwd: this.dir, env: this.env, timeout: 5000 };
    const finish = (result: Result) => {
      this.result = result;
      writeFileSync(output + '.json', JSON.stringify(result));
      const trace = readFileSync(output + '.trace', 'utf8')
        .trim()
        .split('\n');
      if (!/execve\(.*= 0$/.test(trace[0]))
        throw new Error('Native CLI was not traced: ' + result.stderr);
      this.checks.push({ before, after: snapshot(this.root), trace });
    };
    return { traced, options, finish };
  }

  run(args: string[]): Result {
    const { traced, options, finish } = this.prepare(args);
    const run = spawnSync(this.tracer, traced, {
      ...options,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    if (run.error) throw run.error;
    if (run.status === null) throw new Error('CLI terminated by ' + run.signal);
    finish({ status: run.status, stdout: run.stdout, stderr: run.stderr });
    return this.result;
  }

  // Keep stdin open across Gherkin steps so the test can inspect a prompt before replying.
  private session?: ReturnType<Project['start']>;
  private start(args: string[]) {
    const { traced, options, finish } = this.prepare(args);
    const child = spawn(this.tracer, traced, options);
    const result = { status: -1, stdout: '', stderr: '' };
    child.stdout.setEncoding('utf8').on('data', (text) => {
      result.stdout += text;
    });
    child.stderr.setEncoding('utf8').on('data', (text) => {
      result.stderr += text;
    });
    const cursor = { stdout: 0, stderr: 0 };
    return { child, result, finish, cursor, closed: once(child, 'close') };
  }

  begin(args: string[]) {
    this.session = this.start(args);
  }

  async prompt(pattern: RegExp) {
    const { child, result, cursor } = this.session!;
    await expect
      .poll(() => result.stdout.slice(cursor.stdout) + result.stderr.slice(cursor.stderr), {
        timeout: 3000,
      })
      .toMatch(pattern);
    expect(child.exitCode, 'CLI exited before the answer').toBeNull();
  }

  answer(line: string) {
    const { child, result, cursor } = this.session!;
    cursor.stdout = result.stdout.length;
    cursor.stderr = result.stderr.length;
    child.stdin.write(line + '\n');
  }

  async complete(line?: string) {
    if (!this.session) return;
    const { child, result, closed, finish } = this.session!;
    child.stdin.end(line === undefined ? undefined : line + '\n');
    this.session = undefined;
    const [status, signal] = await closed;
    if (status === null) throw new Error('CLI terminated by ' + signal);
    finish({ ...result, status });
  }

  expectNoFetch() {
    expect(this.checks.length).toBeGreaterThan(0);
    for (const { trace } of this.checks)
      expect(trace.join('\n')).not.toMatch(/"(?:fetch|pull|git-fetch|git-upload-pack)"/);
  }

  expectNoPackageTools() {
    expect(this.checks.length).toBeGreaterThan(0);
    for (const { trace } of this.checks)
      expect(trace.join('\n')).not.toMatch(/execve\("[^"]*\/(?:npm|node|npx|gh)"/);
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
    const project = new Project(root.dir, info);
    try {
      await use(project);
    } finally {
      try {
        await project.complete();
      } finally {
        root.cleanup();
      }
    }
  },
});
