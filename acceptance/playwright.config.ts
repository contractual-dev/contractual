import { existsSync } from 'node:fs';
import { availableParallelism } from 'node:os';
import { defineConfig } from '@playwright/test';

const report = process.env.CONTRACTUAL_NATIVE_TEST_REPORT;
const registry = { name: 'registry', testDir: 'registry' };
// Without a receiver H1 fails before using J4. Keep that failure off the shared worker.
const receiver = process.env.CONTRACTUAL_NATIVE_HANDOFF ?? process.env.CONTRACTUAL_NATIVE_CLI;
const sharedPublication = receiver && existsSync(receiver)
  ? /(?=.*@J4\b)(?=.*@(?:G4|N2|H1)\b)/
  : /(?=.*@J4\b)(?=.*@(?:G4|N2)\b)/;

export default defineConfig({
  projects: [
    { name: 'regression', testDir: 'regression' },
    { name: 'compatibility', testDir: 'compatibility' },
    { name: 'project-status', testDir: 'workspace' },
    { name: 'review', testDir: 'review' },
    // Both groups are selectable with --project=registry.
    { ...registry, grepInvert: sharedPublication },
    { ...registry, grep: sharedPublication, workers: 1, fullyParallel: false },
  ],
  outputDir: 'dist/results',
  timeout: 60_000,
  workers: Math.min(4, availableParallelism()),
  fullyParallel: true,
  retries: 0,
  forbidOnly: true,
  reporter: [
    ['dot'],
    ['./fixtures/assertion-reporter.ts'],
    ...(report ? [['json', { outputFile: report }] as ['json', { outputFile: string }]] : []),
  ],
});
