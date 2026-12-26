import { readdirSync } from 'node:fs';
import { basename, join } from 'node:path';
import type {
  FullConfig,
  Reporter,
  Suite,
  TestCase,
  TestResult,
  TestStep,
} from '@playwright/test/reporter';
import { readFeature } from '../mapper/gherkin.js';

function assertions(steps: TestStep[]): number {
  return steps.reduce(
    (count, step) => count + (step.category === 'expect' ? 1 : assertions(step.steps)),
    0
  );
}

// An assertion during setup cannot substitute for one on a promised outcome.
export default class AssertionReporter implements Reporter {
  private readonly failures: string[] = [];
  private attemptedOutcomes = 0;
  private attemptedAssertions = 0;

  // Only an unfiltered listing can detect a whole missing spec or a dropped example.
  onBegin(_config: FullConfig, suite: Suite) {
    if (process.env.CONTRACTUAL_CHECK_FEATURES !== '1') return;
    const key = (name: string, title: string, tags: string[], skip: boolean) =>
      JSON.stringify([name, title, [...tags].sort(), skip]);
    const expected = new Set<string>();
    const dir = join(import.meta.dirname, '../features');
    for (const file of readdirSync(dir).filter((f) => f.endsWith('.feature'))) {
      for (const { title, tag } of readFeature(join(dir, file)).cases) {
        if (!tag.includes('@integration'))
          expected.add(key(basename(file, '.feature'), title, tag, tag.includes('@skip')));
      }
    }
    for (const test of suite.allTests()) {
      const id = key(
        basename(test.location.file, '.spec.ts'),
        test.title,
        test.tags,
        test.expectedStatus === 'skipped'
      );
      if (!expected.delete(id)) this.failures.push('Unexpected or duplicate test: ' + id);
    }
    for (const id of expected) this.failures.push('Missing test: ' + id);
  }

  onTestEnd(test: TestCase, result: TestResult) {
    if (result.status === 'skipped') return;
    const passed = result.status === 'passed';
    let checking = false;
    let outcomes = 0;
    for (const step of result.steps) {
      if (step.category !== 'test.step') continue;
      if (/^(Given|When) /.test(step.title)) checking = false;
      if (/^Then /.test(step.title)) checking = true;
      if (!checking || !/^(Then|And|But|\*) /.test(step.title)) continue;
      outcomes++;
      const count = assertions(step.steps);
      if (passed && !count)
        this.failures.push('Missing assertion: ' + test.title + ' > ' + step.title);
      this.attemptedAssertions += count;
    }
    if (passed && !outcomes) this.failures.push('Missing outcome: ' + test.title);
    this.attemptedOutcomes += outcomes;
  }

  async onEnd() {
    console.log(
      `Attempted ${this.attemptedAssertions} assertions across ${this.attemptedOutcomes} outcome steps.`
    );
    if (this.failures.length) {
      console.error(this.failures.join('\n'));
      return { status: 'failed' as const };
    }
  }
}
