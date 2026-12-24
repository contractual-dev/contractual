import { defineConfig } from '@playwright/test';
import { defineBddProject } from 'playwright-bdd';

const report = process.env.CONTRACTUAL_NATIVE_TEST_REPORT;
const steps = ['support/bdd.ts', 'support/project.ts', 'steps/*.ts'];

export default defineConfig({
  projects: [
    defineBddProject({
      name: 'regression',
      features: 'features/*.feature',
      tags: '@regression',
      steps,
      outputDir: 'dist/features-gen/regression',
      missingSteps: 'fail-on-gen',
    }),
    defineBddProject({
      name: 'project-status',
      features: ['features/project-status.feature', 'features/workspace-setup.feature'],
      steps,
      outputDir: 'dist/features-gen/project-status',
      missingSteps: 'fail-on-gen',
    }),
  ],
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
