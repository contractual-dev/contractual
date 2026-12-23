import type { DataTable } from 'playwright-bdd';
import { Given, Then, expect } from '../support/bdd.js';
import {
  fileExists,
  listFiles,
  readFile,
  setupRepoWithConfig,
  writeFile,
} from '../support/helpers.js';
import { fixture, propose, record, schema, schemas, versions } from '../support/review.js';

function changelog(dir: string) {
  expect(fileExists(dir, 'CHANGELOG.md')).toBe(true);
  return readFile(dir, 'CHANGELOG.md');
}

Given('new-api has no recorded version', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [schema('new-api')]);
  fixture(workspace.dir, 'json-schema/order-base.json', 'schemas/new-api.json');
});
Given(
  'initial-release.md requests a major release described as {string}',
  ({ workspace }, note) => {
    propose(workspace.dir, 'initial-release.md', { 'new-api': 'major' }, '## new-api\n- ' + note);
  }
);
Given(/^order-schema is at 1\.0\.0(?: with no changesets or changelog)?$/, ({ workspace }) => {
  schemas(workspace.dir, { 'order-schema': '1.0.0' });
});
Given(
  'add-notes-field.md requests a minor release described as {string}',
  ({ workspace }, note) => {
    propose(
      workspace.dir,
      'add-notes-field.md',
      { 'order-schema': 'minor' },
      '## order-schema\n- ' + note
    );
  }
);

Then(
  /^the recorded version of ([\w-]+) is (?:still )?(\d+\.\d+\.\d+)$/,
  ({ workspace }, name, expected) => {
    expect(versions(workspace.dir)[name].version).toBe(expected);
  }
);
Then('order-schema is recorded at 1.1.0 with the released field filled in', ({ workspace }) => {
  const value = versions(workspace.dir)['order-schema'];
  expect(value.version).toBe('1.1.0');
  expect(value.released).toBeDefined();
});
Then('{word} has a JSON snapshot', ({ workspace }, name) => {
  expect(fileExists(workspace.dir, '.contractual/snapshots/' + name + '.json')).toBe(true);
});
Then('the changelog includes {string} and {string}', ({ workspace }, heading, note) => {
  const log = changelog(workspace.dir);
  expect(log).toContain(heading);
  expect(log).toContain(note);
});
Then(
  'the new changelog has a Changelog heading and an entry for {string}',
  ({ workspace }, heading) => {
    const log = changelog(workspace.dir);
    expect(log).toContain('# Changelog');
    expect(log).toContain(heading);
  }
);
Then('the entry describes {string}', ({ workspace }, note) =>
  expect(changelog(workspace.dir)).toContain(note)
);
Then('add-notes-field.md is no longer pending', ({ workspace }) => {
  expect(listFiles(workspace.dir, '.contractual/changesets')).not.toContain('add-notes-field.md');
});
Then(
  'the terminal shows the move from {word} to {word}',
  ({ workspace }, previous: string, next: string) => {
    expect(workspace.result.stdout).toMatch(
      new RegExp(previous.replaceAll('.', '\\.') + '.*->.*' + next.replaceAll('.', '\\.'))
    );
  }
);

Given(
  'api-schema is at 2.5.3 with three pending changesets',
  ({ workspace }, changes: DataTable) => {
    schemas(workspace.dir, { 'api-schema': '2.5.3' });
    const files = ['fix-typo.md', 'add-field.md', 'breaking-change.md'];
    const endings = [' in description', '', ' (BREAKING)'];
    changes.hashes().forEach(({ release, description }, index) => {
      propose(
        workspace.dir,
        files[index],
        { 'api-schema': release },
        '## api-schema\n- ' + description + endings[index]
      );
    });
  }
);
Then('the changelog includes v3.0.0 and all three descriptions', ({ workspace }) => {
  const log = changelog(workspace.dir);
  for (const note of [
    'v3.0.0',
    'Fixed typo',
    'Added new optional field',
    'Removed deprecated endpoint',
  ]) {
    expect(log).toContain(note);
  }
});

Given('the changelog for api 1.0.0 lists {string} and {string}', ({ workspace }, core, auth) => {
  schemas(workspace.dir, { api: '1.0.0' });
  writeFile(
    workspace.dir,
    'CHANGELOG.md',
    '# Changelog\n\n## [api] v1.0.0 - 2026-01-01\n\n- ' + core + '\n- ' + auth + '\n'
  );
});
Given('add-feature.md requests a minor release described as {string}', ({ workspace }, note) => {
  propose(workspace.dir, 'add-feature.md', { api: 'minor' }, '## api\n- ' + note);
});
Then('the changelog includes the pagination note and both original notes', ({ workspace }) => {
  const log = changelog(workspace.dir);
  expect(log).toContain('Added pagination support');
  expect(log).toContain('Initial release with core features');
  expect(log).toContain('Added authentication support');
});
Then('{string} appears before {string}', ({ workspace }, newest, prior) => {
  const log = changelog(workspace.dir);
  expect(log).toContain(newest);
  expect(log).toContain(prior);
  expect(log.indexOf(newest)).toBeLessThan(log.indexOf(prior));
});

