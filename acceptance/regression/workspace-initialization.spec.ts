import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { parse } from 'yaml';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { writeFile } from '../support/helpers.js';

const source = 'services/payments/openapi.yaml';
const originals = {
  [source]: 'openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\npaths: {}\n',
  'schemas/order.schema.json': '{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}',
  'package.json': '{"name":"checkout","private":true}',
};
const given = 'an application with two existing schemas and no workspace';
function create(w: Workspace) {
  for (const [file, body] of Object.entries(originals)) writeFile(w.dir, file, body);
}
function files(w: Workspace) {
  return Object.fromEntries(readdirSync(w.dir, { recursive: true, encoding: 'utf8' })
    .filter(p => statSync(join(w.dir, p)).isFile())
    .map(p => [p.replaceAll('\\\\', '/'), readFileSync(join(w.dir, p), 'utf8')]));
}
function register(w: Workspace, command: string, version: string) {
  return w.run(`contractual ${command} --name payments-api --path ${source} --initial-version ${version} --yes`);
}

Feature(base, 'acceptance/features/workspace-initialization.feature', ({ test, Rule, Scenario, Examples }) => {
  Rule('Discover first and write only selected registrations', () => {
    const preview = 'contractual project init --dry-run --format json';
    test(...Scenario('A team previews both the service API and an event schema'), async ({ Given, When, Then, But, workspace: w }) => {
      await Given(given, () => create(w));
      const r = await When(`I run "${preview}"`, () => w.run(preview));
      await Then('discovery offers Payments and Order with their original paths', () => {
        expect(r.exitCode, r.stderr).toBe(0);
        expect(JSON.parse(r.stdout).candidates).toEqual(expect.arrayContaining([
          expect.objectContaining({ path: source, suggestedName: 'payments-api', type: 'openapi' }),
          expect.objectContaining({ path: 'schemas/order.schema.json', type: 'json-schema' }),
        ]));
      });
      await But('neither the application nor the workspace has changed', () => expect(files(w)).toEqual(originals));
    });
    test(...Scenario('Discovery before the team has written a schema'), async ({ Given, When, Then, workspace: w }) => {
      await Given('an empty checkout', () => expect(files(w)).toEqual({}));
      const r = await When(`I run "${preview}"`, () => w.run(preview));
      await Then('discovery reports no candidates and leaves no workspace', () => {
        expect(r.exitCode, r.stderr).toBe(0);
        expect(JSON.parse(r.stdout).candidates).toEqual([]);
        expect(readdirSync(w.dir)).toEqual([]);
      });
    });
    for (const ex of Examples('Register only Payments using <command>')) {
      test(...ex, async ({ Given, When, Then, And, But, row, workspace: w }) => {
        await Given(given, () => create(w));
        const r = await When(`I register Payments at 2.4.0 using "${row.command}"`, () => register(w, row.command, '2.4.0'));
        const result = files(w);
        await Then('the terminal confirms registration of payments-api at 2.4.0', () => {
          expect(r.exitCode, r.stderr).toBe(0);
          expect(r.stdout).toContain('Registered payments-api 2.4.0');
        });
        await And('the workspace records the original Payments path and the exact initial version', () => {
          expect(parse(result['contractual.yaml']).contracts).toEqual({ 'payments-api': { source } });
          expect(JSON.parse(result['.contractual/contracts/payments-api/version.json'])).toEqual({version: '2.4.0'});
        });
        await And('the initial changeset names Payments without a version bump', () =>
          expect(result['.contractual/changesets/initial-payments-api.md']).toContain('payments-api: initial'));
        await But('there is no snapshot, duplicate source or registration for Order', () =>
          expect(Object.keys(result).filter(f => f.startsWith('.contractual/')).sort()).toEqual([
            '.contractual/changesets/initial-payments-api.md', '.contractual/contracts/payments-api/version.json',
          ]));
        await And('the original application files have identical bytes', () => expect(result).toMatchObject(originals));
      });
    }
  });
  Rule('Existing registrations and ambiguous input cannot be overwritten', () => {
    for (const ex of Examples('Reject an unattended setup with <problem>')) {
      test(...ex, async ({ Given, When, Then, row, workspace: w }) => {
        await Given(given, () => create(w));
        const command = 'contractual project init ' + row.options;
        const r = await When(`I run "${command}"`, () => w.run(command));
        await Then('setup fails without creating a workspace or changing the application', () => {
          expect(r.exitCode).not.toBe(0);
          expect(files(w)).toEqual(originals);
          expect(readdirSync(w.dir)).not.toContain('.contractual');
        });
      });
    }
    for (const [title, legacy] of [
      ['A second invocation cannot silently replace a version', false],
      ['An old snapshot project needs an explicit migration', true],
    ] as const) {
      test(...Scenario(title), async ({ Given, And, When, Then, workspace: w }) => {
        await Given(given, () => create(w));
        if (legacy) await And('a legacy list configuration and saved snapshot', () => {
          writeFile(w.dir, 'contractual.yaml', 'contracts: [{name: payments-api, type: openapi, path: ' + source + '}]\n');
          writeFile(w.dir, '.contractual/snapshots/payments-api.yaml', originals[source]);
        });
        else await And('I register Payments at 2.4.0 using "project init"', () =>
          expect(register(w, 'project init', '2.4.0').exitCode).toBe(0));
        const before = files(w);
        const r = await When('I try to register the same contract at 4.0.0', () => register(w, 'init', '4.0.0'));
        await Then('registration fails and all files retain their original bytes', () => {
          expect(r.exitCode, r.stderr).toBe(1);
          expect(r.stderr).toContain(legacy ? 'snapshot project detected' : source + ' is already registered');
          expect(files(w)).toEqual(before);
        });
      });
    }
  });
});
