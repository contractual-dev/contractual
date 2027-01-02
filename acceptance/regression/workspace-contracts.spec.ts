import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { fileExists, writeFile } from '../support/helpers.js';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

const schema = '{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}';
const api = 'openapi: 3.1.0\ninfo: {title: Users, version: 0.5.0}\npaths: {}\n';
const existing = 'a workspace tracking Orders at 1.0.0';
function setup(w: Workspace) {
  writeFile(w.dir, 'schemas/order.schema.json', schema);
  const r = w.run('project init --name orders --path schemas/order.schema.json --initial-version 1.0.0 --yes');
  expect(r.exitCode, r.stderr).toBe(0);
}
function files(w: Workspace) {
  return Object.fromEntries(readdirSync(w.dir, { recursive: true, encoding: 'utf8' })
    .filter(p => statSync(join(w.dir, p)).isFile())
    .map(p => [p.replaceAll('\\\\', '/'), readFileSync(join(w.dir, p), 'utf8')]));
}
const add = (w: Workspace, path: string) =>
  w.run('contract add --name users --path ' + path + ' --initial-version 0.5.0 --yes');

Feature(base, 'acceptance/features/workspace-contracts.feature', ({ test, Scenario, Examples }) => {
  for (const ex of Examples('Register a second <type> at its own version')) {
    test(...ex, async ({ Given, When, Then, And, But, row, workspace: w }) => {
      await Given(existing, () => setup(w));
      await And(`a ${row.type} document at "${row.path}"`, () => writeFile(w.dir, row.path, row.type === 'openapi' ? api : schema));
      const before = files(w);
      const r = await When('I add the document as users at 0.5.0', () => add(w, row.path));
      await Then('the terminal confirms registration of users at 0.5.0', () => {
        expect(r.exitCode, r.stderr).toBe(0);
        expect(r.stdout).toContain('Registered users 0.5.0');
      });
      await And('the catalog lists both contracts and their versions', () => {
        const list = w.run('contract list --json');
        expect(list.exitCode, list.stderr).toBe(0);
        expect(JSON.parse(list.stdout)).toEqual([
          expect.objectContaining({ name: 'orders', type: 'json-schema', version: '1.0.0' }),
          expect.objectContaining({ name: 'users', type: row.type, version: '0.5.0' }),
        ]);
      });
      await And('the sources and Orders registration are unchanged', () => {
        delete before['contractual.yaml'];
        expect(files(w)).toMatchObject(before);
      });
      await But('no snapshots exist', () => expect(fileExists(w.dir, '.contractual/snapshots')).toBe(false));
    });
  }
  for (const ex of Examples('Reject <problem> without changing the existing workspace')) {
    test(...ex, async ({ Given, When, Then, And, row, workspace: w }) => {
      await Given(existing, () => setup(w));
      await And('a malformed document at "schemas/broken.schema.json"', () => {
        writeFile(w.dir, 'schemas/broken.schema.json', '{');
        writeFile(w.dir, 'schemas/user.schema.json', schema);
      });
      const before = files(w);
      const command = 'contractual contract add ' + row.options;
      const r = await When(`I run "${command}"`, () => w.run(command));
      await Then(`the command exits with 1 and reports ${row.diagnostic}`, () => {
        expect(r.exitCode, r.stderr).toBe(1);
        expect(r.stderr).toContain(row.diagnostic);
      });
      await And('the workspace is unchanged', () => expect(files(w)).toEqual(before));
    });
  }
  test(
    ...Scenario('Register the first contract without a separate initialization step'),
    async ({ Given, When, Then, workspace: w }) => {
      const path = 'user.schema.json';
      await Given('an empty checkout', () => expect(readdirSync(w.dir)).toEqual([]));
      const missing = await When('I try to add users before user.schema.json exists', () => add(w, path));
      await Then('the command reports the missing source and leaves the checkout empty', () => {
        expect(missing.exitCode, missing.stderr).toBe(1);
        expect(missing.stderr).toContain('cannot read user.schema.json');
        expect(readdirSync(w.dir)).toEqual([]);
      });
      const registered = await When('I create user.schema.json and retry the same command', () => {
        writeFile(w.dir, path, schema);
        return add(w, path);
      });
      await Then('the catalog lists users at 0.5.0', () => {
        expect(registered.exitCode, registered.stderr).toBe(0);
        const list = w.run('contract list');
        expect(list.exitCode, list.stderr).toBe(0);
        expect(list.stdout.trim()).toBe('users 0.5.0 Git-only');
      });
    }
  );
  test(
    ...Scenario('Look up one contract by its exact name in the terminal'),
    async ({ Given, And, When, Then, workspace: w }) => {
      await Given(existing, () => setup(w));
      await And('the workspace also tracks orders-archive and users', () => {
        writeFile(w.dir, 'schemas/archive.schema.json', schema);
        writeFile(w.dir, 'services/users/api.yaml', api);
        const archive = w.run(
          'contract add --name orders-archive --path schemas/archive.schema.json --initial-version 0.5.0 --yes'
        );
        expect(archive.exitCode, archive.stderr).toBe(0);
        const users = add(w, 'services/users/api.yaml');
        expect(users.exitCode, users.stderr).toBe(0);
      });
      const result = await When('I run "contractual contract list orders"', () =>
        w.run('contract list orders')
      );
      await Then('the terminal lists only orders at 1.0.0 as Git-only', () => {
        expect(result.exitCode, result.stderr).toBe(0);
        expect(result.stdout.trim()).toBe('orders 1.0.0 Git-only');
      });
    }
  );
  test(...Scenario('List and filter contracts in a script'), async ({ Given, And, When, Then, workspace: w }) => {
    await Given(existing, () => setup(w));
    await And('a second registration for users', () => {
      const path = 'schemas/user.schema.json';
      writeFile(w.dir, path, schema);
      expect(add(w, path).exitCode).toBe(0);
    });
    const r = await When('I run "contractual contract list orders --json"', () => w.run('contract list orders --json'));
    await Then('only the Orders JSON Schema is listed at 1.0.0', () => {
      expect(r.exitCode, r.stderr).toBe(0);
      expect(JSON.parse(r.stdout)).toEqual([
        expect.objectContaining({ name: 'orders', type: 'json-schema', version: '1.0.0' }),
      ]);
    });
  });
  test(...Scenario('A legacy list is not a workspace'), async ({ Given, When, Then, workspace: w }) => {
    await Given('contractual.yaml declares "contracts: []"', () => writeFile(w.dir, 'contractual.yaml', 'contracts: []\n'));
    const r = await When('I run "contractual contract list"', () => w.run('contract list'));
    await Then('the command reports a configuration error', () => {
      expect(r.exitCode, r.stderr).toBe(1);
      expect(r.stderr).toContain('legacy contracts list');
    });
  });
});
