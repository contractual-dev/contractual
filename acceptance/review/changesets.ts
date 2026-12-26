import { existsSync } from 'node:fs';
import { join } from 'node:path';
import { parse, stringify } from 'yaml';
import { writeFile } from '../support/helpers.js';
import { pending } from '../support/review.js';
import {
  Given,
  When,
  Then,
  expect,
  success,
  member,
  identity,
  api,
  record,
  changes,
  root,
  payments,
  orders,
  inventory,
  registryA,
  propose,
  quiet,
  type Checkout,
} from './acme.js';

const document = root(payments) + 'openapi.yaml';
const guide = root(payments) + 'guide.md';
const add = (name: string, bump: string, message: string) => [
  'changeset',
  'add',
  '--contract',
  name,
  '--bump',
  bump,
  '--message',
  message,
];
const plan = ['changeset', 'plan', '--format', 'json'];
const apply = ['changeset', 'apply', '-y'];
const requests = [
  { name: payments, bump: 'major', message: 'Remove legacy payments', version: '3.0.0' },
  { name: orders, bump: 'patch', message: 'Correct Orders guide', version: '1.8.3' },
];

Given('Payments is at 2.4.0, Orders is at 1.8.2 and Inventory is unchanged', ({ acme }) => {
  acme.pair(true);
  acme.contract(inventory, '1.0.0');
  const documentation = { 'guide.md': 'docs/usage.md' };
  acme.config({
    [payments]: { documentation, syncVersion: true },
    [orders]: { documentation, syncVersion: false },
  });
  acme.write('.npmrc', '@acme:registry=' + registryA + '\n');
  for (const name of [orders, payments]) {
    acme.write(root(name) + 'guide.md', '# Guide\n');
    acme.write(root(name) + 'CHANGELOG.md', '# Changelog\n');
  }
  acme.commit('Initialize producer');
  acme.r1 = acme.approve([payments, orders, inventory]);
});
Given(
  'the current approval and all repository files have been recorded independently',
  ({ acme }) => acme.remember()
);
Given('a Payments route was removed and only the distributed Orders guide changed', ({ acme }) => {
  acme.write(document, stringify(api(payments, '2.4.0', false)));
  acme.write(root(orders) + 'guide.md', '# Corrected guide\n');
});
Given('both have npm manifests and only Payments synchronizes its OpenAPI version', ({ acme }) => {
  for (const { name } of requests) {
    expect(acme.data(root(name) + 'package.json').name).toBe('@acme/' + name);
    expect(acme.data('contractual.yaml').contracts[name].syncVersion).toBe(name === payments);
  }
  acme.remember();
});
When(
  'I use "contractual changeset add" to request a major for Payments and a patch for Orders',
  ({ acme }) => {
    for (const { name, bump, message } of requests)
      acme.runs.push(acme.run(add(name, bump, message)));
  }
);
Then(
  /^both requests and their reasons are recorded in \.contractual\/changesets\/$/,
  ({ acme }) => {
    acme.runs.forEach(success);
    const entries = pending(acme.dir).map((file) => acme.read(changes + file).split(/^---\s*$/m));
    for (const { name, bump, message } of requests) {
      expect(
        entries.filter(
          ([, metadata, body]) => parse(metadata)[name] === bump && body.includes(message)
        )
      ).toHaveLength(1);
    }
  }
);
Then('the approved history and versions are unchanged', ({ acme }) => {
  const now = acme.state();
  for (const path of Object.keys(now.files)) if (path.startsWith(changes)) delete now.files[path];
  expect(now).toEqual(acme.before);
});
When('I run "contractual changeset plan" twice without registry access', ({ acme }) => {
  acme.remember();
  acme.runs = [acme.run(plan)];
  expect(acme.state()).toEqual(acme.before);
  acme.runs.push(acme.run(plan));
});
Then('both previews show Payments 3.0.0 and Orders 1.8.3', ({ acme }) => {
  for (const run of acme.runs) {
    const contracts = JSON.parse(success(run)).contracts;
    expect(contracts).toHaveLength(2);
    for (const { name, version } of requests)
      expect(contracts).toContainEqual(expect.objectContaining({ name, version }));
  }
});
Then('neither preview changes any file or Git ref', ({ acme }) => {
  expect(acme.state()).toEqual(acme.before);
  acme.expectOffline(4);
});
When('I run "contractual changeset apply"', ({ acme }) => {
  acme.remember();
  acme.run(apply);
});
Then('each affected version.json and npm manifest matches its own proposed version', ({ acme }) => {
  success(acme.result);
  for (const { name, version } of requests) {
    expect(acme.data(root(name) + 'version.json')).toEqual({ version });
    expect(acme.data(root(name) + 'package.json')).toMatchObject({
      version,
      name: '@acme/' + name,
    });
  }
});
Then(
  "Payments' OpenAPI version becomes 3.0.0 while the Orders document stays unchanged",
  ({ acme }) => {
    expect(acme.data(document)).toEqual(api(payments, '3.0.0', false));
    const path = root(orders) + 'openapi.yaml';
    expect(acme.read(path)).toBe(acme.before.files[path]);
  }
);
Then(
  'each affected changelog records its own change and the applied changesets are consumed',
  ({ acme }) => {
    expect(pending(acme.dir)).toEqual([]);
    for (const { name, message, version } of requests) {
      const log = acme.read(root(name) + 'CHANGELOG.md');
      expect(log).toContain(version);
      expect(log).toContain(message);
      expect(log).not.toContain(requests.find((r) => r.name !== name)!.message);
    }
  }
);
Then('Inventory is unchanged', ({ acme }) => {
  const selected = (files: Record<string, string>) =>
    Object.entries(files)
      .filter(([path]) => path.startsWith(root(inventory)))
      .sort();
  expect(selected(acme.state().files)).toEqual(selected(acme.before.files));
});
Then(
  /^one proposal replaces \.contractual\/release\.json with both members and their versions$/,
  ({ acme }) => {
    expect(acme.read(record)).not.toBe(acme.before.files[record]);
    const { contracts } = acme.data(record);
    expect(contracts).toHaveLength(2);
    for (const { name, version } of requests)
      expect(contracts).toContainEqual(expect.objectContaining({ name, version }));
  }
);
Then(
  'it records the consumed changesets, producer, reviewed paths, digests, package names and destinations',
  ({ acme }) => {
    const proposal = acme.data(record);
    expect(proposal.producer).toEqual(acme.remote);
    const control = join(acme.base, 'reviewed');
    for (const { name, message, version } of requests) {
      // Rebuild the reviewed payload from the pre-apply snapshot. A change to a
      // guide or reference must fail even if apply hashes its own changed bytes.
      const folder = root(name);
      for (const [path, bytes] of Object.entries(acme.before.files)) {
        if (!path.startsWith(folder)) continue;
        if (path === folder + 'version.json' || path === folder + 'package.json') {
          writeFile(control, path, JSON.stringify({ ...JSON.parse(bytes), version }));
        } else if (path === document) {
          const expected = parse(bytes);
          expected.info.version = version;
          writeFile(control, path, stringify(expected));
        } else writeFile(control, path, bytes);
      }
      const reviewed = member(control, name, registryA);
      expect(member(acme.dir, name, registryA)).toEqual(reviewed);
      const paths = Object.keys(acme.before.files).filter(
        (path) => path.startsWith(changes) && acme.before.files[path].includes(message)
      );
      expect(paths).toHaveLength(1);
      expect(proposal.contracts).toContainEqual(
        expect.objectContaining({ ...reviewed, changesets: paths })
      );
    }
  }
);
Then('it carries the three review words without claiming a future approval commit', ({ acme }) => {
  expect(acme.data(record).words).toMatch(/^[a-z]+-[a-z]+-[a-z]+$/);
  expect(acme.read(record)).not.toMatch(/"(?:approvalSha|releaseId|approvalCommit)"\s*:/i);
});
Then('no credentials or live delivery results appear in the proposal', ({ acme }) => {
  expect(acme.read(record)).not.toMatch(
    /authToken|password|credentials|https?:\/\/[^/\s]+@|publishStatus|published|delivery|attempt/i
  );
});
Then('application creates no approval, release tag or registry write', ({ acme }) => {
  expect(acme.refs()).toEqual(acme.before.refs);
  acme.expectOffline(5);
});

