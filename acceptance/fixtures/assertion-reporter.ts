import type { Reporter, TestCase, TestResult, TestStep } from '@playwright/test/reporter';

function assertions(steps: TestStep[]): number {
  return steps.reduce(
    (count, step) => count + (step.category === 'expect' ? 1 : assertions(step.steps)),
    0
  );
}

// An assertion during setup cannot substitute for one on a promised outcome.
export default class AssertionReporter implements Reporter {
  private readonly empty: string[] = [];
  private attemptedOutcomes = 0;
  private attemptedAssertions = 0;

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
      if (passed && !count) this.empty.push(test.title + ' > ' + step.title);
      this.attemptedAssertions += count;
    }
    if (passed && !outcomes) this.empty.push(test.title);
    this.attemptedOutcomes += outcomes;
  }

  async onEnd() {
    console.log(
      `Attempted ${this.attemptedAssertions} assertions across ${this.attemptedOutcomes} outcome steps.`
    );
    if (this.empty.length) {
      console.error('Missing Playwright assertions:\n' + this.empty.join('\n'));
      return { status: 'failed' as const };
    }
  }
}
