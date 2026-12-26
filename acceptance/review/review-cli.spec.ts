import {
  test as base,
  expect,
  success,
  orders,
  changes,
  propose,
  api,
  record,
  root,
  payments,
  quiet,
  type Checkout,
} from './acme.js';
import { Feature } from '../mapper/mapper.js';
import { fixture, order, pending, proposal, versions } from '../support/review.js';
import { stringify } from 'yaml';
import { Registry } from '../registry/verdaccio.js';
import { seed } from '../registry/packages.js';

const groups = ['project', 'contract', 'changeset', 'pre', 'package', 'release', 'registry'];

const filter = ['--contract', 'order-schema', '--format', 'json'];

const invocations: Record<string, string[]> = {
  init: ['--initial-version', '1.8.2', '--versioning', 'independent', '-y'],
  status: [],
  lint: filter,
  diff: [...filter, '--severity', 'breaking', '--verbose'],
  breaking: [...filter, '--fail-on', 'breaking'],
  changeset: [],
  version: ['--json', '--no-sync-version'],
};

const removed = {
  changes: [
    {
      path: '/properties/customer_email',
      severity: 'breaking',
      category: 'property-removed',
      message: 'Property removed at /properties/customer_email',
      oldValue: { type: 'string', format: 'email', description: 'Customer email address' },
    },
  ],
  summary: { breaking: 1, nonBreaking: 0, patch: 0, unknown: 0 },
  suggestedBump: 'major',
};

// Same envelope as project status. Exit 1 for a completed failed policy and 2
// for an operational failure are provisional until the grouped CLI is specified.
const json = ['--format', 'json'];

const name = '@acme/payments-api';

const document = root(payments) + 'openapi.yaml';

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

