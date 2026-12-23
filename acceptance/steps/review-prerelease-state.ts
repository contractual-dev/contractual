import { Given, When, Then, expect } from '../support/bdd.js';
import { fileExists, readJSON, setupRepoWithConfig, writeFile } from '../support/helpers.js';
import { editOrder, order, propose, record, schema, schemas, versions } from '../support/review.js';

function prerelease(dir: string) {
  return readJSON(dir, '.contractual/pre.json') as {
    tag: string;
    enteredAt: string;
    initialVersions: Record<string, string>;
  };
}

Given('order-schema is recorded at 1.0.0', ({ workspace }) =>
  schemas(workspace.dir, { 'order-schema': '1.0.0' })
);
Then('Contractual announces entry into beta prerelease mode', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/entered pre-release mode/i);
  expect(workspace.result.stdout).toMatch(/beta/i);
});
Then(
  'pre.json records beta as the tag and 1.0.0 as the starting version of order-schema',
  ({ workspace }) => {
    expect(fileExists(workspace.dir, '.contractual/pre.json')).toBe(true);
    const state = prerelease(workspace.dir);
    expect(state.tag).toBe('beta');
    expect(state.initialVersions['order-schema']).toBe('1.0.0');
  }
);
Given('api is the only versioned JSON Schema and is at 2.5.0', ({ workspace }) =>
  schemas(workspace.dir, { api: '2.5.0' })
);
Then('pre.json records alpha as the tag and a readable date in enteredAt', ({ workspace }) => {
  const state = prerelease(workspace.dir);
  expect(state.tag).toBe('alpha');
  expect(state.enteredAt).toBeDefined();
  expect(new Date(state.enteredAt).getTime()).not.toBeNaN();
});
Then('its only starting version is 2.5.0 for api', ({ workspace }) => {
  expect(prerelease(workspace.dir).initialVersions).toEqual({ api: '2.5.0' });
});
Then('the prerelease report identifies the rc tag', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/rc/i);
  expect(workspace.result.stdout).toMatch(/tag|pre-release/i);
});
Then('Contractual explains that prerelease mode is already active', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/already in pre-release mode/i);
});

When('I request a major release in breaking.md', ({ workspace }) => {
  propose(
    workspace.dir,
    'breaking.md',
    { 'order-schema': 'major' },
    '\nBreaking change for beta testing'
  );
});
Then('the recorded version of order-schema includes 2.0.0-beta', ({ workspace }) => {
  expect(versions(workspace.dir)['order-schema'].version).toMatch(/2\.0\.0-beta/);
});
Given('order-schema entered beta from 1.0.0 and is now at 2.0.0-beta.0', ({ workspace }) => {
  order(workspace.dir);
  record(workspace.dir, { 'order-schema': '2.0.0-beta.0' });
  writeFile(
    workspace.dir,
    '.contractual/pre.json',
    JSON.stringify({
      tag: 'beta',
      enteredAt: '2026-01-01T00:00:00Z',
      initialVersions: { 'order-schema': '1.0.0' },
    })
  );
});
Given('minor.md requests a minor release for adding optional tracking_number', ({ workspace }) => {
  editOrder(workspace.dir, 'optional-field-added');
  propose(workspace.dir, 'minor.md', { 'order-schema': 'minor' }, '\nAnother beta change');
});
Then('the recorded version of order-schema still carries the beta label', ({ workspace }) => {
  expect(versions(workspace.dir)['order-schema'].version).toMatch(/beta/);
});

Then(/^the project has a \.contractual\/pre\.json file$/, ({ workspace }) => {
  expect(fileExists(workspace.dir, '.contractual/pre.json')).toBe(true);
});
Then('Contractual announces that it has left prerelease mode', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/exited pre-release mode/i);
});
Then(/^\.contractual\/pre\.json is gone$/, ({ workspace }) => {
  expect(fileExists(workspace.dir, '.contractual/pre.json')).toBe(false);
});
Given('order-schema is configured without an active prerelease', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [schema('order-schema')]);
  editOrder(workspace.dir, 'base');
});
Then('Contractual reports that prerelease mode is inactive', ({ workspace }) => {
  expect(workspace.result.stdout).toMatch(/not in pre-release mode/i);
});
Then(
  'the message points me to the missing .contractual directory or project initialization',
  ({ workspace }) => {
    expect(workspace.result.stdout + workspace.result.stderr).toMatch(
      /no .contractual directory|init/i
    );
  }
);
