import type { DataTable } from 'playwright-bdd';
import { fixture, order, pending, proposal, versions } from '../support/review.js';
import { Given, When, Then, expect, success, orders, changes, propose } from './acme.js';

const groups = ['project', 'contract', 'changeset', 'pre', 'package', 'release', 'registry'];
Given('the native CLI is available without Node or npm', ({ acme }) => {
  acme.isolate();
  acme.monitor();
});
When('I read the command help and the help for each group', ({ acme }) => {
  acme.runs = [acme.run(['--help']), ...groups.map((group) => acme.run([group, '--help']))];
});
Then('the usage shows {string}', ({ acme }, usage) =>
  expect(success(acme.runs[0])).toContain(usage)
);
Then('the groups advertise these actions', ({ acme }, table: DataTable) => {
  for (const { group, actions } of table.hashes()) {
    expect(success(acme.runs[0])).toMatch(new RegExp('^\\s*' + group + '\\b', 'm'));
    const text = success(acme.runs[groups.indexOf(group) + 1]);
    for (const action of actions.split(', '))
      expect(text).toMatch(new RegExp('^\\s*' + action + '\\b', 'm'));
  }
  acme.expectOffline(8);
});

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
Given(
  'the reviewed legacy invocation for {string} with its supported flags and inputs',
  ({ acme }, legacy: string) => {
    acme.selector = legacy;
    if (legacy === 'init') fixture(acme.dir, 'json-schema/order-base.json', 'order.schema.json');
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
When('I invoke that spelling on the candidate', ({ acme }) => {
  acme.run([acme.selector, ...invocations[acme.selector]]);
});
Then('it performs the same operation as {string}', ({ acme }, current) => {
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
Then('its exit behavior and machine output retain the legacy contract', ({ acme }) => {
  expect(acme.result.status, acme.result.stderr).toBe(acme.selector === 'breaking' ? 1 : 0);
  if (['status', 'diff', 'lint', 'breaking'].includes(acme.selector))
    expect(acme.state()).toEqual(acme.before);
  if (acme.selector === 'version')
    expect(JSON.parse(acme.result.stdout)).toEqual({
      bumps: [{ contract: 'order-schema', old: '1.0.0', new: '2.0.0', type: 'major' }],
      changesets: 1,
    });
});
Then(
  'where --json was supported, stdout remains valid legacy JSON without a deprecation message',
  ({ acme }) => {
    if (invocations[acme.selector].includes('--json'))
      expect(JSON.parse(acme.result.stdout)).toHaveProperty('bumps');
    expect(acme.result.stdout).not.toMatch(/deprecat/i);
  }
);

Given('Orders has a pending patch and a previously approved version of 1.8.2', ({ acme }) => {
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
When('I use the existing version dry-run invocation', ({ acme }) => {
  acme.run(['version', '--json', '--dry-run']);
});
Then('the preview shows Orders 1.8.3 without changing files or Git refs', ({ acme }) => {
  expect(JSON.parse(success(acme.result))).toEqual({
    dryRun: true,
    changesets: 1,
    bumps: [{ contract: orders, current: '1.8.2', next: '1.8.3', type: 'patch' }],
  });
  acme.expectUnchanged();
});
Then('the patch is still pending and nothing was published', ({ acme }) => {
  expect(acme.read(changes + 'patch.md')).toEqual(acme.before.files[changes + 'patch.md']);
  acme.expectOffline(1);
});
