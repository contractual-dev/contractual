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
  private checkedOutcomes = 0;
  private checkedAssertions = 0;

  onTestEnd(test: TestCase, result: TestResult) {
    if (result.status !== 'passed') return;
    let checking = false;
    let outcomes = 0;
    for (const step of result.steps) {
      if (step.category !== 'test.step') continue;
      if (/^(Given|When) /.test(step.title)) checking = false;
      if (/^Then /.test(step.title)) checking = true;
      if (!checking || !/^(Then|And|But) /.test(step.title)) continue;
      outcomes++;
      const count = assertions(step.steps);
      if (!count) this.empty.push(test.title + ' > ' + step.title);
      this.checkedAssertions += count;
    }
    if (!outcomes) this.empty.push(test.title);
    this.checkedOutcomes += outcomes;
  }

  async onEnd() {
    if (this.empty.length) {
      console.error('Missing Playwright assertions:\n' + this.empty.join('\n'));
      return { status: 'failed' as const };
    }
    console.log(
      'Verified ' +
        this.checkedAssertions +
        ' assertions across ' +
        this.checkedOutcomes +
        ' outcome steps.'
    );
  }
}
