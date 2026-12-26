import { stringify } from 'yaml';
import { Registry } from '../registry/verdaccio.js';
import { seed } from '../registry/packages.js';
import {
  Given,
  When,
  Then,
  expect,
  api,
  record,
  changes,
  root,
  payments,
  quiet,
  propose,
  type Checkout,
} from './acme.js';

// Same envelope as project status. Exit 1 for a completed failed policy and 2
// for an operational failure are provisional until the grouped CLI is specified.
const json = ['--format', 'json'];
const name = '@acme/payments-api';
const document = root(payments) + 'openapi.yaml';
Given(
  /^a known success and a known failure for each supported JSON command in (J[1-5]) .+$/,
  async ({ acme }, journey) => {
    acme.selector = journey;
    if (journey === 'J5') {
      const registry = (acme.registry = await Registry.start(acme.base));
      await seed(registry, '2.4.0');
      await seed(registry, '3.0.0');
      return;
    }
    acme.contract(payments, '2.4.0');
    acme.config();
    acme.commit('Start producer');
    acme.r1 = acme.approve([payments]);
  }
);

async function registryReports(acme: Checkout) {
  const registry = acme.registry!;
  for (const expected of [0, 2] as const) {
    const env = registry.env(expected === 0 ? 'reader' : 'denied');
    for (const args of [
      ['registry', 'list'],
      ['registry', 'inspect', name + '@2.4.0'],
      ['registry', 'diff', name, '--from', '2.4.0', '--to', '3.0.0'],
    ]) {
      const run = await acme.online([...args, ...json], env);
      acme.reports.push({ command: args.slice(0, 2).join(' '), expected, run });
    }
  }
}

When('I request the reports using --format json for new commands', async ({ acme }) => {
  const check = (expected: 0 | 1 | 2, ...args: string[]) => {
    const run = acme.run([...args, ...json]);
    acme.reports.push({ command: args.slice(0, 2).join(' '), expected, run });
  };
  switch (acme.selector) {
    case 'J1':
      check(0, 'contract', 'list');
      check(0, 'contract', 'lint', payments);
      acme.remove(root(payments) + 'components/Money.yaml');
      check(2, 'contract', 'lint', payments);
      acme.remove(root(payments) + 'version.json');
      check(2, 'contract', 'list');
      break;
    case 'J2':
      acme.money(['tax']);
      check(0, 'contract', 'diff', payments);
      check(0, 'contract', 'breaking', payments);
      acme.write(document, stringify(api(payments, '2.4.0', false)));
      check(1, 'contract', 'breaking', payments);
      propose(acme.dir, 'removal.md', { [payments]: 'major' }, 'Remove legacy route');
      check(0, 'changeset', 'plan');
      acme.remove(changes + 'removal.md');
      propose(acme.dir, 'minor.md', { [payments]: 'minor' }, 'Remove legacy route');
      check(1, 'changeset', 'plan');
      acme.remove(root(payments) + 'components/Money.yaml');
      check(2, 'contract', 'diff', payments);
      check(2, 'contract', 'breaking', payments);
      break;
    case 'J3':
      check(0, 'pre', 'status');
      acme.write('.contractual/pre.json', '{"tag":');
      check(2, 'pre', 'status');
      break;
    case 'J4':
      for (const outcome of [0, 2] as const) {
        if (outcome === 2) {
          acme.write(record, '{"words":');
          acme.commit('Broken release record');
          acme.share();
        }
        check(outcome, 'release', 'list');
        check(outcome, 'release', 'inspect', acme.r1.id);
        check(outcome, 'release', 'plan');
        check(outcome, 'release', 'publish');
      }
      break;
    case 'J5':
      await registryReports(acme);
      break;
  }
});
Then(
  "each command's entire stdout parses as one versioned JSON document for that operation",
  ({ acme }) => {
    expect(acme.reports.length).toBeGreaterThan(0);
    for (const { run, command } of acme.reports) {
      expect(run.stdout.trim(), command + ' stderr: ' + run.stderr).not.toBe('');
      expect(JSON.parse(run.stdout)).toMatchObject({
        command,
        reportVersion: expect.stringMatching(/^v?\d+(?:\.\d+)*$/),
      });
    }
  }
);
Then(
  'its result and process exit agree with the expected success, policy failure or operational error',
  ({ acme }) => {
    for (const { command, expected, run } of acme.reports) {
      expect(run.status, command + ' ' + run.stderr).toBe(expected);
      expect(JSON.parse(run.stdout).success, command).toBe(expected === 0);
    }
  }
);
Then('progress and diagnostics go only to stderr without prompts or spinners', ({ acme }) => {
  for (const { command, run, expected } of acme.reports) {
    expect(run.stdout + '\n' + run.stderr, command).not.toMatch(quiet);
    if (expected) expect(run.stderr.trim(), command).not.toBe('');
  }
});
Then(
  'each finding includes its native code, severity, location and an actionable explanation',
  ({ acme }) => {
    for (const { run, expected, command } of acme.reports) {
      const { findings } = JSON.parse(run.stdout);
      expect(Array.isArray(findings), command).toBe(true);
      if (expected) expect(findings.length, command).toBeGreaterThan(0);
      for (const finding of findings) {
        expect(finding).toMatchObject({
          code: expect.stringMatching(/\S/),
          severity: expect.stringMatching(/\S/),
          location: expect.stringMatching(/\S/),
          message: expect.stringMatching(/\S+\s+\S+/),
        });
      }
    }
  }
);
Then(
  'totals match the details or the report identifies truncation and links to the full results',
  ({ acme }) => {
    for (const { run, command } of acme.reports) {
      const { findings, total, truncated, fullReport } = JSON.parse(run.stdout);
      if (truncated) {
        expect(total, command).toBeGreaterThan(findings.length);
        expect(fullReport, command).toMatch(/^(?:https?:\/\/|file:|\.?\.?\/)/);
      } else expect(total, command).toBe(findings.length);
    }
  }
);
