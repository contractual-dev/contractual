import { execFileSync, spawnSync } from 'node:child_process';
import {
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { expect, onTestFinished, test } from 'vitest';

// Include ignored and untracked paths, Git refs and the index in the read-only check.
function snapshot(root: string) {
  return readdirSync(root, { recursive: true, withFileTypes: true })
    .map((entry) => {
      const path = join(entry.parentPath, entry.name);
      return [path, entry.isDirectory() ? null : readFileSync(path)] as const;
    })
    .sort(([a], [b]) => a.localeCompare(b));
}

test.each([
  { reference: '@acme/inventory-api', valid: true },
  { reference: 'orders-api', valid: false },
])('J1/C02 project status with a consumer-only reference to $reference', ({ reference, valid }) => {
  const home = mkdtempSync(join(tmpdir(), 'contractual-c02-'));
  onTestFinished(() => rmSync(home, { recursive: true, force: true }));
  const repo = join(home, 'checkout');
  const bin = join(home, 'bin');
  mkdirSync(bin);
  const git = execFileSync('which', ['git'], { encoding: 'utf8' }).trim();
  symlinkSync(git, join(bin, 'git'));
  const env = {
    HOME: home,
    PATH: bin,
    LC_ALL: 'C',
    TZ: 'UTC',
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_TERMINAL_PROMPT: '0',
    GIT_OPTIONAL_LOCKS: '0',
  };
  execFileSync(git, ['init', '--quiet', '--initial-branch=main', repo], { env });
  writeFileSync(
    join(repo, 'contractual.yaml'),
    ['services:', '  - name: checkout', '    consumes:', `      - "${reference}"`, ''].join('\n')
  );
  execFileSync(git, ['add', 'contractual.yaml'], { cwd: repo, env });
  execFileSync(
    git,
    [
      '-c',
      'user.name=Checkout',
      '-c',
      'user.email=checkout@example.invalid',
      'commit',
      '--quiet',
      '-m',
      'Declare consumer service',
    ],
    { cwd: repo, env }
  );

  const before = snapshot(repo);
  const cli = process.env.CONTRACTUAL_NATIVE_CLI || resolve('dist/contractual');
  const result = spawnSync(cli, ['project', 'status', '--format', 'json'], {
    cwd: repo,
    env,
    encoding: 'utf8',
    timeout: 5000,
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  if (result.error) throw result.error;
  expect(result.signal).toBeNull();
  expect(snapshot(repo)).toEqual(before);
  const detail = `exit ${result.status}\nstdout: ${result.stdout}\nstderr: ${result.stderr}`;
  expect(result.status, detail).toBeTypeOf('number');
  if (valid) {
    expect(result.status, detail).toBe(0);
  } else {
    expect(result.status, detail).not.toBe(0);
    // A generic parser or unknown-command failure does not demonstrate validation.
    expect(result.stdout, detail).toContain(reference);
    expect(result.stdout, detail).toMatch(
      /unknown|missing|unresolved|not[ _-]?found|does not exist|cannot (find|resolve)/i
    );
  }
  expect(JSON.parse(result.stdout), detail).toBeInstanceOf(Object);
});
