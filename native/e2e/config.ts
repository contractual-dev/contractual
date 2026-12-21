import { accessSync, constants, lstatSync, readFileSync, realpathSync } from 'node:fs';
import { createHash } from 'node:crypto';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';
import type { Plugin } from 'vite';

const root = fileURLToPath(new URL('../..', import.meta.url));
const packagesRoot = path.join(root, 'packages');
const cliLauncher = path.join(packagesRoot, 'cli/dist/commands.js');
const binLauncher = path.join(packagesRoot, 'cli/bin/cli.js');

function adapter(name: string): string {
  return fileURLToPath(new URL(`./adapters/${name}.ts`, import.meta.url));
}

// Match complete source paths after importer-relative resolution. A short name such as
// ./differ.js must never alias an unrelated module with the same filename.
const directImports = new Map(
  [
    ['packages/differs.openapi/src/differ.js', adapter('openapi')],
    ['packages/differs.openapi/src/structural.js', adapter('openapi')],
    ['packages/differs.json-schema/src/compare.js', adapter('json-schema-differ')],
    ['packages/governance/linters/json-schema-ajv.js', adapter('json-schema-linter')],
    ['packages/governance/linters/json-schema-rules.js', adapter('json-schema-rules')],
    ['packages/cli/src/config/loader.js', adapter('config')],
    ['packages/changesets/versioning/spec-updater.js', adapter('changesets')],
  ].map(([source, target]) => [path.join(root, source), target])
);

function nativeImports(): Plugin {
  return {
    name: 'contractual-native-test-imports',
    enforce: 'pre',
    resolveId(source, importer) {
      if (source.startsWith('@contractual/')) {
        if (source === '@contractual/differs.core') return adapter('core');
        throw new Error(`Unexpected legacy package runtime import in native tests: ${source}`);
      }
      if (!importer || (!source.startsWith('.') && !path.isAbsolute(source))) return null;
      const sourcePath = path.resolve(path.dirname(importer.split('?')[0]), source);
      return directImports.get(sourcePath) ?? null;
    },
    transform(_code, id) {
      const sourcePath = id.split('?')[0];
      if (
        sourcePath.startsWith(packagesRoot + path.sep) &&
        !/\.(test|spec)\.ts$/.test(sourcePath)
      ) {
        throw new Error(`Legacy package implementation reached native test runtime: ${sourcePath}`);
      }
    },
  };
}

function requiredExecutable(name: string): string {
  const value = process.env[name];
  if (!value || !path.isAbsolute(value))
    throw new Error(`${name} must be an absolute executable path`);
  accessSync(value, constants.X_OK);
  return realpathSync(value);
}

function verifyLauncher(file: string, variable: string) {
  const expected = process.env[variable];
  if (
    !expected ||
    !lstatSync(file).isFile() ||
    createHash('sha256').update(readFileSync(file)).digest('hex') !== expected
  ) {
    throw new Error(`Native CLI launcher ${file} is missing or outdated. Run native/e2e/run.mjs`);
  }
}

export function nativeConfig(lane: 'unit' | 'e2e') {
  const bridge = requiredExecutable('CONTRACTUAL_NATIVE_TEST_BRIDGE');
  const trace = process.env.CONTRACTUAL_NATIVE_TEST_TRACE;
  if (!trace || !path.isAbsolute(trace)) {
    throw new Error('CONTRACTUAL_NATIVE_TEST_TRACE must be an absolute trace file path');
  }
  const report = process.env.CONTRACTUAL_NATIVE_TEST_REPORT;
  if (report && !path.isAbsolute(report)) {
    throw new Error('CONTRACTUAL_NATIVE_TEST_REPORT must be an absolute path');
  }
  if (lane === 'e2e') {
    requiredExecutable('CONTRACTUAL_NATIVE_CLI');
    verifyLauncher(cliLauncher, 'CONTRACTUAL_NATIVE_LAUNCHER_SHA256');
    verifyLauncher(binLauncher, 'CONTRACTUAL_NATIVE_BIN_LAUNCHER_SHA256');
  }
  return defineConfig({
    root,
    resolve: {
      alias: [{ find: /^@contractual\/differs\.core$/, replacement: adapter('core') }],
    },
    plugins: [nativeImports()],
    test: {
      ...(report
        ? {
            reporters: lane === 'unit' ? ['json'] : ['default', 'json'],
            outputFile: { json: report },
          }
        : {}),
      env: {
        CONTRACTUAL_NATIVE_TEST_BRIDGE: bridge,
        CONTRACTUAL_NATIVE_TEST_TRACE: trace,
      },
    },
  });
}
