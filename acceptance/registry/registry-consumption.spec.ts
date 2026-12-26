import { test as base, commit, machine, success, failure } from './lab.js';
import { Feature } from '../mapper/mapper.js';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { payments, put, scoped, seed, snapshot, source } from './packages.js';
import { archiveRead, writes } from './verdaccio.js';

const diagnostics: Record<string, RegExp> = {
  'a tarball inconsistent with registry integrity': /integrity|sha512/i,
  'modified schema bytes with the old hashes': /hash|digest|checksum|sha256/i,
  'a missing transitive reference': /Currency.yaml|unresolved reference/i,
  'an unlisted executable file': /unexpected.sh|unlisted|executable|scripts/i,
  'an archive entry escaping the package root': /escape|traversal|unsafe path|outside|\.\.\//i,
  'a link targeting a file outside the package': /link|outside/i,
  'contents exceeding the approved size limit': /size|limit|large/i,
  'an unsupported format version': /formatVersion|unsupported format|99\.0\.0/i,
};

Feature(
  base,
  'acceptance/features/registry-consumption.feature',
  ({ test, Background, Scenario, Examples }) => {
    Background(async ({ Given, And, lab }) => {
      await Given(
        'registry A is an isolated npm registry with independently prepared package versions',
        async () => {
          await lab.start();
        }
      );
      await And(
        'Reporting has package read access only and no producer checkout or Contractual project',
        async () => {
          expect(readdirSync(lab.consumer)).toEqual([]);
          put(lab.consumer, 'notes.txt', 'unrelated local work');
        }
      );
      await And(
        "I observe requests to A and protect a copy of Reporting's files and credentials",
        async () => {
          lab.saveReader();
        }
      );
    });

    test(
      ...Scenario('Ask what this registry can enumerate'),
      async ({ Given, When, Then, And, lab }) => {
        await Given('A has a marked Payments package and an ordinary npm package', async () => {
          await seed(lab.registry, '2.4.0');
          await seed(lab.registry, '1.0.0', 'ordinary');
        });
        await When('Reporting runs "contractual registry list"', async () => {
          await lab.command(lab.consumer, lab.reader, 'registry', 'list');
        });
        await Then(
          'the result describes the actual inventory coverage available at A',
          async () => {
            const result = machine(lab.report);
            expect(['unsupported', 'partial', 'complete']).toContain(result.coverage);
            expect(result.registry).toBe(lab.registry.url);
            if (result.coverage === 'complete')
              expect(result.packages.map((p: { name: string }) => p.name)).toContain(scoped());
          }
        );
        await And(
          'an unsupported inventory is identified explicitly and cannot count as an empty list',
          async () => {
            const result = machine(lab.report);
            if (result.coverage === 'unsupported')
              expect(result).not.toMatchObject({ packages: [], complete: true });
            else
              expect(
                lab.last.hits.filter((h) => h.method === 'GET' && h.status === 200).length
              ).toBeGreaterThan(0);
          }
        );
        await And(
          'any confirmed Payments result includes the scoped name, type, version, prerelease status and entrypoint',
          async () => {
            const result = machine(lab.report);
            if (!result.packages?.length) expect(result.coverage).toMatch(/unsupported|partial/);
            else
              expect(result.packages).toContainEqual(
                expect.objectContaining({
                  name: scoped(),
                  type: 'openapi',
                  version: '2.4.0',
                  prerelease: false,
                  entrypoint: 'openapi.yaml',
                })
              );
          }
        );
        await And(
          'any available authorized source and history link or history are reported',
          async () => {
            const result = machine(lab.report);
            if (!result.packages?.length) expect(result.coverage).toMatch(/unsupported|partial/);
            else {
              expect(result.packages[0].source.repository).toBe('acme/contracts');
              expect(result.packages[0].history ?? result.packages[0].historyUrl).toBeTruthy();
            }
          }
        );
        await And('the ordinary package does not appear as a verified contract', async () => {
          expect(machine(lab.report).packages ?? []).not.toContainEqual(
            expect.objectContaining({ name: scoped('ordinary') })
          );
        });
        await And(
          'the evidence identifies the provider and leaves unexercised capabilities unverified',
          async () => {
            const result = machine(lab.report);
            expect(result.provider).toMatch(/verdaccio|npm/i);
            expect(result.capabilities?.githubInventory).not.toBe(true);
            expect(writes(lab.last.hits)).toEqual([]);
            lab.protected();
          }
        );
      }
    );

    test(
      ...Scenario('A known version remains accessible without a provider inventory session'),
      async ({ Given, And, When, Then, lab }) => {
        await Given('Reporting has no GitHub API credentials or inventory session', async () => {
          expect(Object.keys(lab.reader).filter((k) => /github|^gh_/i.test(k))).toEqual([]);
        });
        await And('@acme/payments-api at A has versions 2.4.0 and 3.0.0', async () => {
          await seed(lab.registry, '2.4.0');
          await seed(lab.registry, '3.0.0');
        });
        await When(
          'Reporting runs "contractual registry inspect" for @acme/payments-api at 2.4.0',
          async () => {
            await lab.command(lab.consumer, lab.reader, 'registry', 'inspect', scoped() + '@2.4.0');
          }
        );
        await Then('A records a read of the exact requested artifact', async () => {
          expect(
            lab.last.hits.some((h) => h.actor === 'reader' && archiveRead(h, payments, '2.4.0')),
            lab.report.stderr
          ).toBe(true);
        });
        await And('the result identifies Payments 2.4.0 and its verified entrypoint', async () => {
          expect(success(lab.report)).toMatchObject({
            name: scoped(),
            version: '2.4.0',
            contract: payments,
            entrypoint: 'openapi.yaml',
            verified: true,
          });
        });
        await And(
          'the embedded source commit is declared provenance without an independent Git check',
          async () => {
            expect(success(lab.report).source).toMatchObject({
              commit: 'b'.repeat(40),
              verified: false,
            });
          }
        );
        await And(
          'no credentials appear in the output and no project or dependency files are written',
          async () => {
            lab.protected();
          }
        );
      }
    );

    test(
      ...Scenario('An inventory session does not unlock a restricted archive'),
      async ({ Given, And, When, Then, lab }) => {
        await Given('a restricted package at A is visible to an inventory account', async () => {
          await seed(lab.registry, '2.4.0');
          expect((await lab.registry.direct('/@acme%2fpayments-api', 'reader')).status).toBe(200);
        });
        await And('the supplied npm identity has no package read permission', async () => {
          lab.reader = lab.registry.env('denied');
          lab.saveReader();
        });
        await When('Reporting inspects that known package version', async () => {
          await lab.command(lab.consumer, lab.reader, 'registry', 'inspect', scoped() + '@2.4.0');
        });
        await Then(
          'inspection fails without claiming absence or successful verification',
          async () => {
            const result = failure(lab.report, /denied|forbidden|permission|403|401/i);
            expect(result.verified).not.toBe(true);
            expect(lab.report.stdout).not.toMatch(/not found|absent/i);
            expect(lab.last.hits.some((h) => h.status === 403 || h.status === 401)).toBe(true);
          }
        );
        await And(
          'the command neither switches identities nor exposes credentials in its output',
          async () => {
            expect(lab.last.hits.every((h) => h.actor === 'denied')).toBe(true);
            lab.protected();
          }
        );
      }
    );

    for (const example of Examples('Reverse the comparison of two exact versions')) {
      test(...example, async ({ Given, And, When, Then, row, lab }) => {
        await Given(
          'version 2.4.0 of @acme/payments-api contains GET /legacy-payments',
          async () => {
            await seed(lab.registry, '2.4.0');
          }
        );
        await And(
          'version 3.0.0 differs structurally only by removing that operation',
          async () => {
            await seed(lab.registry, '3.0.0');
          }
        );
        await And('unrelated local edits disagree with both published versions', async () => {
          put(lab.consumer, 'openapi.yaml', 'openapi: 3.0.3\npaths: {/local: {}}\n');
          lab.saveReader();
        });
        await When(
          `Reporting runs "contractual registry diff" from "${row.old}" to "${row.new}" of @acme/payments-api`,
          async () => {
            const old = row.old;
            const next = row.new;

            lab.version = old;
            await lab.command(
              lab.consumer,
              lab.reader,
              'registry',
              'diff',
              scoped(),
              '--from',
              old,
              '--to',
              next
            );
          }
        );
        await Then(
          `the result names "${row.old}" as the starting version and "${row.new}" as the ending version`,
          async () => {
            const old = row.old;
            const next = row.new;

            expect(success(lab.report)).toMatchObject({ from: old, to: next });
          }
        );
        await And(
          `GET /legacy-payments is "${row.change}" with classification "${row.classification}" and suggested bump "${row.bump}"`,
          async () => {
            const change = row.change;
            const classification = row.classification;
            const bump = row.bump;

            const result = success(lab.report);
            expect(result.findings).toMatchObject([
              { method: 'GET', path: '/legacy-payments', change, classification },
            ]);
            expect(result.suggestedBump).toBe(bump);
          }
        );
        await And('neither local edits nor default registry tags affect the result', async () => {
          for (const version of ['2.4.0', '3.0.0'])
            expect(lab.last.hits.some((h) => archiveRead(h, payments, version))).toBe(true);
          expect(lab.report.stdout).not.toContain('/local');
          lab.protected();
        });
        await When(
          'an independent checkout compares the same resolved schema trees at exact Git revisions in that direction with the same policy',
          async () => {
            source(lab.producer, payments, lab.version);
            const base = commit(lab.producer, 'Starting tree');
            source(lab.producer, payments, lab.version === '2.4.0' ? '3.0.0' : '2.4.0');
            commit(lab.producer, 'Ending tree');
            await lab.command(
              lab.producer,
              lab.registry.env('reader'),
              'contract',
              'diff',
              payments,
              '--since',
              base
            );
          }
        );
        await Then(
          'structural findings and classifications agree even if source locations and provenance differ',
          async () => {
            const normalized = (result: ReturnType<typeof success>) =>
              result.findings.map(
                ({ method, path, classification, change, code }: Record<string, string>) => ({
                  method,
                  path,
                  classification,
                  change,
                  code,
                })
              );
            expect(normalized(success(lab.report))).toEqual(normalized(success(lab.prior.result)));
            expect(success(lab.report).suggestedBump).toBe(success(lab.prior.result).suggestedBump);
          }
        );
      });
    }

    test(
      ...Scenario('A missing comparison target cannot fall back to a nearby version'),
      async ({ Given, When, Then, And, lab }) => {
        await Given('A has Payments 2.4.0 and 3.0.0 but no 2.9.9', async () => {
          await seed(lab.registry, '2.4.0');
          await seed(lab.registry, '3.0.0');
        });
        await When(
          'Reporting requests a registry diff of Payments from 2.4.0 to 2.9.9',
          async () => {
            await lab.command(
              lab.consumer,
              lab.reader,
              'registry',
              'diff',
              scoped(),
              '--from',
              '2.4.0',
              '--to',
              '2.9.9'
            );
          }
        );
        await Then('the command fails identifying the unavailable 2.9.9 version', async () => {
          failure(lab.report, /2\.9\.9/);
          expect(lab.last.hits.some((h) => h.path.includes(payments))).toBe(true);
        });
        await And('the result contains no successful compatibility verdict', async () => {
          const result = machine(lab.report);
          expect(result.compatible).toBeUndefined();
          expect(result.suggestedBump).toBeUndefined();
        });
      }
    );

    for (const example of Examples('Inspect a damaged or unsafe archive without executing it')) {
      test(...example, async ({ Given, And, When, Then, row, lab }) => {
        await Given(`a real npm download from A presents "${row.fault}"`, async () => {
          const fault = row.fault;

          lab.fault = fault;
          await seed(lab.registry, '2.4.0', payments, fault);
          if (fault === 'a tarball inconsistent with registry integrity')
            lab.registry.after = async (hit, body) => {
              if (archiveRead(hit, payments, '2.4.0')) {
                lab.observed = true;
                return Buffer.concat([body, Buffer.from('unauthorized')]);
              }
            };
        });
        await And(
          'an independent sentinel detects any package code execution or write outside the inspection workspace',
          async () => {
            delete lab.reader.npm_config_ignore_scripts;
            lab.original = snapshot(lab.root);
          }
        );
        await When('Reporting inspects that exact version by its registry identity', async () => {
          await lab.command(lab.consumer, lab.reader, 'registry', 'inspect', scoped() + '@2.4.0');
        });
        await Then(
          'inspection fails with the relevant integrity, format or safety diagnostic',
          async () => {
            failure(lab.report, diagnostics[lab.fault]);
            expect(lab.last.hits.some((h) => archiveRead(h, payments, '2.4.0'))).toBe(true);
            if (lab.fault === 'a tarball inconsistent with registry integrity')
              expect(lab.observed).toBe(true);
          }
        );
        await And('no package code executes and no unexpected files appear', async () => {
          expect(existsSync(join(lab.reader.HOME!, 'executed'))).toBe(false);
          expect(readFileSync(lab.sentinel, 'utf8')).toBe('outside approved inputs\n');
          const files = snapshot(lab.root);
          for (const path of Object.keys(files).filter((p) => !(p in lab.original)))
            expect(path).toMatch(
              /^(witness-[^/]+$|home-[^/]+\/(git.trace|cache\/(?:_logs|_cacache)\b))/
            );
        });
        await And("Reporting's original files and credentials remain unchanged", async () => {
          lab.protected();
        });
      });
    }
  }
);
