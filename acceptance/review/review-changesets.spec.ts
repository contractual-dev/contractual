import {
  test as base,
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
import { Feature } from '../mapper/mapper.js';
import { setupApprovedContracts, applyChangesets } from './changeset-setup.js';
import { existsSync } from 'node:fs';
import { join } from 'node:path';
import { parse, stringify } from 'yaml';
import { writeFile } from '../support/helpers.js';
import { pending } from '../support/review.js';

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

function patch(acme: Checkout) {
  acme.write(guide, '# Guide correction\n');
  propose(acme.dir, 'correction.md', { [payments]: 'patch' }, 'Correct Payments guide');
}

function requestEndpoint(acme: Checkout) {
  const api = acme.data(document);
  api.paths['/refunds'] = { get: { responses: { '200': { description: 'Refunds' } } } };
  acme.write(document, stringify(api));
  propose(acme.dir, 'endpoint.md', { [payments]: 'minor' }, 'Add refunds endpoint');
}

function expectMajorRequired(acme: Checkout) {
  expect(acme.result.status).not.toBe(0);
  expect(acme.result.stderr).toContain(payments);
  expect(acme.result.stderr).toMatch(/major/i);
  expect(acme.result.stderr).toMatch(/breaking|remov/i);
}

function expectUnchangedProposal(acme: Checkout) {
  acme.expectUnchanged();
  expect(acme.state()).toEqual(acme.before);
}

function expectRemovedRoute(acme: Checkout) {
  expect(JSON.parse(acme.result.stdout).findings).toContainEqual(
    expect.objectContaining({
      severity: 'breaking',
      code: expect.stringMatching(/remov|delet/i),
      location: expect.stringContaining('legacy-payments'),
    })
  );
}

Feature(base, 'acceptance/features/review-changesets.feature', ({ test, Background, Rule, Scenario }) => {
  Background(async ({ Given, And, acme }) => {
    await Given('Payments is at 2.4.0, Orders is at 1.8.2 and Inventory is unchanged', () =>
      setupApprovedContracts(acme)
    );
    await And(
      'the current approval and all repository files have been recorded independently',
      () => acme.remember()
    );
  });

  Rule('Only a known contract can receive a changeset', () => {
    test(
      ...Scenario('Reject an unknown target before recording intent'),
      async ({ Given, When, Then, acme }) => {
        await Given('no local contract is named refunds-api', () =>
          expect(existsSync(join(acme.dir, root('refunds-api')))).toBe(false)
        );
        await When('I request a changeset for refunds-api', () => {
          acme.run(add('refunds-api', 'patch', 'Fix refunds'));
        });
        await Then(
          'the CLI identifies the unknown contract and fails without editing any file or ref',
          () => {
            expect(acme.result.status).not.toBe(0);
            expect(acme.result.stderr).toContain('refunds-api');
            expect(acme.result.stderr).toMatch(/unknown|not found|no such|missing/i);
            acme.expectUnchanged();
          }
        );
      }
    );
  });

  Rule('A proposal becomes the baseline only after approval on main', () => {
    test(
      ...Scenario('Prepare a breaking change and a documentation fix together'),
      async ({ Given, And, When, Then, But, Star, acme }) => {
        await Given(
          'a Payments route was removed and only the distributed Orders guide changed',
          () => {
            acme.write(document, stringify(api(payments, '2.4.0', false)));
            acme.write(root(orders) + 'guide.md', '# Corrected guide\n');
          }
        );
        await And(
          'both have npm manifests and only Payments synchronizes its OpenAPI version',
          () => {
            for (const { name } of requests) {
              expect(acme.data(root(name) + 'package.json').name).toBe('@acme/' + name);
              expect(acme.data('contractual.yaml').contracts[name].syncVersion).toBe(
                name === payments
              );
            }
            acme.remember();
          }
        );
        await When(
          'I use "contractual changeset add" to request a major for Payments and a patch for Orders',
          () => {
            for (const { name, bump, message } of requests)
              acme.runs.push(acme.run(add(name, bump, message)));
          }
        );
        await Then('both requests and their reasons are recorded in .contractual/changesets/', () => {
          acme.runs.forEach(success);
          const entries = pending(acme.dir).map((file) =>
            acme.read(changes + file).split(/^---\s*$/m)
          );
          for (const { name, bump, message } of requests) {
            expect(
              entries.filter(
                ([, metadata, body]) => parse(metadata)[name] === bump && body.includes(message)
              )
            ).toHaveLength(1);
          }
        });
        await And('the approved history and versions are unchanged', () => {
          const now = acme.state();
          for (const path of Object.keys(now.files))
            if (path.startsWith(changes)) delete now.files[path];
          expect(now).toEqual(acme.before);
        });
        await When('I run "contractual changeset plan" twice without registry access', () => {
          acme.remember();
          acme.runs = [acme.run(plan)];
          expect(acme.state()).toEqual(acme.before);
          acme.runs.push(acme.run(plan));
        });
        await Then('both previews show Payments 3.0.0 and Orders 1.8.3', () => {
          for (const run of acme.runs) {
            const contracts = JSON.parse(success(run)).contracts;
            expect(contracts).toHaveLength(2);
            for (const { name, version } of requests)
              expect(contracts).toContainEqual(expect.objectContaining({ name, version }));
          }
        });
        await And('neither preview changes any file or Git ref', () => {
          expect(acme.state()).toEqual(acme.before);
          acme.expectOffline(4);
        });
        await When('I run "contractual changeset apply"', () => applyChangesets(acme));
        await Then(
          'each affected version.json and npm manifest matches its own proposed version',
          () => {
            success(acme.result);
            for (const { name, version } of requests) {
              expect(acme.data(root(name) + 'version.json')).toEqual({ version });
              expect(acme.data(root(name) + 'package.json')).toMatchObject({
                version,
                name: '@acme/' + name,
              });
            }
          }
        );
        await And(
          "Payments' OpenAPI version becomes 3.0.0 while the Orders document stays unchanged",
          () => {
            expect(acme.data(document)).toEqual(api(payments, '3.0.0', false));
            const path = root(orders) + 'openapi.yaml';
            expect(acme.read(path)).toBe(acme.before.files[path]);
          }
        );
        await And(
          'each affected changelog records its own change and the applied changesets are consumed',
          () => {
            expect(pending(acme.dir)).toEqual([]);
            for (const { name, message, version } of requests) {
              const log = acme.read(root(name) + 'CHANGELOG.md');
              expect(log).toContain(version);
              expect(log).toContain(message);
              expect(log).not.toContain(requests.find((r) => r.name !== name)!.message);
            }
          }
        );
        await But('Inventory is unchanged', () => {
          const selected = (files: Record<string, string>) =>
            Object.entries(files)
              .filter(([path]) => path.startsWith(root(inventory)))
              .sort();
          expect(selected(acme.state().files)).toEqual(selected(acme.before.files));
        });
        await And(
          'one proposal replaces .contractual/release.json with both members and their versions',
          () => {
            expect(acme.read(record)).not.toBe(acme.before.files[record]);
            const { contracts } = acme.data(record);
            expect(contracts).toHaveLength(2);
            for (const { name, version } of requests)
              expect(contracts).toContainEqual(expect.objectContaining({ name, version }));
          }
        );
        await Star(
          'it records the consumed changesets, producer, reviewed paths, digests, package names and destinations',
          () => {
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
        await Star(
          'it carries the three review words without claiming a future approval commit',
          () => {
            expect(acme.data(record).words).toMatch(/^[a-z]+-[a-z]+-[a-z]+$/);
            expect(acme.read(record)).not.toMatch(/"(?:approvalSha|releaseId|approvalCommit)"\s*:/i);
          }
        );
        await Star('no credentials or live delivery results appear in the proposal', () => {
          expect(acme.read(record)).not.toMatch(
            /authToken|password|credentials|https?:\/\/[^/\s]+@|publishStatus|published|delivery|attempt/i
          );
        });
        await And('application creates no approval, release tag or registry write', () => {
          expect(acme.refs()).toEqual(acme.before.refs);
          acme.expectOffline(5);
        });
      }
    );

    test(
      ...Scenario('Approval on main advances the comparison baseline'),
      async ({ Given, And, When, Then, acme }) => {
        await Given(
          'main has removed GET /legacy-payments with a major changeset for Payments',
          () => {
            acme.write(document, stringify(api(payments, '2.4.0', false)));
            propose(acme.dir, 'remove.md', { [payments]: 'major' }, 'Remove legacy payments');
            acme.commit('Remove legacy payments');
            acme.share();
          }
        );
        await And('I start a version proposal branch from main', () => {
          acme.git('switch', '-qc', 'version-payments');
        });
        await When('I run "contractual changeset apply"', () => applyChangesets(acme));
        await And('I commit the Payments 3.0.0 proposal on that branch', () => {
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
        await And('I run "contractual contract diff" for Payments', () => {
          acme.run(['contract', 'diff', payments, '--format', 'json']);
        });
        await Then(
          'the report identifies the removed route as breaking without failing the gate',
          () => {
            success(acme.result);
            expectRemovedRoute(acme);
          }
        );
        await And('the comparison still uses the approval for Payments 2.4.0', () => {
          expect(JSON.parse(success(acme.result))).toMatchObject({
            command: 'contract diff',
            success: true,
            baseSha: acme.r1.sha,
          });
          expect(acme.state()).toEqual(acme.before);
        });
        await When('I run "contractual contract breaking" for Payments', () => {
          acme.run(['contract', 'breaking', payments, '--format', 'json']);
        });
        await Then('the command fails the compatibility policy for the removed route', () => {
          expect(acme.result.status).toBe(1);
          expectRemovedRoute(acme);
        });
        await When('I land the unchanged proposal on main', () => {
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
        await And('I run "contractual contract diff" for Payments', () => {
          acme.run(['contract', 'diff', payments, '--format', 'json']);
        });
        await Then(
          'the comparison uses the new approval for Payments 3.0.0 and reports no changes',
          () => {
            const report = JSON.parse(success(acme.result));
            expect(report).toMatchObject({
              command: 'contract diff',
              success: true,
              baseSha: acme.r2.sha,
            });
            expect(report.findings).toEqual([]);
            acme.expectNoFetch();
            expect(acme.state()).toEqual(acme.before);
            acme.expectOffline(4);
          }
        );
      }
    );
  });

  Rule('Apply checks the current files and requests again', () => {
    test(
      ...Scenario('An earlier preview cannot authorize an outdated bump'),
      async ({ Given, When, And, Then, acme }) => {
        await Given('Payments has a new endpoint and a minor request', () => requestEndpoint(acme));
        await When('I save its version preview', () => {
          const preview = success(acme.run(plan));
          expect(JSON.parse(preview).contracts).toMatchObject([{ name: payments, version: '2.5.0' }]);
          acme.write('preview.json', preview);
        });
        await And('I revert that endpoint and withdraw the minor request', () => {
          acme.write(document, acme.before.files[document]);
          acme.remove(changes + 'endpoint.md');
        });
        await And('I retain only a packaged documentation fix with a patch request', () =>
          patch(acme)
        );
        await And('I apply the current changesets', () => {
          acme.run(apply);
        });
        await Then('the recorded Payments version and proposal use 2.4.1', () => {
          success(acme.result);
          expect(acme.data(root(payments) + 'version.json')).toEqual({ version: '2.4.1' });
          expect(acme.data(record).contracts).toMatchObject([{ name: payments, version: '2.4.1' }]);
        });
        await And('the changelog includes the fix and omits the withdrawn endpoint', () => {
          const log = acme.read(root(payments) + 'CHANGELOG.md');
          expect(log).toContain('Correct Payments guide');
          expect(log).not.toMatch(/refunds|endpoint/i);
        });
      }
    );

    test(
      ...Scenario('A route removal after a valid preview blocks both version updates'),
      async ({ Given, And, When, Then, But, acme }) => {
        await Given('Payments has a new endpoint and a minor request', () => requestEndpoint(acme));
        await And('the distributed Orders guide has a patch request', () => {
          acme.write(root(orders) + 'guide.md', '# Corrected guide\n');
          propose(acme.dir, 'orders.md', { [orders]: 'patch' }, 'Correct Orders guide');
        });
        await When('I save the valid preview for Payments 2.5.0 and Orders 1.8.3', () => {
          const preview = success(acme.run(plan));
          const { contracts } = JSON.parse(preview);
          expect(contracts).toHaveLength(2);
          expect(contracts).toContainEqual(expect.objectContaining({ name: payments, version: '2.5.0' }));
          expect(contracts).toContainEqual(expect.objectContaining({ name: orders, version: '1.8.3' }));
          acme.expectUnchanged();
          acme.write('preview.json', preview);
        });
        await And('I remove GET /legacy-payments without changing either request', () => {
          const spec = acme.data(document);
          expect(spec.paths['/legacy-payments'].get).toBeDefined();
          delete spec.paths['/legacy-payments'];
          acme.write(document, stringify(spec));
          expect(pending(acme.dir).sort()).toEqual(['endpoint.md', 'orders.md']);
        });
        await And('I run "contractual changeset apply"', () => applyChangesets(acme));
        await Then('the command fails and stderr explains why Payments requires a major bump', () =>
          expectMajorRequired(acme)
        );
        await But(
          'all pending entries, versions, manifests, changelogs, approvals and the proposal are unchanged',
          () => expectUnchangedProposal(acme)
        );
      }
    );
  });

  Rule('Invalid intent or metadata leaves the workspace untouched', () => {
    test(
      ...Scenario('Explain insufficient intent without consuming it'),
      async ({ Given, When, Then, And, acme }) => {
        await Given('Payments has lost a route and has only a minor request', () => {
          acme.write(document, stringify(api(payments, '2.4.0', false)));
          propose(acme.dir, 'withdraw.md', { [payments]: 'minor' }, 'Remove legacy payments');
        });
        await When('I run "contractual changeset plan --format json"', () => {
          acme.run(plan);
        });
        await Then('the command fails and stderr explains why Payments requires a major bump', () =>
          expectMajorRequired(acme)
        );
        await And(
          'the whole stdout parses as one versioned plan reporting insufficient coverage',
          () => {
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
        await And('there is no prompt, spinner or repository change', () => {
          expect(acme.result.stdout + acme.result.stderr).not.toMatch(quiet);
          acme.expectUnchanged();
        });
      }
    );

    test(
      ...Scenario('A managed mismatch blocks application before any edits'),
      async ({ Given, When, Then, But, acme }) => {
        await Given('Payments has a valid request but its npm manifest says 2.3.0', () => {
          patch(acme);
          acme.manifest(payments, '2.3.0');
        });
        await When('I run "contractual changeset apply"', () => applyChangesets(acme));
        await Then('the command fails and explains how to repair the version mismatch', () => {
          expect(acme.result.status).not.toBe(0);
          expect(acme.result.stderr).toContain('contract sync');
          expect(acme.result.stderr).toContain(payments);
          expect(acme.result.stderr).toMatch(/version|2\.3\.0/);
        });
        await But(
          'all pending entries, versions, manifests, changelogs, approvals and the proposal are unchanged',
          () => expectUnchangedProposal(acme)
        );
      }
    );
  });
});
