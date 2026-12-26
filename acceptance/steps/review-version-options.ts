import { Given, Then, expect } from '../support/bdd.js';
import { listFiles, setupRepoWithConfig } from '../support/helpers.js';
import { fixture, order, propose, record, schema, versions } from '../support/review.js';

Given(
  /^order-schema matches its 1\.0\.0 snapshot and (feature|breaking|fix|feat)\.md requests a (major|minor|patch)(?: release)?$/,
  ({ workspace }, file: string, increase: string) => {
    order(workspace.dir);
    const notes: Record<string, string> = {
      feature: 'Added new feature',
      breaking: 'Breaking change',
      fix: 'Bug fix',
      feat: 'Feature',
    };
    propose(workspace.dir, file + '.md', { 'order-schema': increase }, '\n' + notes[file]);
  }
);
Then('the report identifies itself as a preview of order-schema from 1.0.0', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/dry run|preview/i);
  expect(workspace.result.stdout).toContain('order-schema');
  expect(workspace.result.stdout).toContain('1.0.0');
});
Then('it shows the proposed 1.1.0 version or a minor increase', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/1\.1\.0|minor/);
});
Then('fix.md is still pending', ({ workspace }) => {
  expect(listFiles(workspace.dir, '.contractual/changesets')).toContain('fix.md');
});
Then('the JSON report marks dryRun as true and includes bumps', ({ workspace }) => {
  const report = JSON.parse(workspace.result.stdout);
  expect(report.dryRun).toBe(true);
  expect(report.bumps).toBeDefined();
});
Then('the JSON report includes a list of bumps', ({ workspace }) => {
  const report = JSON.parse(workspace.result.stdout);
  expect(report.bumps).toBeDefined();
  expect(Array.isArray(report.bumps)).toBe(true);
});
Then(
  'if the list has an entry, the first describes a minor increase for order-schema from 1.0.0 to 1.1.0',
  ({ workspace }) => {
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
Then('the JSON report lists no bumps and counts zero changesets', ({ workspace }) => {
  const report = JSON.parse(workspace.result.stdout);
  expect(report.bumps).toHaveLength(0);
  expect(report.changesets).toBe(0);
});

Given(
  'multi.md requests a minor release for api-1 from 1.0.0 and a major release for api-2 from 2.0.0',
  ({ workspace }) => {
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
Then('api-1 is recorded at 1.1.0 and api-2 at 3.0.0', ({ workspace }) => {
  const current = versions(workspace.dir);
  expect(current['api-1'].version).toBe('1.1.0');
  expect(current['api-2'].version).toBe('3.0.0');
});
