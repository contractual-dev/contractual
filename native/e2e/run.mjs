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
const frozenManifest = path.join(root, 'native/e2e/frozen.sha256');
const expectedInventory = {
  unit: {
    count: 99,
    passed: 99,
    skipped: 0,
    digest: 'a7450ca0977f0aae9fc59d861e27091c88323d391b08f091795805126303b52e',
  },
  e2e: {
    count: 362,
    passed: 361,
    skipped: 1,
    digest: 'd1fb8f8b107ea6cdeaf693b13df66ea6497d4c7a8a8245c8f0f76601a3ce42b5',
  },
};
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

function verifyFrozenInputs() {
  const manifest = readFileSync(frozenManifest, 'utf8').trimEnd().split('\n');
  const expected = new Map();
  for (const entry of manifest) {
    const [digest, file] = entry.split('  ');
    if (!/^[a-f0-9]{64}$/.test(digest) || !file || expected.has(file)) {
      throw new Error(`Invalid frozen input manifest entry: ${entry}`);
    }
    expected.set(file, digest);
  }
  const tracked = execFileSync('git', ['ls-files', '-z'], { cwd: root, encoding: 'utf8' })
    .split('\0')
    .filter(
      (file) =>
        file &&
        !file.startsWith('native/') &&
        (file.startsWith('tests/') ||
          file.startsWith('e2e/') ||
          /\.(test|spec)\.ts$/.test(file) ||
          path.basename(file).startsWith('vitest.config.'))
    );
  if (tracked.length !== expected.size || tracked.some((file) => !expected.has(file))) {
    throw new Error('Frozen test input paths differ from the baseline manifest');
  }
  for (const [file, digest] of expected) {
    if (sha256(path.join(root, file)) !== digest) throw new Error(`Frozen input changed: ${file}`);
  }
  console.log(`Verified ${expected.size} frozen test inputs.`);
}

function verifyInventory(file, lane) {
  const report = JSON.parse(readFileSync(file, 'utf8'));
  const rows = report.testResults
    .flatMap((testFile) =>
      testFile.assertionResults.map((test) =>
        JSON.stringify([
          path.relative(root, testFile.name).split(path.sep).join('/'),
          test.fullName,
          test.status,
        ])
      )
    )
    .sort();
  const digest = createHash('sha256')
    .update(rows.join('\n') + '\n')
    .digest('hex');
  const expected = expectedInventory[lane];
  if (
    !report.success ||
    report.numTotalTests !== expected.count ||
    report.numPassedTests !== expected.passed ||
    report.numPendingTests !== expected.skipped ||
    report.numFailedTests !== 0 ||
    rows.length !== expected.count ||
    new Set(rows).size !== rows.length ||
    digest !== expected.digest
  ) {
    throw new Error(
      `Native ${lane} inventory mismatch: ${report.numPassedTests} passed, ${report.numPendingTests} skipped, ${report.numFailedTests} failed, digest ${digest}`
    );
  }
  console.log(
    `Native ${lane} inventory verified (${expected.passed} passed, ${expected.skipped} skipped).`
  );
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

function statIfPresent(file) {
  try {
    return lstatSync(file);
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
    return undefined;
  }
}

function installLauncher(executable, trace) {
  // Refuse to change this path if it ever becomes a tracked file.
  execFileSync('git', ['check-ignore', '-q', '--', path.relative(root, launcherPath)], {
    cwd: root,
  });
  const dir = path.dirname(launcherPath);
  const previousDir = statIfPresent(dir);
  if (previousDir && !previousDir.isDirectory())
    throw new Error(`Invalid CLI dist directory: ${dir}`);
  const previous = statIfPresent(launcherPath);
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
        if (!previousDir) rmdirSync(dir);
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
  verifyFrozenInputs();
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
      const report = path.join(output, `${current}-tests.json`);
      try {
        const status = await runVitest(current, {
          ...env,
          CONTRACTUAL_NATIVE_LAUNCHER_SHA256: launcher?.digest ?? '',
          CONTRACTUAL_NATIVE_TEST_REPORT: report,
          JUNIT_OUTPUT_DIR: output,
          JUNIT_OUTPUT_NAME: `${current}-junit`,
        });
        let traceError;
        try {
          verifyTrace(readTrace(trace).slice(start), current, cli, bridge);
        } catch (error) {
          traceError = error.message;
          console.error(traceError);
        }
        let inventoryError;
        try {
          verifyInventory(report, current);
        } catch (error) {
          inventoryError = error.message;
          console.error(inventoryError);
        }
        results[current] = { status, traceError, inventoryError };
      } finally {
        launcher?.restore();
      }
    }
    writeFileSync(path.join(output, 'results.json'), JSON.stringify(results, null, 2) + '\n');
    verifyFrozenInputs();
    if (sha256(cli.executable) !== cli.sha256 || sha256(bridge.executable) !== bridge.sha256) {
      throw new Error('A native executable changed during the test run');
    }
    if (interrupted) process.exitCode = interrupted === 'SIGINT' ? 130 : 143;
    else if (
      Object.values(results).some(
        (result) => result.status !== 0 || result.traceError || result.inventoryError
      )
    )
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
