import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { Feature } from '../mapper/mapper.js';
import { member } from '../support/approval.js';
import { test as base, expect, type Project } from '../support/project.js';

const command = ['contract', 'context', 'payments', '--format', 'json'];
const dir = '.contractual/contracts/payments';
const file = 'components/Money.yaml';
const money = '# Original source\ntype: integer\n';
const api = `openapi: 3.1.0
info: { title: Payments, version: 2.4.0 }
paths:
  /refunds:
    get:
      operationId: listRefunds
      responses:
        '200': { description: Internal example }
components:
  schemas:
    Money:
      $ref: './components/Money.yaml'
`;

function unchanged(project: Project, count: number) {
  project.expectUnchanged();
  project.expectOffline(count);
  project.expectNoFetch();
  project.expectNoPackageTools();
}

Feature(base, 'acceptance/features/contract-context.feature', (suite) => {
  const { test, Background, Rule, Scenario, Examples } = suite;
  Background(async ({ Given, project }) => {
    await Given(
      'a committed Payments contract with a referenced Money schema and a declared consumer',
      () => {
        project.init();
        const root = join(project.dir, dir);
        mkdirSync(join(root, 'components'), { recursive: true });
        writeFileSync(
          join(project.dir, 'contractual.yaml'),
          'services:\n  - name: checkout\n    consumes: [payments]\n'
        );
        writeFileSync(join(root, 'version.json'), '{"version":"2.4.0"}');
        writeFileSync(join(root, 'openapi.yaml'), api);
        writeFileSync(join(root, file), money);
        writeFileSync(join(root, '.npmrc'), 'private-sentinel');
      }
    );
  });

  Rule('Only files selected from the requested commit belong to its context', () => {
    test(
      ...Scenario('Read a referenced schema after the working copy changes'),
      async ({ When, Then, And, But, project }) => {
        const expected = member(project.dir, 'payments');
        const first = await When('I inspect the committed Payments context', () =>
          project.run(command)
        );
        await Then('the digest and file inventory match the independent review record', () => {
          expect(first.status, first.stderr).toBe(0);
          expect(JSON.parse(first.stdout)).toMatchObject({
            command: 'contract context',
            success: true,
            reportVersion: '1',
            commit: project.git('rev-parse', 'HEAD'),
            digest: expected.digest,
            files: expected.files,
          });
        });
        await And('the report identifies the direct operation and the declared consumer', () => {
          expect(JSON.parse(first.stdout)).toMatchObject({
            declared: { consumers: ['checkout'] },
            operations: [{ method: 'GET', path: '/refunds', operationId: 'listRefunds' }],
          });
        });
        await But('the report includes no source bytes or private configuration', () => {
          expect(first.stdout + first.stderr).not.toMatch(
            /Internal example|Original source|private-sentinel|\.npmrc/
          );
          expect(JSON.parse(first.stdout)).not.toHaveProperty('file');
        });
        const second = await When(
          'I edit Money locally and request it at the recorded commit and digest',
          () => {
            writeFileSync(join(project.dir, dir, file), 'type: string\n');
            return project.run([
              ...command,
              '--commit',
              JSON.parse(first.stdout).commit,
              '--digest',
              expected.digest,
              '--file',
              file,
            ]);
          }
        );
        await Then('I receive the original Money schema', () => {
          expect(second.status, second.stderr).toBe(0);
          expect(JSON.parse(second.stdout).file).toEqual({ path: file, content: money });
        });
        await And('both requests leave the checkout unchanged and run offline', () =>
          unchanged(project, 2)
        );
      }
    );

    for (const entry of Examples('Refuse a request outside the reviewed inputs')) {
      test(...entry, async ({ When, Then, And, project, row }) => {
        const inputs: Record<string, string[]> = {
          'a different digest': ['--digest', '0'.repeat(64), '--file', file],
          'an unselected filename': ['--file', '.npmrc'],
          'a mutable branch': ['--commit', 'main', '--file', file],
        };
        const arg = row['invalid input'];
        const result = await When('I request Payments with ' + arg, () =>
          project.run([...command, ...inputs[arg]])
        );
        await Then('the command fails without returning contract content', () => {
          expect(result.status).toBe(1);
          expect(JSON.parse(result.stdout)).toEqual({
            command: 'contract context',
            reportVersion: '1',
            success: false,
            error: expect.any(String),
          });
          expect(result.stdout).not.toMatch(/Original source|private-sentinel/);
          expect(result.stderr).toMatch(/digest mismatch|selected UTF-8|full Git commit/);
          expect(result.stderr).not.toMatch(/Original source|private-sentinel/);
        });
        await And('the request leaves the checkout unchanged and runs offline', () =>
          unchanged(project, 1)
        );
      });
    }
  });
});
