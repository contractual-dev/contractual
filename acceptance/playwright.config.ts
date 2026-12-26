import { existsSync } from 'node:fs';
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
    name: 'compatibility',
    features: 'features/openapi-compatibility.feature',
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
const selected = process.env.CONTRACTUAL_BDD_PROJECT?.split(',');
// Without a receiver H1 fails before using J4. Keep that failure off the shared worker.
const receiver = process.env.CONTRACTUAL_NATIVE_HANDOFF;
const sharedPublication = receiver && existsSync(receiver)
  ? /(?=.*@J4\b)(?=.*@(?:G4|N2|H1)\b)/
  : /(?=.*@J4\b)(?=.*@(?:G4|N2)\b)/;

export default defineConfig({
  projects: projects
    .filter(({ name }) => !selected || selected.includes(name))
    .flatMap((project) => {
      const suite = defineBddProject({
        ...project,
        outputDir: 'dist/features-gen/' + project.name,
        missingSteps: 'fail-on-gen',
      });
      if (project.name !== 'registry') return [suite];
      // Keep both groups selectable with --project=registry.
      return [
        { ...suite, grepInvert: sharedPublication },
        { ...suite, grep: sharedPublication, workers: 1, fullyParallel: false },
      ];
    }),
  outputDir: 'dist/results',
  timeout: 60_000,
  workers: 4,
  fullyParallel: true,
  retries: 0,
  forbidOnly: true,
  reporter: [
    ['dot'],
    ['./fixtures/assertion-reporter.ts'],
    ...(report ? [['json', { outputFile: report }] as ['json', { outputFile: string }]] : []),
  ],
});
