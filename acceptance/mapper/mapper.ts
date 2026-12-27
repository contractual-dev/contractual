import { basename } from 'node:path';
import { test as base, mergeTests, type TestType } from '@playwright/test';
import { readFeature } from './gherkin.js';

type Case = ReturnType<typeof readFeature>['cases'][number];
type Argument = NonNullable<Case['steps'][number]['argument']>;

export class StepArgument {
  constructor(private readonly value: Argument) {}

  get docString() {
    if (!this.value.docString) throw Error('Expected a Doc String');
    return this.value.docString.content;
  }

  private get table() {
    if (!this.value.dataTable) throw Error('Expected a Data Table');
    return this.value.dataTable;
  }

  rows() {
    return this.table.rows.slice(1).map((row) => row.cells.map((cell) => cell.value));
  }

  hashes(): Record<string, string>[] {
    const headers = this.table.rows[0].cells;
    return this.rows().map((row) => Object.fromEntries(headers.map((h, i) => [h.value, row[i]])));
  }
}

type Step = <T>(text: string, run: (input: StepArgument) => T | Promise<T>) => Promise<T>;

function invoke<T>(run: (input: StepArgument) => T, argument?: Argument) {
  if (argument) return run(new StepArgument(argument));
  return (run as () => T)();
}

type Fixtures = Record<'Given' | 'When' | 'Then' | 'And' | 'But' | 'Star', Step> & {
  row: Case['values'];
  check: (keyword: string) => Step;
};
type Registration = [string, { tag: string[] }];

function steps(file: string, selected: Map<string, Case>) {
  return base.extend<Fixtures>({
    row: async ({}, use, info) => use(selected.get(info.title)!.values),
    check: [
      async ({}, use, info) => {
        const scenario = selected.get(info.title);
        if (!scenario || basename(info.file, '.spec.ts') !== basename(file, '.feature'))
          throw Error('Missing Gherkin binding for ' + info.file + ': ' + info.title);
        const { steps } = scenario;
        let i = 0;
        await use((keyword) => async (text, run) => {
          const actual = keyword + ' ' + text;
          const next = steps[i];
          if (actual !== next?.label)
            throw Error('Expected ' + (next?.label ?? 'end') + ', got ' + actual);
          const argument = next.argument;
          if (run.length !== (argument ? 1 : 0))
            throw Error('Unexpected step arguments for ' + actual);
          i++;
          return base.step(actual, async () => invoke(run, argument));
        });
        if (info.status === 'passed' && i !== steps.length)
          throw Error('Missing step: ' + steps[i].label);
      },
      { auto: true },
    ],
    Given: ({ check }, use) => use(check('Given')),
    When: ({ check }, use) => use(check('When')),
    Then: ({ check }, use) => use(check('Then')),
    And: ({ check }, use) => use(check('And')),
    But: ({ check }, use) => use(check('But')),
    Star: ({ check }, use) => use(check('*')),
  });
}

export function Feature<T extends {}, W extends {}>(
  project: TestType<T, W>,
  file: string,
  define: (api: {
    test: TestType<T & Fixtures, W>;
    Scenario: (name: string) => Registration;
    Examples: (name: string) => Registration[];
    Rule: (name: string, body: () => void) => void;
    Background: TestType<T & Fixtures, W>['beforeEach'];
  }) => void
) {
  const feature = readFeature(file);
  // Match authored declarations during collection. Each worker checks the steps it executes.
  const remaining = new Set(feature.cases);
  const selected = new Map<string, Case>();
  const test = mergeTests(project, steps(file, selected));

  test.describe(feature.name, () => {
    let rule = '';
    function Examples(name: string) {
      const matches = [...remaining].filter((c) => c.name === name && c.rule === rule);
      if (!matches.length) throw Error('Unknown or duplicate scenario: ' + name);
      return matches.map((c): Registration => {
        if (selected.has(c.title)) throw Error('Ambiguous scenario title: ' + c.title);
        selected.set(c.title, c);
        remaining.delete(c);
        return [c.title, { tag: c.tag }];
      });
    }
    define({
      test,
      Background: test.beforeEach,
      Rule(name, body) {
        rule = name;
        test.describe(name, body);
        rule = '';
      },
      Examples,
      Scenario(name) {
        const cases = Examples(name);
        if (cases.length !== 1) throw Error('Use Examples for ' + name);
        return cases[0];
      },
    });
    if (remaining.size)
      throw Error('Missing scenarios: ' + [...remaining].map((c) => c.title).join(', '));
  });
}
