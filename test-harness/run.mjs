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

const root = path.resolve(fileURLToPath(new URL('..', import.meta.url)));
const outputRoot = path.join(root, 'test-harness/dist');
const launcherPath = path.join(root, 'packages/cli/dist/commands.js');
const binLauncherPath = path.join(root, 'packages/cli/bin/cli.js');
const frozenManifest = path.join(root, 'test-harness/frozen.sha256');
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
  // The index still lists unstaged deletions. Compare the actual working tree
  // with the full manifest, then hash every pinned input independently.
  const inputs = execFileSync(
    'git',
    ['ls-files', '-z', '--cached', '--others', '--exclude-standard'],
    { cwd: root, encoding: 'utf8' }
  )
    .split('\0')
    .filter((file) => {
      if (!file) return false;
      const info = statIfPresent(path.join(root, file));
      if (!info) return false;
      if ((expected.has(file) || file.startsWith('acceptance/features/')) && !info.isFile()) {
        throw new Error('Expected a regular test input: ' + file);
      }
      return true;
    })
    .filter(
      (file) =>
        file === 'test-harness/e2e-inventory.json' ||
        file.startsWith('acceptance/support/') ||
        file.startsWith('acceptance/fixtures/') ||
        file === 'acceptance/playwright.config.ts' ||
        file.startsWith('acceptance/steps/') ||
        (file.startsWith('acceptance/features/') &&
          file.endsWith('.feature') &&
          /(?:^|\s)@regression(?:\s|$)/.test(readFileSync(path.join(root, file), 'utf8'))) ||
        file.startsWith('tests/') ||
        /\.(test|spec)\.ts$/.test(file) ||
        (!file.startsWith('test-harness/') && path.basename(file).startsWith('vitest.config.'))
    );
  if (inputs.length !== expected.size || inputs.some((file) => !expected.has(file))) {
    throw new Error('Frozen test input paths differ from the baseline manifest');
  }
  for (const [file, digest] of expected) {
    if (sha256(path.join(root, file)) !== digest) throw new Error(`Frozen input changed: ${file}`);
  }
  console.log(`Verified ${expected.size} frozen test inputs.`);
}

function unitInventory(report) {
  const expected = expectedInventory.unit;
  if (
    !report.success ||
    report.numTotalTests !== expected.count ||
    report.numPassedTests !== expected.passed ||
    report.numPendingTests !== expected.skipped ||
    report.numFailedTests !== 0
  ) {
    throw new Error('Unexpected Vitest results');
  }
  return report.testResults.flatMap((testFile) =>
    testFile.assertionResults.map((test) => [
      path.relative(root, testFile.name).split(path.sep).join('/'),
      test.fullName,
      test.status,
    ])
  );
}

// Reconstruct the original Vitest identities from actual Playwright results.
// Keep both the case map and the original independent inventory digest pinned.
function regressionInventory(report) {
  const baseline = JSON.parse(
    readFileSync(path.join(root, 'test-harness/e2e-inventory.json'), 'utf8')
  );
  const remaining = new Map(Object.entries(baseline));
  const rows = [];
  function visit(suite) {
    for (const spec of suite.specs ?? []) {
      const tags = spec.tags.map((tag) => tag.replace(/^@/, ''));
      const ids = tags.filter((tag) => /^R\d{2}[A-Z]?-\d{2}$/.test(tag));
      const [id] = ids;
      if (!tags.includes('regression') || ids.length !== 1 || !remaining.has(id)) {
        throw new Error(`Missing, duplicate or unknown regression ID: ${spec.title} [${ids}]`);
      }
      const [test] = spec.tests;
      if (spec.tests.length !== 1 || test.results.length !== 1) {
        throw new Error(`Expected one execution for ${id}, without retries`);
      }
      const status = test.results[0].status;
      const skip = id === 'R02-03';
      if (
        status !== (skip ? 'skipped' : 'passed') ||
        test.status !== (skip ? 'skipped' : 'expected')
      ) {
        throw new Error(`Unexpected regression outcome for ${id}: ${status} (${test.status})`);
      }
      rows.push([...remaining.get(id), status]);
      remaining.delete(id);
    }
    for (const child of suite.suites ?? []) visit(child);
  }
  visit(report);
  if (remaining.size) {
    throw new Error(`Missing regression cases: ${[...remaining.keys()].join(', ')}`);
  }
  if (report.errors.length) throw new Error('Playwright reported a suite error');
  return rows;
}

function verifyInventory(file, lane) {
  const report = JSON.parse(readFileSync(file, 'utf8'));
  const tests = lane === 'unit' ? unitInventory(report) : regressionInventory(report);
  const passed = tests.filter(([, , status]) => status === 'passed').length;
  const skipped = tests.filter(([, , status]) => status === 'skipped').length;
  const rows = tests.map((row) => JSON.stringify(row)).sort();
  const digest = createHash('sha256')
    .update(rows.join('\n') + '\n')
    .digest('hex');
  const expected = expectedInventory[lane];
  if (
    passed !== expected.passed ||
    skipped !== expected.skipped ||
    rows.length !== expected.count ||
    new Set(rows).size !== rows.length ||
    digest !== expected.digest
  ) {
    throw new Error(
      `Native ${lane} inventory mismatch: ${passed} passed, ${skipped} skipped, digest ${digest}`
    );
  }
  console.log(
    `Native ${lane} inventory verified (${expected.passed} passed, ${expected.skipped} skipped).`
  );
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

async function runLane(lane, env) {
  if (lane === 'unit') {
    return runTool(['vitest', 'run', '--config', 'test-harness/vitest.config.ts'], env);
  }
  const config = ['--config', 'acceptance/playwright.config.ts'];
  const generated = await runTool(['bddgen', ...config], env);
  if (generated || interrupted) return generated || 1;
  for (const [file, digest] of [
    [launcherPath, env.CONTRACTUAL_NATIVE_LAUNCHER_SHA256],
    [binLauncherPath, env.CONTRACTUAL_NATIVE_BIN_LAUNCHER_SHA256],
  ]) {
    if (!lstatSync(file).isFile() || sha256(file) !== digest) {
      throw new Error(`Native CLI launcher changed during test generation: ${file}`);
    }
  }
  return runTool(['playwright', 'test', ...config], env);
}

async function main() {
  const lane = process.argv[2] ?? 'all';
  if (!['unit', 'e2e', 'all'].includes(lane) || process.argv.length > 3) {
    throw new Error('Usage: node test-harness/run.mjs [unit|e2e|all]');
  }
  verifyFrozenInputs();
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
    };
    const lanes = lane === 'all' ? ['unit', 'e2e'] : [lane];
    const results = {};
    for (const current of lanes) {
      if (interrupted) break;
      const start = readTrace(trace).length;
      const launcher = current === 'e2e' ? installLauncher(cli.executable, trace) : undefined;
      const report = path.join(output, `${current}-tests.json`);
      try {
        const status = await runLane(current, {
          ...env,
          CONTRACTUAL_NATIVE_LAUNCHER_SHA256: launcher?.digest ?? '',
          CONTRACTUAL_NATIVE_BIN_LAUNCHER_SHA256: launcher?.binDigest ?? '',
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
