import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  expectFailure,
  expectNoChangesets,
  setupOrder,
  expectVersion,
} from './contract-checks.js';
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

function expectSnapshot(workspace: Workspace, name: string) {
  expect(fileExists(workspace.dir, '.contractual/snapshots/' + name + '.json')).toBe(true);
}

function expectVersionTransition(workspace: Workspace, previous: string, next: string) {
  expect(workspace.result.stdout).toMatch(
    new RegExp(previous.replaceAll('.', '\\.') + '.*->.*' + next.replaceAll('.', '\\.'))
  );
}

function expectNoChangelog(workspace: Workspace) {
  return expect(fileExists(workspace.dir, 'CHANGELOG.md')).toBe(false);
}

Feature(base, 'acceptance/features/review-versioning.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Give a new API its first public version'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('new-api has no recorded version', () => {
        setupRepoWithConfig(workspace.dir, [schema('new-api')]);
        fixture(workspace.dir, 'json-schema/order-base.json', 'schemas/new-api.json');
      });
      await And(
        'initial-release.md requests a major release described as "Initial release of the API"',
        () => {
          const note = 'Initial release of the API';

          propose(
            workspace.dir,
            'initial-release.md',
            { 'new-api': 'major' },
            '## new-api\n- ' + note
          );
        }
      );
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the recorded version of new-api is 1.0.0', () =>
        expectVersion(workspace, 'new-api', '1.0.0')
      );
      await And('new-api has a JSON snapshot', () => expectSnapshot(workspace, 'new-api'));
      await And('the changelog includes "[new-api] v1.0.0" and "Initial release"', () => {
        const heading = '[new-api] v1.0.0';
        const note = 'Initial release';

        const log = changelog(workspace.dir);
        expect(log).toContain(heading);
        expect(log).toContain(note);
      });
      await And('the terminal shows the move from 0.0.0 to 1.0.0', () =>
        expectVersionTransition(workspace, '0.0.0', '1.0.0')
      );
    }
  );

  test(
    ...Scenario('Record the addition of optional notes to orders'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('order-schema is at 1.0.0', () => setupOrder(workspace));
      await And(
        'add-notes-field.md requests a minor release described as "Added optional notes field to order"',
        () => {
          const note = 'Added optional notes field to order';

          propose(
            workspace.dir,
            'add-notes-field.md',
            { 'order-schema': 'minor' },
            '## order-schema\n- ' + note
          );
        }
      );
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('order-schema is recorded at 1.1.0 with the released field filled in', () => {
        const value = versions(workspace.dir)['order-schema'];
        expect(value.version).toBe('1.1.0');
        expect(value.released).toBeDefined();
      });
      await And('order-schema has a JSON snapshot', () =>
        expectSnapshot(workspace, 'order-schema')
      );
      await And(
        'the new changelog has a Changelog heading and an entry for "[order-schema] v1.1.0"',
        () => {
          const heading = '[order-schema] v1.1.0';

          const log = changelog(workspace.dir);
          expect(log).toContain('# Changelog');
          expect(log).toContain(heading);
        }
      );
      await And('the entry describes "Added optional notes field"', () => {
        const note = 'Added optional notes field';
        return expect(changelog(workspace.dir)).toContain(note);
      });
      await And('add-notes-field.md is no longer pending', () => {
        expect(listFiles(workspace.dir, '.contractual/changesets')).not.toContain(
          'add-notes-field.md'
        );
      });
      await And('the terminal shows the move from 1.0.0 to 1.1.0', () =>
        expectVersionTransition(workspace, '1.0.0', '1.1.0')
      );
    }
  );

  test(
    ...Scenario('The largest change sets the version while every change gets a release note'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('api-schema is at 2.5.3 with three pending changesets', (changes) => {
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
      });
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the recorded version of api-schema is 3.0.0', () =>
        expectVersion(workspace, 'api-schema', '3.0.0')
      );
      await And('no Markdown changesets remain pending', () => expectNoChangesets(workspace));
      await And('the changelog includes v3.0.0 and all three descriptions', () => {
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
    }
  );

  test(
    ...Scenario('Readers see the new pagination release before the original release'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given(
        'the changelog for api 1.0.0 lists "Initial release with core features" and "Added authentication support"',
        () => {
          const core = 'Initial release with core features';
          const auth = 'Added authentication support';

          schemas(workspace.dir, { api: '1.0.0' });
          writeFile(
            workspace.dir,
            'CHANGELOG.md',
            '# Changelog\n\n## [api] v1.0.0 - 2026-01-01\n\n- ' + core + '\n- ' + auth + '\n'
          );
        }
      );
      await And(
        'add-feature.md requests a minor release described as "Added pagination support"',
        () => {
          const note = 'Added pagination support';

          propose(workspace.dir, 'add-feature.md', { api: 'minor' }, '## api\n- ' + note);
        }
      );
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the recorded version of api is 1.1.0', () =>
        expectVersion(workspace, 'api', '1.1.0')
      );
      await And('the changelog includes the pagination note and both original notes', () => {
        const log = changelog(workspace.dir);
        expect(log).toContain('Added pagination support');
        expect(log).toContain('Initial release with core features');
        expect(log).toContain('Added authentication support');
      });
      await And('"[api] v1.1.0" appears before "[api] v1.0.0"', () => {
        const newest = '[api] v1.1.0';
        const prior = '[api] v1.0.0';

        const log = changelog(workspace.dir);
        expect(log).toContain(newest);
        expect(log).toContain(prior);
        expect(log.indexOf(newest)).toBeLessThan(log.indexOf(prior));
      });
    }
  );

  test(
    ...Scenario('One team adds bulk orders while another fixes a validation message'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('shared-update.md describes these changes', (table) => {
        const changes = table.hashes();
        const contracts = changes.map(({ contract }) =>
          schema(contract, contract.replace('-api', ''))
        );
        setupRepoWithConfig(workspace.dir, contracts);
        for (const contract of contracts)
          fixture(workspace.dir, 'json-schema/order-base.json', contract.path);
        record(
          workspace.dir,
          Object.fromEntries(changes.map((row) => [row.contract, row.current]))
        );
        const notes = changes
          .map((row) => '## ' + row.contract + '\n- ' + row.description)
          .join('\n\n');
        propose(
          workspace.dir,
          'shared-update.md',
          Object.fromEntries(changes.map((row) => [row.contract, row.release])),
          notes
        );
      });
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the recorded versions are 1.1.0 for orders-api and 2.0.1 for users-api', () => {
        const released = versions(workspace.dir);
        expect(released['orders-api'].version).toBe('1.1.0');
        expect(released['users-api'].version).toBe('2.0.1');
      });
      await And('both APIs have JSON snapshots', () => {
        for (const api of ['orders-api', 'users-api']) {
          expect(fileExists(workspace.dir, '.contractual/snapshots/' + api + '.json')).toBe(true);
        }
      });
      await And('the changelog lists "[orders-api] v1.1.0" and "[users-api] v2.0.1"', () => {
        const orders = '[orders-api] v1.1.0';
        const users = '[users-api] v2.0.1';

        const log = changelog(workspace.dir);
        expect(log).toContain(orders);
        expect(log).toContain(users);
      });
      await And('both descriptions from shared-update.md appear in the changelog', () => {
        const log = changelog(workspace.dir);
        expect(log).toContain('Added bulk operations endpoint');
        expect(log).toContain('Fixed validation message');
      });
    }
  );

  test(
    ...Scenario('Running version with an empty queue leaves the project alone'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('order-schema is at 1.0.0 with no changesets or changelog', () =>
        setupOrder(workspace)
      );
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And('the recorded version of order-schema is still 1.0.0', () =>
        expectVersion(workspace, 'order-schema', '1.0.0')
      );
      await And('no changelog is created', () => expectNoChangelog(workspace));
      await And('Contractual reports that there is nothing to version', () => {
        expect(workspace.result.stdout).toMatch(/no.*changeset|nothing/i);
      });
    }
  );

  test(
    ...Scenario('A mistaken contract name holds up the whole proposal'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('existing-api is at 1.0.0 and nonexistent-api is unknown', () => {
        setupRepoWithConfig(workspace.dir, [schema('existing-api', 'existing')]);
        fixture(workspace.dir, 'json-schema/order-base.json', 'schemas/existing.json');
        record(workspace.dir, { 'existing-api': '1.0.0' });
      });
      await And(
        'mixed-update.md requests a minor release for existing-api and a major release for nonexistent-api',
        () => {
          propose(
            workspace.dir,
            'mixed-update.md',
            { 'existing-api': 'minor', 'nonexistent-api': 'major' },
            '## existing-api\n- Updated existing API\n\n## nonexistent-api\n- This contract does not exist'
          );
        }
      );
      await When('I run "contractual version"', () => workspace.run('contractual version'));
      await Then('the command fails', () => expectFailure(workspace));
      await And('existing-api stays at 1.0.0 and nonexistent-api has no recorded version', () => {
        const current = versions(workspace.dir);
        expect(current['existing-api'].version).toBe('1.0.0');
        expect(current['nonexistent-api']).toBeUndefined();
      });
      await And('mixed-update.md is still the only pending changeset', () => {
        expect(listFiles(workspace.dir, '.contractual/changesets')).toEqual(['mixed-update.md']);
      });
      await And('no changelog is created', () => expectNoChangelog(workspace));
    }
  );

  test(
    ...Scenario('Automatic confirmation cannot override an unsupported versioning policy'),
    async ({ Given, And, When, Then, workspace }) => {
      await Given('api uses fixed versioning and is at 1.0.0', () => {
        const { dir } = workspace;

        writeFile(
          dir,
          'contractual.yaml',
          'contracts:\n  - name: api\n    type: json-schema\n    path: api.json\nversioning:\n  mode: fixed\n'
        );
        writeFile(dir, 'api.json', '{"type":"object"}');
        writeFile(dir, '.contractual/versions.json', '{"api":{"version":"1.0.0"}}');
      });
      await And('change.md requests a minor release', () => {
        writeFile(
          workspace.dir,
          '.contractual/changesets/change.md',
          '---\napi: minor\n---\nChange\n'
        );
      });
      await When('I run "contractual version --yes"', () =>
        workspace.run('contractual version --yes')
      );
      await Then('the command fails', () => expectFailure(workspace));
      await And('the error reads "Fixed versioning is not implemented"', () => {
        const message = 'Fixed versioning is not implemented';
        return expect(workspace.result.stderr).toContain(message);
      });
      await And('versions.json is byte-for-byte unchanged', () => {
        expect(readFile(workspace.dir, '.contractual/versions.json')).toBe(
          '{"api":{"version":"1.0.0"}}'
        );
      });
      await And('change.md is still pending', () => {
        expect(fileExists(workspace.dir, '.contractual/changesets/change.md')).toBe(true);
      });
    }
  );
});
