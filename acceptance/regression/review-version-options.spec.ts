import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectNoChangesets,
  setupOrderWithoutChangesets,
  expectVersion,
} from './contract-checks.js';
import { listFiles, setupRepoWithConfig } from '../support/helpers.js';
import { fixture, order, propose, record, schema, versions } from '../support/review.js';

function queueOrderRelease(workspace: Workspace, file: string, increase: string) {
  order(workspace.dir);
  const notes: Record<string, string> = {
    feature: 'Added new feature',
    breaking: 'Breaking change',
    fix: 'Bug fix',
    feat: 'Feature',
  };
  propose(workspace.dir, file + '.md', { 'order-schema': increase }, '\n' + notes[file]);
}

Feature(base, 'acceptance/features/review-version-options.feature', ({ test, Rule, Scenario }) => {
  Rule('A dry run leaves the release for later', () => {
    test(
      ...Scenario('Review the proposed minor release in the terminal'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'order-schema matches its 1.0.0 snapshot and feature.md requests a minor release',
          () => queueOrderRelease(workspace, 'feature', 'minor')
        );
        await When('I run "contractual version --dry-run"', () =>
          workspace.run('contractual version --dry-run')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the report identifies itself as a preview of order-schema from 1.0.0', () => {
          expect(workspace.result.stdout).toMatch(/dry run|preview/i);
          expect(workspace.result.stdout).toContain('order-schema');
          expect(workspace.result.stdout).toContain('1.0.0');
        });
        await And('it shows the proposed 1.1.0 version or a minor increase', () => {
          expect(workspace.result.stdout).toMatch(/1\.1\.0|minor/);
        });
      }
    );

    test(
      ...Scenario('Previewing a major change keeps the current version on record'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'order-schema matches its 1.0.0 snapshot and breaking.md requests a major release',
          () => queueOrderRelease(workspace, 'breaking', 'major')
        );
        await When('I run "contractual version --dry-run"', () =>
          workspace.run('contractual version --dry-run')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the recorded version of order-schema is 1.0.0', () =>
          expectVersion(workspace, 'order-schema', '1.0.0')
        );
      }
    );

    test(
      ...Scenario('The patch proposal is still available after a preview'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('order-schema matches its 1.0.0 snapshot and fix.md requests a patch', () =>
          queueOrderRelease(workspace, 'fix', 'patch')
        );
        await When('I run "contractual version --dry-run"', () =>
          workspace.run('contractual version --dry-run')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('fix.md is still pending', () => {
          expect(listFiles(workspace.dir, '.contractual/changesets')).toContain('fix.md');
        });
      }
    );

    test(
      ...Scenario('Automation can distinguish a preview from an applied change'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'order-schema matches its 1.0.0 snapshot and breaking.md requests a major release',
          () => queueOrderRelease(workspace, 'breaking', 'major')
        );
        await When('I run "contractual version --json --dry-run"', () =>
          workspace.run('contractual version --json --dry-run')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the JSON report marks dryRun as true and includes bumps', () => {
          const report = JSON.parse(workspace.result.stdout);
          expect(report.dryRun).toBe(true);
          expect(report.bumps).toBeDefined();
        });
        await And('the recorded version of order-schema is 1.0.0', () =>
          expectVersion(workspace, 'order-schema', '1.0.0')
        );
      }
    );
  });

  Rule('Choosing JSON output still allows version changes', () => {
    test(
      ...Scenario('Apply a feature release while collecting a machine-readable report'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'order-schema matches its 1.0.0 snapshot and feat.md requests a minor release',
          () => queueOrderRelease(workspace, 'feat', 'minor')
        );
        await When('I run "contractual version --json"', () =>
          workspace.run('contractual version --json')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the recorded version of order-schema is 1.1.0', () =>
          expectVersion(workspace, 'order-schema', '1.1.0')
        );
      }
    );

    test(
      ...Scenario('Read the details of a reported increase'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'order-schema matches its 1.0.0 snapshot and feature.md requests a minor release',
          () => queueOrderRelease(workspace, 'feature', 'minor')
        );
        await When('I run "contractual version --json"', () =>
          workspace.run('contractual version --json')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the JSON report includes a list of bumps', () => {
          const report = JSON.parse(workspace.result.stdout);
          expect(report.bumps).toBeDefined();
          expect(Array.isArray(report.bumps)).toBe(true);
        });
        await And(
          'if the list has an entry, the first describes a minor increase for order-schema from 1.0.0 to 1.1.0',
          () => {
            const { bumps } = JSON.parse(workspace.result.stdout);
            expect(Array.isArray(bumps)).toBe(true);
            if (bumps.length) {
              expect(bumps[0].contract).toBe('order-schema');
              expect(bumps[0].old).toBe('1.0.0');
              expect(bumps[0].new).toBe('1.1.0');
              expect(bumps[0].type).toBe('minor');
            }
          }
        );
      }
    );

    test(
      ...Scenario('An empty queue gives automation an empty report'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('order-schema is at 1.0.0 with no pending changesets', () =>
          setupOrderWithoutChangesets(workspace)
        );
        await When('I run "contractual version --json"', () =>
          workspace.run('contractual version --json')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the JSON report lists no bumps and counts zero changesets', () => {
          const report = JSON.parse(workspace.result.stdout);
          expect(report.bumps).toHaveLength(0);
          expect(report.changesets).toBe(0);
        });
      }
    );
  });

  Rule('A single confirmation covers the pending changesets', () => {
    test(
      ...Scenario('Confirm a patch with the long option'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given('order-schema matches its 1.0.0 snapshot and fix.md requests a patch', () =>
          queueOrderRelease(workspace, 'fix', 'patch')
        );
        await When('I run "contractual version --yes"', () =>
          workspace.run('contractual version --yes')
        );
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('the recorded version of order-schema is 1.0.1', () =>
          expectVersion(workspace, 'order-schema', '1.0.1')
        );
      }
    );

    test(
      ...Scenario('Confirm both contracts with the short option'),
      async ({ Given, When, Then, And, workspace }) => {
        await Given(
          'multi.md requests a minor release for api-1 from 1.0.0 and a major release for api-2 from 2.0.0',
          () => {
            const contracts = [schema('api-1', 'api1'), schema('api-2', 'api2')];
            setupRepoWithConfig(workspace.dir, contracts);
            for (const contract of contracts) {
              fixture(workspace.dir, 'json-schema/order-base.json', contract.path);
              fixture(
                workspace.dir,
                'json-schema/order-base.json',
                '.contractual/snapshots/' + contract.name + '.json'
              );
            }
            record(workspace.dir, { 'api-1': '1.0.0', 'api-2': '2.0.0' });
            propose(
              workspace.dir,
              'multi.md',
              { 'api-1': 'minor', 'api-2': 'major' },
              '\nMultiple changes'
            );
          }
        );
        await When('I run "contractual version -y"', () => workspace.run('contractual version -y'));
        await Then('the command succeeds', () => expectSuccess(workspace));
        await And('api-1 is recorded at 1.1.0 and api-2 at 3.0.0', () => {
          const current = versions(workspace.dir);
          expect(current['api-1'].version).toBe('1.1.0');
          expect(current['api-2'].version).toBe('3.0.0');
        });
        await And('no Markdown changesets remain pending', () => expectNoChangesets(workspace));
      }
    );
  });
});
