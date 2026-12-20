// Test harness for the frozen Vitest suites. The shipping CLI has no bridge commands.
import { spawn, execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  accessSync,
  constants,
  chmodSync,
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmdirSync,
  unlinkSync,
  writeFileSync,
} from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../..', import.meta.url));
const outputRoot = path.join(root, 'native/e2e/dist');
const launcherPath = path.join(root, 'packages/cli/dist/commands.js');
const unitMethods = [
  'core.walk',
  'core.deepEqual',
  'core.assembleResult',
  'openapi.diffObjects',
  'openapi.diffStructural',
  'jsonschema.lintFile',
  'changesets.updateSpecVersion',
];
const e2eMethods = [
  'jsonschema.compareSchemas',
  'jsonschema.checkCompatibility',
  'jsonschema.lintRules',
  'jsonschema.availableLintRules',
  'jsonschema.lintRuleDescription',
  'jsonschema.runLintRules',
  'jsonschema.lintObject',
  'jsonschema.lintFile',
  'config.resolveContractPaths',
];

function sha256(file) {
  return createHash('sha256').update(readFileSync(file)).digest('hex');
}

function candidate(name, packagePath) {
  const supplied = process.env[name];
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

function launcherSource(executable, trace) {
  // This file is generated at the ignored dist target imported by the original node bin/cli.js.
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

function installLauncher(executable, trace) {
  // Refuse to change this path if it ever becomes a tracked file.
  execFileSync('git', ['check-ignore', '-q', '--', path.relative(root, launcherPath)], {
    cwd: root,
  });
  const dir = path.dirname(launcherPath);
  const existed = existsSync(dir);
  if (existed && !lstatSync(dir).isDirectory())
    throw new Error(`Invalid CLI dist directory: ${dir}`);
  const previous = existsSync(launcherPath) ? lstatSync(launcherPath) : undefined;
  if (previous && !previous.isFile())
    throw new Error(`Invalid prior CLI launcher: ${launcherPath}`);
  const previousBytes = previous ? readFileSync(launcherPath) : undefined;
  mkdirSync(dir, { recursive: true });
  const source = launcherSource(executable, trace);
  writeFileSync(launcherPath, source);
  const digest = sha256(launcherPath);
  return {
    digest,
    restore() {
      if (!existsSync(launcherPath) || sha256(launcherPath) !== digest) {
        throw new Error(
          'CLI dist changed during native testing. Run legacy build and native tests sequentially or in separate checkouts.'
        );
      }
      if (previousBytes !== undefined) {
        writeFileSync(launcherPath, previousBytes);
        chmodSync(launcherPath, previous.mode);
      } else {
        unlinkSync(launcherPath);
        if (!existed) rmdirSync(dir);
      }
    },
  };
}

function readTrace(file) {
  return readFileSync(file, 'utf8')
    .split('\n')
    .filter(Boolean)
    .map((line) => JSON.parse(line));
}

function verifyTrace(records, lane, cli, bridge) {
  const methods = new Set();
  let cliCalls = 0;
  for (const record of records) {
    if (
      record.kind === 'bridge' &&
      record.executable === bridge.executable &&
      typeof record.method === 'string'
    ) {
      methods.add(record.method);
    } else if (
      record.kind === 'cli' &&
      record.executable === cli.executable &&
      Array.isArray(record.args)
    ) {
      cliCalls++;
    } else {
      throw new Error(`Unexpected native execution trace record: ${JSON.stringify(record)}`);
    }
  }
  const required = lane === 'unit' ? unitMethods : e2eMethods;
  const missing = required.filter((method) => !methods.has(method));
  if (missing.length || (lane === 'e2e' && cliCalls === 0) || (lane === 'unit' && cliCalls !== 0)) {
    throw new Error(
      `Missing or unexpected native execution in ${lane}: CLI calls=${cliCalls}, missing methods=${missing.join(', ')}`
    );
  }
  console.log(
    `Native ${lane} trace verified (${cliCalls} CLI calls, ${methods.size} bridge methods).`
  );
}

let activeChild;
let interrupted;
const forward = (signal) => {
  interrupted = signal;
  activeChild?.kill(signal);
};
const handlers = new Map(['SIGINT', 'SIGTERM'].map((signal) => [signal, () => forward(signal)]));
for (const [signal, handler] of handlers) process.on(signal, handler);

function runVitest(lane, env) {
  return new Promise((resolve, reject) => {
    const config = lane === 'unit' ? 'vitest.config.ts' : 'vitest.config.e2e.ts';
    // pnpm's Vitest executable uses the pinned workspace installation.
    const pnpm = process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm';
    const child = spawn(pnpm, ['exec', 'vitest', 'run', '--config', `native/e2e/${config}`], {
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

async function main() {
  const lane = process.argv[2] ?? 'all';
  if (!['unit', 'e2e', 'all'].includes(lane) || process.argv.length > 3) {
    throw new Error('Usage: node native/e2e/run.mjs [unit|e2e|all]');
  }
  const cli = candidate(
    'CONTRACTUAL_NATIVE_CLI',
    'github.com/contractual-dev/contractual/cmd/contractual'
  );
  const bridge = candidate(
    'CONTRACTUAL_NATIVE_TEST_BRIDGE',
    'github.com/contractual-dev/contractual/native/e2e/bridge'
  );
  mkdirSync(outputRoot, { recursive: true });
  const lock = path.join(outputRoot, 'harness.lock');
  mkdirSync(lock);
  try {
    const output = mkdtempSync(path.join(outputRoot, 'run-'));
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
    };
    const lanes = lane === 'all' ? ['unit', 'e2e'] : [lane];
    const results = {};
    for (const current of lanes) {
      if (interrupted) break;
      const start = readTrace(trace).length;
      const launcher = current === 'e2e' ? installLauncher(cli.executable, trace) : undefined;
      try {
        const status = await runVitest(current, {
          ...env,
          CONTRACTUAL_NATIVE_LAUNCHER_SHA256: launcher?.digest ?? '',
        });
        let traceError;
        try {
          verifyTrace(readTrace(trace).slice(start), current, cli, bridge);
        } catch (error) {
          traceError = error.message;
          console.error(traceError);
        }
        results[current] = { status, traceError };
      } finally {
        launcher?.restore();
      }
    }
    writeFileSync(path.join(output, 'results.json'), JSON.stringify(results, null, 2) + '\n');
    if (sha256(cli.executable) !== cli.sha256 || sha256(bridge.executable) !== bridge.sha256) {
      throw new Error('A native executable changed during the test run');
    }
    if (interrupted) process.exitCode = interrupted === 'SIGINT' ? 130 : 143;
    else if (Object.values(results).some((result) => result.status !== 0 || result.traceError))
      process.exitCode = 1;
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