Given(/^main has removed GET \/legacy-payments with a major changeset for Payments$/, ({ acme }) => {
  acme.write(document, stringify(api(payments, '2.4.0', false)));
  propose(acme.dir, 'remove.md', { [payments]: 'major' }, 'Remove legacy payments');
  acme.commit('Remove legacy payments');
  acme.share();
});
Given('I start a version proposal branch from main', ({ acme }) => {
  acme.git('switch', '-qc', 'version-payments');
});
When('I commit the Payments 3.0.0 proposal on that branch', ({ acme }) => {
  success(acme.result);
  expect(acme.refs()).toEqual(acme.before.refs);
  expect(acme.data(record).contracts).toMatchObject([{ name: payments, version: '3.0.0' }]);
  expect(acme.data(root(payments) + 'version.json')).toEqual({ version: '3.0.0' });
  expect(acme.data(document).paths).not.toHaveProperty('/legacy-payments');
  expect(pending(acme.dir)).toEqual([]);
  acme.commit('Propose Payments 3.0.0');
  acme.share('version-payments');
  acme.remember();
});
Then('the comparison still uses the approval for Payments 2.4.0', ({ acme }) => {
  expect(JSON.parse(success(acme.result))).toMatchObject({
    command: 'contract diff',
    success: true,
    baseSha: acme.r1.sha,
  });
  expect(acme.state()).toEqual(acme.before);
});
When('I land the unchanged proposal on main', ({ acme }) => {
  expect(acme.state()).toEqual(acme.before);
  const tree = acme.git('rev-parse', 'HEAD^{tree}');
  acme.git('switch', '-q', 'main');
  acme.git('merge', '--quiet', '--squash', 'version-payments');
  acme.r2 = identity(acme.commit('Approve Payments 3.0.0'), acme.data(record).words);
  acme.share();
  expect(acme.git('rev-parse', 'origin/main^{tree}')).toBe(tree);
  expect(acme.r2.sha).not.toBe(acme.git('rev-parse', 'version-payments'));
  acme.remember();
});
Then(
  'the comparison uses the new approval for Payments 3.0.0 and reports no changes',
  ({ acme }) => {
    const report = JSON.parse(success(acme.result));
    expect(report).toMatchObject({ command: 'contract diff', success: true, baseSha: acme.r2.sha });
    expect(report.findings).toEqual([]);
    acme.expectNoFetch();
    expect(acme.state()).toEqual(acme.before);
    acme.expectOffline(4);
  }
);

