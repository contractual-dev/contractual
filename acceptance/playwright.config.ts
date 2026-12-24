import { defineConfig } from '@playwright/test';
import { defineBddProject } from 'playwright-bdd';

const report = process.env.CONTRACTUAL_NATIVE_TEST_REPORT;
const steps = ['support/bdd.ts', 'support/project.ts', 'steps/*.ts'];

const projects = [
  {
    name: 'regression',
    features: 'features/*.feature',
    tags: '@regression',
    steps,
  },
  {
    name: 'project-status',
    features: ['features/project-status.feature', 'features/workspace-setup.feature'],
    steps,
  },
  {
    name: 'review',
    features: [
      'features/workspace-edit.feature',
      'features/workspace-package.feature',
      'features/review-changesets.feature',
      'features/review-cli.feature',
      'features/review-managed-versions.feature',
      'features/review-comparisons.feature',
      'features/review-prereleases.feature',
      'features/release-history.feature',
    ],
    steps: 'review/*.ts',
  },
  {
    name: 'registry',
    features: [
      'features/release-publication.feature',
      'features/artifact-delivery.feature',
      'features/registry-consumption.feature',
      'features/registry-native-tools.feature',
      'features/release-channels.feature',
      'features/release-recovery.feature',
    ],
    steps: 'registry/*.ts',
  },
];
const selected = process.env.CONTRACTUAL_BDD_PROJECT;
export default defineConfig({
  projects: projects
    .filter(({ name }) => !selected || selected === name)
    .map((project) =>
      defineBddProject({
        ...project,
        outputDir: 'dist/features-gen/' + project.name,
        missingSteps: 'fail-on-gen',
      })
    ),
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
