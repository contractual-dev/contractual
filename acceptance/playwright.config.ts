import { defineConfig } from '@playwright/test';
import { defineBddConfig } from 'playwright-bdd';

const report = process.env.CONTRACTUAL_NATIVE_TEST_REPORT;
const testDir = defineBddConfig({
  features: 'features/*.feature',
  tags: '@regression',
  steps: ['support/bdd.ts', 'steps/*.ts'],
  outputDir: 'dist/features-gen',
  missingSteps: 'fail-on-gen',
});

export default defineConfig({
  testDir,
  outputDir: 'dist/results',
  timeout: 60_000,
  workers: 1,
  retries: 0,
  forbidOnly: true,
  reporter: [
    ['dot'],
    ['./fixtures/assertion-reporter.ts'],
    ...(report ? [['json', { outputFile: report }] as ['json', { outputFile: string }]] : []),
  ],
});