Given('no local contract is named refunds-api', ({ acme }) =>
  expect(existsSync(join(acme.dir, root('refunds-api')))).toBe(false)
);
When('I request a changeset for refunds-api', ({ acme }) => {
  acme.run(add('refunds-api', 'patch', 'Fix refunds'));
});
Then(
  'the CLI identifies the unknown contract and fails without editing any file or ref',
  ({ acme }) => {
    expect(acme.result.status).not.toBe(0);
    expect(acme.result.stderr).toContain('refunds-api');
    expect(acme.result.stderr).toMatch(/unknown|not found|no such|missing/i);
    acme.expectUnchanged();
  }
);

function patch(acme: Checkout) {
  acme.write(guide, '# Guide correction\n');
  propose(acme.dir, 'correction.md', { [payments]: 'patch' }, 'Correct Payments guide');
}
Given('Payments has a new endpoint and a minor request', ({ acme }) => {
  const api = acme.data(document);
  api.paths['/refunds'] = { get: { responses: { '200': { description: 'Refunds' } } } };
  acme.write(document, stringify(api));
  propose(acme.dir, 'endpoint.md', { [payments]: 'minor' }, 'Add refunds endpoint');
});
When('I save its version preview', ({ acme }) => {
  const preview = success(acme.run(plan));
  expect(JSON.parse(preview).contracts).toMatchObject([{ name: payments, version: '2.5.0' }]);
  acme.write('preview.json', preview);
});
When('I revert that endpoint and withdraw the minor request', ({ acme }) => {
  acme.write(document, acme.before.files[document]);
  acme.remove(changes + 'endpoint.md');
});
When('I retain only a packaged documentation fix with a patch request', ({ acme }) => patch(acme));
When('I apply the current changesets', ({ acme }) => {
  acme.run(apply);
});
Then('the recorded Payments version and proposal use 2.4.1', ({ acme }) => {
  success(acme.result);
  expect(acme.data(root(payments) + 'version.json')).toEqual({ version: '2.4.1' });
  expect(acme.data(record).contracts).toMatchObject([{ name: payments, version: '2.4.1' }]);
});
Then('the changelog includes the fix and omits the withdrawn endpoint', ({ acme }) => {
  const log = acme.read(root(payments) + 'CHANGELOG.md');
  expect(log).toContain('Correct Payments guide');
  expect(log).not.toMatch(/refunds|endpoint/i);
});

Given('the distributed Orders guide has a patch request', ({ acme }) => {
  acme.write(root(orders) + 'guide.md', '# Corrected guide\n');
  propose(acme.dir, 'orders.md', { [orders]: 'patch' }, 'Correct Orders guide');
});
When('I save the valid preview for Payments 2.5.0 and Orders 1.8.3', ({ acme }) => {
  const preview = success(acme.run(plan));
  const { contracts } = JSON.parse(preview);
  expect(contracts).toHaveLength(2);
  expect(contracts).toContainEqual(expect.objectContaining({ name: payments, version: '2.5.0' }));
  expect(contracts).toContainEqual(expect.objectContaining({ name: orders, version: '1.8.3' }));
  acme.expectUnchanged();
  acme.write('preview.json', preview);
});
When(/^I remove GET \/legacy-payments without changing either request$/, ({ acme }) => {
  const spec = acme.data(document);
  expect(spec.paths['/legacy-payments'].get).toBeDefined();
  delete spec.paths['/legacy-payments'];
  acme.write(document, stringify(spec));
  expect(pending(acme.dir).sort()).toEqual(['endpoint.md', 'orders.md']);
});

