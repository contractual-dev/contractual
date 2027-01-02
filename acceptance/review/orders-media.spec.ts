import { parse, stringify } from 'yaml';
import { Feature } from '../mapper/mapper.js';
import { type Checkout, orders, success, test as base, expect } from './acme.js';
import {
  approve,
  check,
  content,
  json,
  vendor,
  xml,
  source,
  shared,
  schema,
  writeOrders,
} from './orders.js';

const removed = {
  category: 'media-type-removed',
  path: content + 'application~1json',
  severity: 'breaking',
};
const added = {
  category: 'media-type-added',
  path: content + 'application~1vnd.orders+json',
  severity: 'non-breaking',
};
const optional = {
  category: 'required-removed',
  path: removed.path + '/schema/required',
  severity: 'breaking',
};

function change(acme: Checkout, edit: string) {
  switch (edit) {
    case 'replace JSON with XML':
      writeOrders(acme, [xml]);
      return [removed, { ...added, path: content + 'application~1xml' }];
    case 'remove all response content':
      writeOrders(acme, []);
      return [removed];
    case 'allow missing items in vendor JSON':
      writeOrders(acme, [json, vendor], vendor);
      return [{ ...optional, path: added.path + '/schema/required' }];
    case 'allow missing items in JSON':
      writeOrders(acme, [json], json);
      return [optional];
    case 'allow missing items in the shared schema':
      acme.write(shared, stringify({ ...schema, required: ['id'] }));
      return [optional];
    case 'offer vendor JSON alongside JSON':
      writeOrders(acme, [json, vendor]);
      return [added];
    case 'reorder the two formats':
      writeOrders(acme, [vendor, json]);
      return [];
    default:
      throw Error(edit);
  }
}

type Change = typeof removed;
function expectChanges(results: { changes: Change[] }[], bump: string, expected: Change[]) {
  if (bump === 'none') return expect(results).toEqual([]);
  expect(results).toMatchObject([{ contract: orders, suggestedBump: bump }]);
  expect(results[0].changes).toHaveLength(expected.length);
  for (const change of expected)
    expect(results[0].changes).toContainEqual(expect.objectContaining(change));
}

// Resolve each reported location on the actual side of the merge. A missing
// format cannot have a line on the side from which it disappeared.
function verifyLocation(
  acme: Checkout,
  location: { line: number },
  sha: string,
  file: string,
  pointer: string
) {
  expect(location).toMatchObject({ sha, file, pointer, line: expect.any(Number) });
  const bytes = acme.git('show', sha + ':' + file);
  const keys = pointer
    .slice(1)
    .split('/')
    .map((k) => k.replaceAll('~1', '/').replaceAll('~0', '~'));
  expect(keys.reduce((value, key) => value[key], parse(bytes))).toBeDefined();
  expect(bytes.split('\n')[location.line - 1].trim()).toContain(keys.at(-1) + ':');
}

