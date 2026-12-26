// Native Vitest unit and Playwright-BDD regression harness. The shipping CLI has no bridge commands.
import { spawn, execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  accessSync,
  constants,
  chmodSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  renameSync,
  rmdirSync,
  unlinkSync,
  writeFileSync,
} from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';

const root = path.resolve(fileURLToPath(new URL('..', import.meta.url)));
const outputRoot = path.join(root, 'test-harness/dist');
const launcherPath = path.join(root, 'packages/cli/dist/commands.js');
const binLauncherPath = path.join(root, 'packages/cli/bin/cli.js');

function sha256(file) {
  return createHash('sha256').update(readFileSync(file)).digest('hex');
}

function candidate(name, packagePath, supplied) {
  if (!supplied || !path.isAbsolute(supplied)) {
    throw new Error(`${name} must be the absolute path to a built candidate Go executable`);
  }
  const executable = realpathSync(supplied);
  accessSync(executable, constants.X_OK);
  const buildInfo = execFileSync('go', ['version', '-m', executable], {
    cwd: root,
    encoding: 'utf8',
  });
  const builtPackage = buildInfo
    .split(/\r?\n/)
    .find((line) => /^\s*path\t/.test(line))
    ?.trim()
    .split('\t')[1];
  if (builtPackage !== packagePath) {
    throw new Error(
      `${name} was built from ${builtPackage ?? 'an unknown package'}, expected ${packagePath}`
    );
  }
  return { executable, sha256: sha256(executable), buildInfo };
}

function nativeCandidates(output) {
  const cli = process.env.CONTRACTUAL_NATIVE_CLI;
  const bridge = process.env.CONTRACTUAL_NATIVE_TEST_BRIDGE;
  if ((cli === undefined) !== (bridge === undefined)) {
    throw new Error(
      'Supply both CONTRACTUAL_NATIVE_CLI and CONTRACTUAL_NATIVE_TEST_BRIDGE, or neither'
    );
  }
  const suffix = process.platform === 'win32' ? '.exe' : '';
  const targets = [
    ['CONTRACTUAL_NATIVE_CLI', 'cmd/contractual', cli, 'contractual'],
    ['CONTRACTUAL_NATIVE_TEST_BRIDGE', 'test-harness/bridge', bridge, 'testbridge'],
  ];
  return targets.map(([name, packagePath, supplied, binary]) => {
    let executable = supplied;
    if (executable === undefined) {
      executable = path.join(output, binary + suffix);
      execFileSync(
        'go',
        ['build', '-mod=readonly', '-trimpath', '-o', executable, `./${packagePath}`],
        {
          cwd: root,
          env: { ...process.env, CGO_ENABLED: '0' },
          stdio: 'inherit',
        }
      );
    }
    return candidate(name, `github.com/contractual-dev/contractual/${packagePath}`, executable);
  });
}

function launcherSource(executable, trace) {
  // The generated bin/cli.js imports this test-only dist launcher.
  return `import { appendFileSync } from 'node:fs';
import { spawn } from 'node:child_process';
const executable = ${JSON.stringify(executable)};
const trace = ${JSON.stringify(trace)};
const args = process.argv.slice(2);
appendFileSync(trace, JSON.stringify({ kind: 'cli', executable, args, pid: process.pid }) + '\\n');
if (typeof process.execve === 'function' && process.platform !== 'win32') {
  process.execve(executable, [executable, ...args], process.env);
} else {
  const child = spawn(executable, args, { cwd: process.cwd(), env: process.env, stdio: 'inherit' });
  const signals = ['SIGINT', 'SIGTERM'];
  const forward = Object.fromEntries(signals.map(signal => [signal, () => child.kill(signal)]));
  for (const signal of signals) process.on(signal, forward[signal]);
  child.on('error', error => { console.error(error.message); process.exitCode = 1; });
  child.on('exit', (code, signal) => {
    for (const name of signals) process.off(name, forward[name]);
    if (signal) process.kill(process.pid, signal);
    else process.exitCode = code ?? 1;
  });
}
`;
}