Given('shared-update.md describes these changes', ({ workspace }, table: DataTable) => {
  const changes = table.hashes();
  const contracts = changes.map(({ contract }) => schema(contract, contract.replace('-api', '')));
  setupRepoWithConfig(workspace.dir, contracts);
  for (const contract of contracts)
    fixture(workspace.dir, 'json-schema/order-base.json', contract.path);
  record(workspace.dir, Object.fromEntries(changes.map((row) => [row.contract, row.current])));
  const notes = changes.map((row) => '## ' + row.contract + '\n- ' + row.description).join('\n\n');
  propose(
    workspace.dir,
    'shared-update.md',
    Object.fromEntries(changes.map((row) => [row.contract, row.release])),
    notes
  );
});
Then('the recorded versions are 1.1.0 for orders-api and 2.0.1 for users-api', ({ workspace }) => {
  const released = versions(workspace.dir);
  expect(released['orders-api'].version).toBe('1.1.0');
  expect(released['users-api'].version).toBe('2.0.1');
});
Then('both APIs have JSON snapshots', ({ workspace }) => {
  for (const api of ['orders-api', 'users-api']) {
    expect(fileExists(workspace.dir, '.contractual/snapshots/' + api + '.json')).toBe(true);
  }
});
Then('the changelog lists {string} and {string}', ({ workspace }, orders, users) => {
  const log = changelog(workspace.dir);
  expect(log).toContain(orders);
  expect(log).toContain(users);
});
Then('both descriptions from shared-update.md appear in the changelog', ({ workspace }) => {
  const log = changelog(workspace.dir);
  expect(log).toContain('Added bulk operations endpoint');
  expect(log).toContain('Fixed validation message');
});

Then('no changelog is created', ({ workspace }) =>
  expect(fileExists(workspace.dir, 'CHANGELOG.md')).toBe(false)
);
Then('Contractual reports that there is nothing to version', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/no.*changeset|nothing/i);
});
Given('existing-api is at 1.0.0 and nonexistent-api is unknown', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [schema('existing-api', 'existing')]);
  fixture(workspace.dir, 'json-schema/order-base.json', 'schemas/existing.json');
  record(workspace.dir, { 'existing-api': '1.0.0' });
});
Given(
  'mixed-update.md requests a minor release for existing-api and a major release for nonexistent-api',
  ({ workspace }) => {
    propose(
      workspace.dir,
      'mixed-update.md',
      { 'existing-api': 'minor', 'nonexistent-api': 'major' },
      '## existing-api\n- Updated existing API\n\n## nonexistent-api\n- This contract does not exist'
    );
  }
);
Then('existing-api stays at 1.0.0 and nonexistent-api has no recorded version', ({ workspace }) => {
  const current = versions(workspace.dir);
  expect(current['existing-api'].version).toBe('1.0.0');
  expect(current['nonexistent-api']).toBeUndefined();
});
Then('mixed-update.md is still the only pending changeset', ({ workspace }) => {
  expect(listFiles(workspace.dir, '.contractual/changesets')).toEqual(['mixed-update.md']);
});

Given('api uses fixed versioning and is at 1.0.0', ({ workspace: { dir } }) => {
  writeFile(
    dir,
    'contractual.yaml',
    'contracts:\n  - name: api\n    type: json-schema\n    path: api.json\nversioning:\n  mode: fixed\n'
  );
  writeFile(dir, 'api.json', '{"type":"object"}');
  writeFile(dir, '.contractual/versions.json', '{"api":{"version":"1.0.0"}}');
});
Given('change.md requests a minor release', ({ workspace }) => {
  writeFile(workspace.dir, '.contractual/changesets/change.md', '---\napi: minor\n---\nChange\n');
});
Then('the error reads {string}', ({ workspace }, message) =>
  expect(workspace.result.stderr).toContain(message)
);
Then('versions.json is byte-for-byte unchanged', ({ workspace }) => {
  expect(readFile(workspace.dir, '.contractual/versions.json')).toBe('{"api":{"version":"1.0.0"}}');
});
Then('change.md is still pending', ({ workspace }) => {
  expect(fileExists(workspace.dir, '.contractual/changesets/change.md')).toBe(true);
});