Feature(base, 'acceptance/features/review-cli.feature', ({ test, Scenario, Examples }) => {
  test(
    ...Scenario('Help distinguishes local packages, approvals and registry access'),
    async ({ Given, When, Then, And, acme }) => {
      await Given('the native CLI is available without Node or npm', () => {
        acme.isolate();
        acme.monitor();
      });
      await When('I read the command help and the help for each group', () => {
        acme.runs = [acme.run(['--help']), ...groups.map((group) => acme.run([group, '--help']))];
      });
      await Then('the usage shows "contractual <group> <action> [target] [options]"', () => {
        const usage = 'contractual <group> <action> [target] [options]';
        return expect(success(acme.runs[0])).toContain(usage);
      });
      await And('the groups advertise these actions', (table) => {
        for (const { group, actions } of table.hashes()) {
          expect(success(acme.runs[0])).toMatch(new RegExp('^\\s*' + group + '\\b', 'm'));
          const text = success(acme.runs[groups.indexOf(group) + 1]);
          for (const action of actions.split(', '))
            expect(text).toMatch(new RegExp('^\\s*' + action + '\\b', 'm'));
        }
        acme.expectOffline(8);
      });
    }
  );

  for (const example of Examples('Existing automation can still call <legacy>')) {
    test(...example, async ({ Given, When, Then, And, row, acme }) => {
      await Given(
        `the reviewed legacy invocation for "${row.legacy}" with its supported flags and inputs`,
        () => {
          const legacy = row.legacy;

          acme.selector = legacy;
          if (legacy === 'init')
            fixture(acme.dir, 'json-schema/order-base.json', 'order.schema.json');
          else {
            order(acme.dir, 'field-removed');
            if (legacy === 'version' || legacy === 'status')
              propose(acme.dir, 'removed.md', { 'order-schema': 'major' }, 'Remove customer email');
          }
          acme.commit('Legacy Order input');
          acme.share();
          acme.remember();
        }
      );
      await When('I invoke that spelling on the candidate', () => {
        acme.run([acme.selector, ...invocations[acme.selector]]);
      });
      await Then(`it performs the same operation as "${row.current}"`, () => {
        const current = row.current;

        const { stdout } = acme.result;
        switch (current) {
          case 'project init': {
            const contracts = acme.data('contractual.yaml').contracts;
            expect(contracts).toMatchObject([
              { type: 'json-schema', path: expect.stringContaining('order.schema.json') },
            ]);
            expect(versions(acme.dir)[contracts[0].name].version).toBe('1.8.2');
            break;
          }
          case 'project status':
            expect(stdout).toContain('order-schema');
            expect(stdout).toContain('1.0.0');
            expect(stdout).toContain('removed.md');
            break;
          case 'contract lint':
            expect(JSON.parse(stdout)).toMatchObject({
              results: [
                {
                  contract: 'order-schema',
                  errors: [],
                  warnings: [{ rule: 'enum-with-type' }, { rule: 'unknown-format' }],
                },
              ],
              errors: 0,
              warnings: 2,
            });
            break;
          case 'contract diff':
            expect(JSON.parse(stdout)).toEqual({ contracts: { 'order-schema': removed } });
            break;
          case 'contract breaking':
            expect(JSON.parse(stdout)).toEqual({
              hasBreaking: true,
              results: [{ contract: 'order-schema', ...removed }],
            });
            break;
          case 'changeset add':
            expect(pending(acme.dir)).toHaveLength(1);
            expect(proposal(acme.dir)).toMatch(/"order-schema":\s*major/);
            expect(proposal(acme.dir)).toContain('customer_email');
            break;
          case 'changeset apply':
            expect(versions(acme.dir)['order-schema'].version).toBe('2.0.0');
            expect(pending(acme.dir)).toEqual([]);
            expect(acme.read('schemas/order.json')).toBe(acme.before.files['schemas/order.json']);
            break;
          default:
            throw new Error('Unknown legacy operation ' + current);
        }
      });
      await And('its exit behavior and machine output retain the legacy contract', () => {
        expect(acme.result.status, acme.result.stderr).toBe(acme.selector === 'breaking' ? 1 : 0);
        if (['status', 'diff', 'lint', 'breaking'].includes(acme.selector))
          expect(acme.state()).toEqual(acme.before);
        if (acme.selector === 'version')
          expect(JSON.parse(acme.result.stdout)).toEqual({
            bumps: [{ contract: 'order-schema', old: '1.0.0', new: '2.0.0', type: 'major' }],
            changesets: 1,
          });
      });
      await And(
        'where --json was supported, stdout remains valid legacy JSON without a deprecation message',
        () => {
          if (invocations[acme.selector].includes('--json'))
            expect(JSON.parse(acme.result.stdout)).toHaveProperty('bumps');
          expect(acme.result.stdout).not.toMatch(/deprecat/i);
        }
      );
    });
  }

  test(
    ...Scenario('A legacy dry run remains a preview'),
    async ({ Given, When, Then, And, acme }) => {
      await Given('Orders has a pending patch and a previously approved version of 1.8.2', () => {
        acme.config({ [orders]: { documentation: { 'guide.md': 'docs/usage.md' } } });
        acme.contract(orders, '1.8.2', true);
        acme.write('.npmrc', '@acme:registry=https://a.example.invalid/\n');
        acme.write('.contractual/contracts/orders-api/guide.md', 'Old guide\n');
        acme.commit('Set up');
        acme.approve([orders]);
        acme.write('.contractual/contracts/orders-api/guide.md', 'Corrected guide\n');
        propose(acme.dir, 'patch.md', { [orders]: 'patch' }, 'Correct guide');
        acme.remember();
      });
      await When('I use the existing version dry-run invocation', () => {
        acme.run(['version', '--json', '--dry-run']);
      });
      await Then('the preview shows Orders 1.8.3 without changing files or Git refs', () => {
        expect(JSON.parse(success(acme.result))).toEqual({
          dryRun: true,
          changesets: 1,
          bumps: [{ contract: orders, current: '1.8.2', next: '1.8.3', type: 'patch' }],
        });
        acme.expectUnchanged();
      });
      await And('the patch is still pending and nothing was published', () => {
        expect(acme.read(changes + 'patch.md')).toEqual(acme.before.files[changes + 'patch.md']);
        acme.expectOffline(1);
      });
    }
  );

  for (const example of Examples(
    'Automation can read each supported <operation> report even on failure'
  )) {
    test(...example, async ({ Given, When, Then, And, row, acme }) => {
      await Given(
        `a known success and a known failure for each supported JSON command in ${row.operation}`,
        async () => {
          const journey = row.operation.split(' ')[0];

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
      await When('I request the reports using --format json for new commands', async () => {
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
      await Then(
        "each command's entire stdout parses as one versioned JSON document for that operation",
        () => {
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
      await And(
        'its result and process exit agree with the expected success, policy failure or operational error',
        () => {
          for (const { command, expected, run } of acme.reports) {
            expect(run.status, command + ' ' + run.stderr).toBe(expected);
            expect(JSON.parse(run.stdout).success, command).toBe(expected === 0);
          }
        }
      );
      await And('progress and diagnostics go only to stderr without prompts or spinners', () => {
        for (const { command, run, expected } of acme.reports) {
          expect(run.stdout + '\n' + run.stderr, command).not.toMatch(quiet);
          if (expected) expect(run.stderr.trim(), command).not.toBe('');
        }
      });
      await And(
        'each finding includes its native code, severity, location and an actionable explanation',
        () => {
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
      await And(
        'totals match the details or the report identifies truncation and links to the full results',
        () => {
          for (const { run, command } of acme.reports) {
            const { findings, total, truncated, fullReport } = JSON.parse(run.stdout);
            if (truncated) {
              expect(total, command).toBeGreaterThan(findings.length);
              expect(fullReport, command).toMatch(/^(?:https?:\/\/|file:|\.?\.?\/)/);
            } else expect(total, command).toBe(findings.length);
          }
        }
      );
    });
  }
});