function statIfPresent(file) {
  try {
    return lstatSync(file);
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
    return undefined;
  }
}

function ensureDirectory(dir, createdDirectories) {
  if (dir === root) return;
  ensureDirectory(path.dirname(dir), createdDirectories);
  const previous = statIfPresent(dir);
  if (previous) {
    if (!previous.isDirectory()) throw new Error(`Invalid CLI launcher directory: ${dir}`);
    return;
  }
  mkdirSync(dir);
  createdDirectories.push(dir);
}

function writeLauncher(file, bytes, mode) {
  // Stage new content on the same filesystem so a failed write cannot truncate
  // the original file or leave a partially generated launcher.
  const dir = mkdtempSync(path.join(path.dirname(file), '.native-launcher-'));
  const staged = path.join(dir, 'launcher.js');
  try {
    writeFileSync(staged, bytes, { flag: 'wx', mode });
    chmodSync(staged, mode);
    renameSync(staged, file);
  } finally {
    if (statIfPresent(staged)) unlinkSync(staged);
    rmdirSync(dir);
  }
}

function installLauncherFile(file, source, createdDirectories) {
  ensureDirectory(path.dirname(file), createdDirectories);
  const previous = statIfPresent(file);
  if (previous && !previous.isFile()) throw new Error(`Invalid prior CLI launcher: ${file}`);
  const mode = previous ? previous.mode & 0o7777 : 0o600;
  const previousBytes = previous ? readFileSync(file) : undefined;
  const digest = createHash('sha256').update(source).digest('hex');
  writeLauncher(file, source, mode);
  return {
    digest,
    restore() {
      if (!statIfPresent(file)?.isFile() || sha256(file) !== digest) {
        throw new Error(
          `CLI launcher changed during native testing: ${file}. Run native tests in an isolated checkout.`
        );
      }
      if (previousBytes !== undefined) {
        writeLauncher(file, previousBytes, mode);
      } else {
        unlinkSync(file);
      }
    },
  };
}

function installLauncher(executable, trace) {
  // Refuse to touch either path if it ever becomes a tracked file.
  for (const file of [launcherPath, binLauncherPath]) {
    execFileSync('git', ['check-ignore', '-q', '--', path.relative(root, file)], { cwd: root });
  }
  const createdDirectories = [];
  const launchers = [];
  function restore() {
    const failures = [];
    for (const launcher of launchers.slice().reverse()) {
      try {
        launcher.restore();
      } catch (error) {
        failures.push(error.message);
      }
    }
    for (const dir of createdDirectories.slice().reverse()) {
      try {
        rmdirSync(dir); // Remove only directories we created, and only if empty.
      } catch (error) {
        failures.push(error.message);
      }
    }
    if (failures.length) throw new Error(failures.join('\n'));
  }
  try {
    const commands = installLauncherFile(
      launcherPath,
      launcherSource(executable, trace),
      createdDirectories
    );
    launchers.push(commands);
    const bin = installLauncherFile(
      binLauncherPath,
      "#!/usr/bin/env node\nimport '../dist/commands.js';\n",
      createdDirectories
    );
    launchers.push(bin);
    return { digest: commands.digest, binDigest: bin.digest, restore };
  } catch (error) {
    restore();
    throw error;
  }
}

let activeChild;
let interrupted;
const forward = (signal) => {
  interrupted = signal;
  activeChild?.kill(signal);
};
const handlers = new Map(['SIGINT', 'SIGTERM'].map((signal) => [signal, () => forward(signal)]));
for (const [signal, handler] of handlers) process.on(signal, handler);

function runTool(args, env) {
  return new Promise((resolve, reject) => {
    const pnpm = process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm';
    const child = spawn(pnpm, ['exec', ...args], {
      cwd: root,
      stdio: 'inherit',
      env,
      shell: process.platform === 'win32',
    });
    activeChild = child;
    child.on('error', reject);
    child.on('exit', (code, signal) => {
      activeChild = undefined;
      resolve(code ?? (signal ? 1 : 0));
    });
  });
}