Feature(base, 'acceptance/features/orders-media.feature', ({ test, Examples, Scenario }) => {
  for (const example of Examples('Check a proposal to <edit>')) {
    test(...example, async ({ acme, row, Given, When, Then, And }) => {
      const approval = await Given(
        `the first approval of Orders 1.0.0 offers ${row.formats} for the 201 response`,
        () => approve(acme, row.formats)
      );
      const { expected, review, headSha, proposedMergeSha } = await When(
        `a developer opens a PR to ${row.edit} without a changeset`,
        async () => {
          acme.git('switch', '-qc', 'edit');
          const expected = change(acme, row.edit);
          return { expected, ...(await check(acme)) };
        }
      );
      const args = (command: string) => ['contract', command, orders, '--format', 'json'];
      await Then('Orders passes lint', () => {
        expect(JSON.parse(success(acme.run(args('lint'))))).toMatchObject({ success: true });
      });
      const breaking = row.exit === '1';
      const findings = await And(
        `the diff against the approval suggests ${row.bump} and the breaking check exits ${row.exit}`,
        () => {
          const diff = JSON.parse(success(acme.run(args('diff'))));
          const gate = acme.run(args('breaking'));
          expect(gate.status, gate.stderr).toBe(Number(row.exit));
          const verdict = {
            baseSha: approval,
            compatible: !breaking,
            suggestedBump: row.bump,
            contract: orders,
          };
          expect(diff).toMatchObject(verdict);
          expect(JSON.parse(gate.stdout)).toMatchObject({ ...verdict, findings: diff.findings });
          return diff.findings;
        }
      );
      await And(
        `strict review reports ${row.bump} for both the PR and the proposed merge against 1.0.0`,
        () => {
          expect(review.pr.from).toBe(approval);
          expect(review.cumulative.baselines[orders]).toEqual({ sha: approval, version: '1.0.0' });
          expectChanges(review.pr.results, row.bump, expected);
          expectChanges(review.cumulative.results, row.bump, expected);
        }
      );
      await And('the findings identify the affected format in the committed files', () => {
        expect(findings).toHaveLength(expected.length);
        expect(review.findings).toHaveLength(2 * expected.length);
        for (const { category, path, severity } of expected) {
          const external = row.formats === 'a referenced JSON schema';
          const file = external ? shared : source;
          const pointer = external ? '/required' : path;
          expect(findings).toContainEqual(
            expect.objectContaining({
              method: 'POST',
              path: '/orders',
              pointer: path,
              code: category,
              severity,
              location: file + '#' + pointer,
            })
          );
          for (const [scope, sha] of [
            ['pr', headSha],
            ['cumulative', proposedMergeSha],
          ]) {
            const finding = review.findings.find(
              (f: { scope: string; path: string }) => f.scope === scope && f.path === path
            );
            expect(finding).toMatchObject({
              contract: orders,
              operation: 'POST /orders',
              category,
              severity,
            });
            if (category === 'media-type-added') expect(finding.before).toBeUndefined();
            else verifyLocation(acme, finding.before, approval, file, pointer);
            if (category === 'media-type-removed') expect(finding.after).toBeUndefined();
            else verifyLocation(acme, finding.after, sha, file, pointer);
          }
        }
      });
      await And(`the review reports ${row.intent} independently of the compatibility gate`, () => {
        expect(review.decisions[orders]).toMatchObject({
          minimum: row.bump,
          status: row.intent,
          prBreaking: breaking,
          gateFailed: breaking,
          freshIntent: false,
        });
      });
    });
  }

  test(
    ...Scenario('Do not blame an additive PR for an earlier removal'),
    async ({ acme, Given, And, When, Then, But }) => {
      const approval = await Given(
        'the first approval of Orders 1.0.0 offers JSON for the 201 response',
        () => approve(acme, 'JSON')
      );
      const target = await And('the target branch has already replaced JSON with XML', () => {
        writeOrders(acme, [xml]);
        return acme.commit('Replace JSON before the PR');
      });
      const { review } = await When(
        'a developer adds vendor JSON alongside XML in a new PR',
        () => {
          acme.git('switch', '-qc', 'additional-format');
          writeOrders(acme, [xml, vendor]);
          return check(acme);
        }
      );
      await Then('strict review finds only an additive change in this PR', () => {
        expect(review.pr.from).toBe(target);
        expectChanges(review.pr.results, 'minor', [added]);
      });
      await But('the proposed merge still loses JSON compared with the approval', () => {
        expect(review.cumulative.baselines[orders].sha).toBe(approval);
        expectChanges(review.cumulative.results, 'major', [
          removed,
          { ...added, path: content + 'application~1xml' },
          added,
        ]);
      });
      await And('the missing major changeset does not turn this PR into a breaking change', () => {
        expect(review.decisions[orders]).toMatchObject({
          status: 'missing-intent',
          minimum: 'major',
          prBreaking: false,
          gateFailed: false,
        });
      });
    }
  );
});