Given('Payments has lost a route and has only a minor request', ({ acme }) => {
  acme.write(document, stringify(api(payments, '2.4.0', false)));
  propose(acme.dir, 'withdraw.md', { [payments]: 'minor' }, 'Remove legacy payments');
});
When('I run "contractual changeset plan --format json"', ({ acme }) => {
  acme.run(plan);
});
Then('the command fails and stderr explains why Payments requires a major bump', ({ acme }) => {
  expect(acme.result.status).not.toBe(0);
  expect(acme.result.stderr).toContain(payments);
  expect(acme.result.stderr).toMatch(/major/i);
  expect(acme.result.stderr).toMatch(/breaking|remov/i);
});
Then(
  'the whole stdout parses as one versioned plan reporting insufficient coverage',
  ({ acme }) => {
    expect(JSON.parse(acme.result.stdout)).toMatchObject({
      reportVersion: expect.stringMatching(/^v?\d+(?:\.\d+)*$/),
      command: 'changeset plan',
      success: false,
      contracts: [
        { name: payments, requiredBump: 'major', requestedBump: 'minor', covered: false },
      ],
    });
  }
);
Then('there is no prompt, spinner or repository change', ({ acme }) => {
  expect(acme.result.stdout + acme.result.stderr).not.toMatch(quiet);
  acme.expectUnchanged();
});
Given('Payments has a valid request but its npm manifest says 2.3.0', ({ acme }) => {
  patch(acme);
  acme.manifest(payments, '2.3.0');
});
Then('the command fails and explains how to repair the version mismatch', ({ acme }) => {
  expect(acme.result.status).not.toBe(0);
  expect(acme.result.stderr).toContain('contract sync');
  expect(acme.result.stderr).toContain(payments);
  expect(acme.result.stderr).toMatch(/version|2\.3\.0/);
});
Then(
  'all pending entries, versions, manifests, changelogs, approvals and the proposal are unchanged',
  ({ acme }) => {
    acme.expectUnchanged();
    expect(acme.state()).toEqual(acme.before);
  }
);
Given(
  /^Payments OpenAPI info\.version is 1\.0\.0 with synchronization (enabled|disabled)$/,
  ({ acme }, setting) => {
    const config = acme.data('contractual.yaml');
    config.contracts[payments].syncVersion = setting === 'enabled';
    acme.write('contractual.yaml', stringify(config));
    const openapi = acme.data(document);
    openapi.info.version = '1.0.0';
    acme.write(document, stringify(openapi));
    acme.commit('Existing document declares its own version');
    acme.approve([payments, orders, inventory], 'quiet-summer-day');
  }
);
Given('Payments has a documentation patch and npm version 2.4.0', ({ acme }) => {
  patch(acme);
  expect(acme.data(root(payments) + 'version.json').version).toBe('2.4.0');
  expect(acme.data(root(payments) + 'package.json').version).toBe('2.4.0');
  expect(acme.data(document).info.version).toBe('1.0.0');
});
Then(
  'the command exits with a nonzero status, reports the OpenAPI mismatch and makes no edits',
  ({ acme }) => {
    expect(acme.result.status).toBeGreaterThan(0);
    expect(acme.result.stderr).toMatch(/openapi|info\.version/i);
    expect(acme.result.stderr).toContain(payments);
    expect(acme.result.stderr).toMatch(/mismatch|sync|disagree/i);
    acme.expectUnchanged();
    expect(acme.state()).toEqual(acme.before);
  }
);
Then(
  'the command succeeds and updates both Payments version.json and the npm package.json to 2.4.1',
  ({ acme }) => {
    success(acme.result);
    expect(acme.data(root(payments) + 'version.json')).toEqual({ version: '2.4.1' });
    expect(acme.data(root(payments) + 'package.json')).toEqual({
      name: '@acme/payments-api',
      version: '2.4.1',
    });
    expect(pending(acme.dir)).toEqual([]);
  }
);
Then('the Payments OpenAPI document remains byte-for-byte unchanged', ({ acme }) =>
  expect(acme.read(document)).toBe(acme.before.files[document])
);