async function runLane(lane, env, launcher) {
  if (lane === 'unit') {
    return runTool(['vitest', 'run', '--config', 'test-harness/vitest.config.ts'], env);
  }
  const config = ['--config', 'acceptance/playwright.config.ts'];
  const generated = await runTool(['bddgen', ...config], env);
  if (generated || interrupted) return generated || 1;
  for (const [file, digest] of [
    [launcherPath, launcher.digest],
    [binLauncherPath, launcher.binDigest],
  ]) {
    if (!lstatSync(file).isFile() || sha256(file) !== digest) {
      throw new Error(`Native CLI launcher changed during test generation: ${file}`);
    }
  }
  return runTool(['playwright', 'test', ...config, ...process.argv.slice(3)], env);
}

async function main() {
  const lane = process.argv[2] ?? 'all';
  const { values: options } = parseArgs({
    args: process.argv.slice(3),
    options: {
      project: { type: 'string' },
      workers: { type: 'string' },
      grep: { type: 'string' },
      'grep-invert': { type: 'string' },
    },
  });
  if (
    !['unit', 'e2e', 'all'].includes(lane) ||
    (lane !== 'e2e' && process.argv.length > 3) ||
    (options.project !== undefined &&
      !/^(regression|compatibility|project-status|review|registry)$/.test(options.project)) ||
    (options.workers !== undefined && !/^[1-9]\d*$/.test(options.workers))
  ) {
    throw new Error(
      'Usage: node test-harness/run.mjs [unit|e2e [--project=regression|compatibility|project-status|review|registry] [--workers=N] [--grep|--grep-invert pattern]|all]'
    );
  }
  mkdirSync(outputRoot, { recursive: true });
  const lock = path.join(outputRoot, 'harness.lock');
  mkdirSync(lock);
  try {
    const output = mkdtempSync(path.join(outputRoot, 'run-'));
    const [cli, bridge] = nativeCandidates(output);
    const trace = path.join(output, 'trace.jsonl');
    writeFileSync(trace, '', { flag: 'wx' });
    const commit = execFileSync('git', ['rev-parse', 'HEAD'], {
      cwd: root,
      encoding: 'utf8',
    }).trim();
    writeFileSync(
      path.join(output, 'provenance.json'),
      JSON.stringify({ commit, cli, bridge, lane }, null, 2) + '\n'
    );
    console.log(`Native evidence directory: ${output}`);
    const env = {
      ...process.env,
      CONTRACTUAL_NATIVE_CLI: cli.executable,
      CONTRACTUAL_NATIVE_TEST_BRIDGE: bridge.executable,
      CONTRACTUAL_NATIVE_TEST_TRACE: trace,
      CONTRACTUAL_BDD_PROJECT: options.project ?? 'regression,compatibility',
    };
    const lanes = lane === 'all' ? ['unit', 'e2e'] : [lane];
    for (const current of lanes) {
      if (interrupted) break;
      const launcher = current === 'e2e' ? installLauncher(cli.executable, trace) : undefined;
      try {
        const status = await runLane(
          current,
          {
            ...env,
            CONTRACTUAL_NATIVE_TEST_REPORT: path.join(output, `${current}-tests.json`),
            JUNIT_OUTPUT_DIR: output,
            JUNIT_OUTPUT_NAME: `${current}-junit`,
          },
          launcher
        );
        if (status) process.exitCode ||= status;
      } finally {
        launcher?.restore();
      }
    }
    if (sha256(cli.executable) !== cli.sha256 || sha256(bridge.executable) !== bridge.sha256) {
      throw new Error('A native executable changed during the test run');
    }
    if (interrupted) process.exitCode = interrupted === 'SIGINT' ? 130 : 143;
  } finally {
    rmdirSync(lock);
  }
}

try {
  await main();
} catch (error) {
  console.error(error instanceof Error ? error.message : String(error));
  process.exitCode = 1;
} finally {
  for (const [signal, handler] of handlers) process.off(signal, handler);
}
