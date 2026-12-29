import { parse, stringify } from 'yaml';
import { Feature } from '../mapper/mapper.js';
import { type Checkout, expect, orders, propose, success, test as base } from './acme.js';
import { action, approve, check, json, source, shared, vendor } from './orders.js';

const pattern = 'the unchanged id must match a private pattern';
const removed = 'the author removes items from the required list in inline JSON';
const reviewMerge = 'I review the proposed merge';

function edit(acme: Checkout, format: string, change: (schema: any) => void) {
  const file = format === 'referenced JSON' ? shared : source;
  const document = acme.data(file);
  const media = format === 'vendor JSON' ? vendor : json;
  change(
    file === shared
      ? document
      : document.paths['/orders'].post.responses['201'].content[media].schema
  );
  acme.write(file, stringify(document, { aliasDuplicateObjects: false }));
}

function omit(acme: Checkout, format = 'inline JSON') {
  edit(acme, format, (schema) => {
    schema.required = ['id'];
  });
}

const evidence = { direction: 'response', statusCode: '201', property: 'items' };

Feature(
  base,
  'acceptance/features/review-evidence.feature',
  ({ test, Background, Rule, Scenario, Examples }) => {
    Background(async ({ Given, acme, row }) => {
      await Given(
        'the approved Orders API requires id and items in its POST /orders 201 response',
        async () => {
          const formats =
            row.representation === 'vendor JSON'
              ? 'JSON and vendor JSON'
              : row.representation === 'referenced JSON'
                ? 'a referenced JSON schema'
                : 'JSON';
          await approve(acme, formats, () => {
            if (row.constraint === pattern)
              edit(acme, 'inline JSON', (s) => {
                s.properties.id.pattern = '^private-order-[0-9]+$';
              });
          });
          acme.git('switch', '-qc', 'review-order');
        }
      );
    });

    Rule('A demonstrated change has a reproducible counterexample', () => {
      for (const example of Examples('Demonstrate the missing field in <representation>')) {
        test(...example, async ({ acme, row, Given, When, Then, And, Star, But }) => {
          await Given(
            'the author removes items from the required list in ' + row.representation,
            () => omit(acme, row.representation)
          );
          const { first, second, local } = await When(
            'I review the same revisions twice',
            async () => {
              const { review, baseSha, headSha, proposedMergeSha } = await check(acme);
              const again = await action(acme, 'check', {
                baseSha,
                headSha,
                proposedMergeSha,
                strict: true,
              });
              const local = JSON.parse(
                success(acme.run(['contract', 'diff', orders, '--format', 'json']))
              );
              return { first: review.findings, second: again.findings, local: local.findings };
            }
          );
          await Then('both reports identify the same response change in ' + row.media, () => {
            expect(first).toHaveLength(2);
            expect(second).toEqual(first);
            for (const finding of first) {
              expect(finding).toMatchObject({
                operation: 'POST /orders',
                category: 'required-removed',
                evidence: { ...evidence, mediaType: row.media, level: 'demonstrated' },
              });
            }
            expect(local[0].evidence).toEqual(first[0].evidence);
          });
          const body = await And(
            'both contain the same example object with a string id and no items',
            () => {
              const body = first[0].evidence.example;
              expect(body).toEqual({ id: expect.any(String) });
              expect(second[0].evidence.example).toEqual(body);
              expect(first[1].evidence.example).toEqual(body);
              return body;
            }
          );
          // Read each authored side independently of the evidence and its message.
          const schemaAt = (sha: string) => {
            if (row.representation === 'referenced JSON')
              return parse(acme.git('show', sha + ':' + shared));
            const doc = parse(acme.git('show', sha + ':' + source));
            return doc.paths['/orders'].post.responses['201'].content[row.media].schema;
          };
          await Star('The previous schema rejects that object because items is missing', () => {
            expect(Object.hasOwn(body, 'items')).toBe(false);
            const before = schemaAt('main');
            expect(before.required.filter((k: string) => !Object.hasOwn(body, k))).toEqual([
              'items',
            ]);
            expect(before.properties.id.type).toBe(typeof body.id);
          });
          await Star('The proposed schema accepts that object', () => {
            const after = schemaAt('HEAD');
            expect(after.type).toBe('object');
            expect(Object.keys(body)).toEqual(after.required);
            expect(typeof body.id).toBe(after.properties.id.type);
          });
          await But('the finding makes no claim about a running service', () => {
            expect(first[0].evidence).toEqual({
              ...evidence,
              mediaType: row.media,
              level: 'demonstrated',
              example: body,
            });
            expect(first[0].message).not.toMatch(/deployed|observed|checkout|runtime/i);
          });
        });
      }

      test(
        ...Scenario('A major changeset covers the bump while strict review still fails'),
        async ({ acme, Given, And, When, Then, But }) => {
          await Given(removed, () => omit(acme));
          await And('records a major changeset for Orders', () =>
            propose(acme.dir, 'orders.md', { [orders]: 'major' }, 'Allow Orders without items')
          );
          const { review } = await When(reviewMerge, () => check(acme));
          await Then('the version decision is covered', () =>
            expect(review.decisions[orders].status).toBe('covered')
          );
          await But('strict compatibility still fails with a demonstrated response change', () => {
            expect(review.decisions[orders].gateFailed).toBe(true);
            expect(review.findings[0].evidence.level).toBe('demonstrated');
          });
        }
      );
    });

    Rule('A change to one required list alone cannot establish that an omission is allowed', () => {
      for (const example of Examples('Withhold the example when <constraint>')) {
        test(...example, async ({ acme, row, Given, And, When, Then, But }) => {
          await Given(removed, () => omit(acme));
          await And(row.constraint, () =>
            edit(acme, 'inline JSON', (schema) => {
              if (row.constraint === pattern)
                expect(schema.properties.id.pattern).toContain('private-order');
              else if (row.constraint === 'an allOf branch still requires items')
                schema.allOf = [{ required: ['items'] }];
              else schema.properties.id.maxLength = 0;
            })
          );
          const { review } = await When(reviewMerge, () => check(acme));
          const finding = review.findings.find(
            (f: { category: string }) => f.category === 'required-removed'
          );
          await Then(
            'the report identifies a detected removal of items from the required list',
            () =>
              expect(finding.evidence).toEqual({ ...evidence, mediaType: json, level: 'detected' })
          );
          await But('it supplies no example or claim that the response can omit items', () => {
            expect(finding.evidence).not.toHaveProperty('example');
            expect(finding.message).not.toMatch(/optional|can.*without|private-order/);
          });
          await And('strict review keeps the original breaking verdict', () =>
            expect(review.decisions[orders].gateFailed).toBe(true)
          );
        });
      }

      test(
        ...Scenario('Restoring the guarantee clears the finding'),
        async ({ acme, Given, And, When, Then }) => {
          await Given(removed, () => omit(acme));
          await And('restores the original requirement before review', () => {
            acme.commit('Relax items');
            acme.git('restore', '--source=main', source);
          });
          const { review } = await When(reviewMerge, () => check(acme));
          await Then('neither comparison reports a change or a counterexample', () => {
            expect(review.pr.results).toEqual([]);
            expect(review.cumulative.results).toEqual([]);
            expect(review.findings ?? []).toEqual([]);
          });
        }
      );
    });
  }
);
