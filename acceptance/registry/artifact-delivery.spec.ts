import { test as base, commit, failure, git, state, success, type Lab } from './lab.js';
import { Feature } from '../mapper/mapper.js';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { appendFileSync, existsSync, readFileSync, readdirSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { absent, approved, cleaned, j4, j4Consumer, original } from './delivery.js';
import {
  contractPath,
  json,
  manifest,
  npm,
  offline,
  payments,
  put,
  sha,
  snapshot,
  source,
} from './packages.js';
import { writes } from './verdaccio.js';

async function hideNodeAndNpm(lab: Lab) {
  lab.reader = lab.registry.env('reader', ['git']);
  expect(readdirSync(lab.reader.PATH!)).toEqual(['git']);
}

async function exportPayments(lab: Lab) {
  await lab.command(
    lab.producer,
    lab.reader,
    'package',
    'export',
    payments,
    '--output',
    lab.checkout
  );
}

Feature(base, 'acceptance/features/artifact-delivery.feature', ({ test, Scenario, Examples }) => {
  test(
    ...Scenario('Preview an uncommitted Payments edit'),
    async ({ Given, And, When, Then, lab }) => {
      await Given(
        'Payments has an npm manifest and an uncommitted edit to components/Money.yaml',
        async () => {
          await lab.start();
          const root = source(lab.producer, payments, '2.4.0');
          commit(lab.producer, 'Record the original schema');
          appendFileSync(join(root, 'components/Money.yaml'), 'description: edited money\n');
          lab.before = state(lab.producer, lab.remote);
          lab.checkout = join(lab.root, 'preview');
        }
      );
      await And('neither Node nor npm is available to the native CLI', () => hideNodeAndNpm(lab));
      await When('I run contractual package export for Payments', () => exportPayments(lab));
      await Then(
        'the exported directory contains the edited Money bytes and openapi.yaml at its root',
        async () => {
          expect(lab.report.code, lab.report.stderr).toBe(0);
          for (const file of ['components/Money.yaml', 'openapi.yaml'])
            expect(readFileSync(join(lab.checkout, file))).toEqual(
              readFileSync(join(lab.producer, contractPath(), file))
            );
        }
      );
      await And('the entrypoint resolves offline with its nested dependencies', async () => {
        offline(lab.checkout);
      });
      await And(
        'contractual.json and the README identify a local preview without an approved SHA or release ID',
        async () => {
          const artifact = json(lab.checkout, 'contractual.json');
          expect(JSON.stringify(artifact.source)).toContain('workspace');
          expect(artifact.source.commit).toBeUndefined();
          expect(artifact.source.releaseId).toBeUndefined();
          const guide = readFileSync(join(lab.checkout, 'README.md'), 'utf8');
          expect(guide).toMatch(/preview|workspace/i);
          expect(guide).not.toMatch(/[0-9a-f]{40}\b|[0-9a-f]{7}-\w+-\w+-\w+/);
        }
      );
      await And(
        'the source tree outside the export destination and Git refs are unchanged',
        async () => {
          expect(state(lab.producer, lab.remote)).toEqual(lab.before);
        }
      );
      await And('no permanent dist directory, watcher or registry write is created', async () => {
        expect(existsSync(join(lab.producer, 'dist'))).toBe(false);
        const before = snapshot(lab.checkout);
        appendFileSync(
          join(lab.producer, contractPath(), 'components/Money.yaml'),
          '# later edit\n'
        );
        expect(snapshot(lab.checkout)).toEqual(before);
        expect(lab.requests).toHaveLength(0);
      });
    }
  );

  test(
    ...Scenario('Trace a missing source file during offline export'),
    async ({ Given, And, When, Then, lab }) => {
      await Given(
        'Payments openapi.yaml references components/Money.yaml which references ../common/Currency.yaml',
        async () => {
          await lab.start();
          offline(source(lab.producer, payments, '2.4.0'));
          commit(lab.producer, 'Complete Payments schema');
          lab.checkout = join(lab.root, 'preview');
        }
      );
      await And('common/Currency.yaml is missing from the workspace', async () => {
        rmSync(join(lab.producer, contractPath(), 'common/Currency.yaml'));
        lab.before = state(lab.producer, lab.remote);
      });
      await And('neither Node nor npm is available to the native CLI', () => hideNodeAndNpm(lab));
      await When('I run contractual package export for Payments', () => exportPayments(lab));
      await Then(
        'export fails with the reference chain from openapi.yaml through components/Money.yaml to common/Currency.yaml',
        async () => {
          const report = failure(lab.report, /common\/Currency\.yaml/);
          expect(report).toMatchObject({ command: 'package export', success: false });
          expect(lab.report.stderr).toMatch(
            /openapi\.yaml[\s\S]*components\/Money\.yaml[\s\S]*common\/Currency\.yaml/
          );
          expect(lab.report.stderr).toMatch(
            /missing|unresolved|not found|cannot resolve|no such file/i
          );
        }
      );
      await And(
        'export makes no registry request and leaves the source and Git refs unchanged',
        async () => {
          expect(lab.requests).toHaveLength(0);
          expect(state(lab.producer, lab.remote)).toEqual(lab.before);
        }
      );
    }
  );

  test(
    ...Scenario('Reject an npm file selection that omits a required schema'),
    async ({ Given, And, When, Then, lab }) => {
      await Given(
        'a valid Git approval for @acme/payments-api@2.4.0 at registry A with all referenced files present',
        async () => {
          await lab.start();
          lab.approve(
            { [payments]: '2.4.0' },
            {
              extra: {
                files: [
                  'openapi.yaml',
                  'components/Money.yaml',
                  'docs/usage.md',
                  'LICENSE',
                  'contractual.json',
                  'README.md',
                ],
              },
            }
          );
          lab.checkout = lab.clone();
          expect(git(lab.checkout, 'rev-parse', 'HEAD')).toBe(lab.r1.commit);
          expect(git(lab.remote, 'rev-parse', 'refs/tags/' + lab.r1.id)).toBe(lab.r1.commit);
          expect(lab.r1.members[0].npm).toEqual({
            name: '@acme/payments-api',
            registry: lab.registry.url,
          });
          offline(join(lab.checkout, contractPath()));
        }
      );
      await And(
        'the approved npm files selection excludes only the required common/Currency.yaml',
        async () => {
          const { files } = json(join(lab.checkout, contractPath()));
          const omitted = lab.r1.members[0].files.filter(({ path }) => !files.includes(path));
          expect(omitted.map(({ path }) => path)).toEqual(['common/Currency.yaml']);
        }
      );
      await And(
        'the publisher is authenticated with write access to A and the version is absent',
        async () => {
          expect(await npm(lab.checkout, lab.publisher, 'whoami')).toBe('publisher');
          expect((await lab.registry.direct('/@acme%2fpayments-api', 'publisher')).status).toBe(
            404
          );
          await absent(lab, payments, '2.4.0');
        }
      );
      await When('I run contractual release publish for that Payments approval', async () => {
        await lab.publish(lab.r1, lab.checkout, lab.publisher);
      });
      await Then(
        'publication fails because the npm files selection omits common/Currency.yaml',
        async () => {
          const report = failure(lab.report, /common\/Currency\.yaml/);
          expect(report).toMatchObject({ command: 'release publish', success: false });
          const diagnostic = lab.report.stderr
            .split(/\r?\n/)
            .find(
              (line) =>
                line.includes('common/Currency.yaml') &&
                /\bfiles\b|\bselection\b/i.test(line) &&
                /omit|exclud|not (?:included|selected|covered)|does not include|must include|missing from/i.test(
                  line
                )
            );
          expect(diagnostic, lab.report.stderr).toBeDefined();
        }
      );
      await And('the registry receives no upload request', async () => {
        expect(writes(lab.requests)).toHaveLength(0);
      });
      await And('the registry has no new package version', async () => {
        await absent(lab, payments, '2.4.0');
      });
    }
  );

  test(
    ...Scenario('Inspect the Payments archive from the two-package J4 journey'),
    async ({ Given, And, When, Then, journey }) => {
      await Given(
        'the isolated J4 journey provides the publication and installation evidence for Payments and Orders',
        async () => {
          await j4(journey, 'install');
        }
      );
      await And('Payments includes a mapped usage guide and a license', async () => {
        const j = journey;

        expect(j.r1.members[0].files.map((f) => f.path)).toEqual(
          expect.arrayContaining(['docs/usage.md', 'LICENSE'])
        );
      });
      await And(
        'Checkout has package read access only, with no access to the producer repository',
        async () => {
          const j = journey;

          expect(
            j.requests.some(
              (h) => h.actor === 'reader' && h.path.endsWith('payments-api-2.4.0.tgz')
            )
          ).toBe(true);
          expect(existsSync(join(j.original.checkout, '.git'))).toBe(false);
        }
      );
      await When(
        'I inspect @acme/payments-api@2.4.0 from that run without another publication or installation',
        async () => {
          const j = journey;

          expect(j.attempts).toHaveLength(3);
          expect(j.archive.length).toBeGreaterThan(0);
        }
      );
      await Then(
        'the npm pack archive, the submitted bytes and the downloaded archive are identical',
        async () => {
          const j = journey;

          expect(j.packed.equals(j.submitted)).toBe(true);
          expect(j.submitted.equals(j.archive)).toBe(true);
        }
      );
      await And(
        'independent registry integrity verification succeeds for the complete archive',
        async () => {
          const j = journey;

          expect('sha512-' + createHash('sha512').update(j.packed).digest('base64')).toBe(
            j.integrity
          );
        }
      );
      await And('the Payments package contains exactly these files', async (table) => {
        const j = journey;

        const expected = table
          .rows()
          .map((r) => r[0])
          .sort();
        const names = execFileSync('tar', ['-tzf', '-'], { input: j.archive, encoding: 'utf8' })
          .trim()
          .split('\n')
          .sort();
        expect(names).toEqual(expected.map((name) => 'package/' + name));
        const dir = j4Consumer(j);
        expect(
          Object.entries(snapshot(dir))
            .filter(([, v]) => !v.endsWith('dir'))
            .map(([p]) => p)
        ).toEqual(expected);
        approved(dir, j.r1, payments);
        expect(json(dir)).toMatchObject(
          JSON.parse(original(j.r1, payments, 'package.json').toString())
        );
      });
      await And(
        'contractual.json has the approved file inventory, independently verified file hashes and reviewed digest',
        async () => {
          const j = journey;

          const dir = j4Consumer(j);
          const artifact = json(dir, 'contractual.json');
          expect(artifact.files).toEqual(j.r1.members[0].files);
          for (const item of artifact.files)
            expect(sha(readFileSync(join(dir, item.path)))).toBe(item.sha256);
          expect(artifact.integrity).toBe(j.r1.members[0].digest);
        }
      );
      await And(
        'its provenance matches the producer, contract path, full approval commit and release ID in Git',
        async () => {
          const j = journey;

          expect(json(j4Consumer(j), 'contractual.json').source).toEqual(
            manifest(j.r1, payments).source
          );
          expect(git(j.remote, 'rev-parse', 'refs/tags/' + j.r1.id)).toBe(j.r1.commit);
        }
      );
      await And('contractual.json has no distribution field', async () => {
        const j = journey;

        expect(json(j4Consumer(j), 'contractual.json')).not.toHaveProperty('distribution');
      });
      await And(
        'the npm contractual marker has exactly formatVersion, type, contract and entrypoint matching contractual.json',
        async () => {
          const j = journey;

          const { formatVersion, type, contract, entrypoint } = json(
            j4Consumer(j),
            'contractual.json'
          );
          expect(json(j4Consumer(j)).contractual).toEqual({
            formatVersion,
            type,
            contract,
            entrypoint,
          });
        }
      );
      await And(
        'both format versions are the string "0.1.0" independently of the package version "2.4.0"',
        async () => {
          const j = journey;

          const dir = j4Consumer(j);
          expect([
            json(dir, 'contractual.json').formatVersion,
            json(dir).contractual.formatVersion,
            json(dir).version,
          ]).toEqual(['0.1.0', '0.1.0', '2.4.0']);
        }
      );
      await And(
        'an independent reader resolves every installed Payments reference offline without Contractual',
        async () => {
          const j = journey;

          offline(j4Consumer(j));
        }
      );
      await And('the completed publisher has cleaned up its temporary staging files', async () => {
        const j = journey;

        cleaned(j.last, payments);
      });
    }
  );

  for (const example of Examples('Block a substituted input before it can reach a consumer')) {
    test(...example, async ({ Given, And, When, Then, row, lab }) => {
      await Given(
        'the approved Payments files and a separate unapproved sentinel file',
        async () => {
          await lab.start();
          lab.approve({ [payments]: '2.4.0' });
        }
      );
      await And(`the real packaging attempt encounters "${row.substitution}"`, async () => {
        const fault = row.substitution;

        lab.fault = fault;
      });
      await When('publication checks the staged contents and packed archive', async () => {
        await lab.publish(lab.r1, lab.producer);
      });
      await Then('no unapproved bytes reach a registry or download', async () => {
        expect(existsSync(join(lab.last.evidence, 'injected')), lab.report.stderr).toBe(true);
        expect(readFileSync(join(lab.last.evidence, 'injected'), 'utf8')).toBe(lab.fault);
        expect(writes(lab.requests)).toHaveLength(0);
        await absent(lab, payments, '2.4.0');
      });
      await And('the CLI reports the mismatch or unsafe path', async () => {
        failure(lab.report, /mismatch|unsafe|changed|digest|link|missing|unexpected/i);
      });
      await And(
        'the sentinel and approved files are unchanged and temporary staging is cleaned up',
        async () => {
          expect(readFileSync(lab.sentinel, 'utf8')).toBe('outside approved inputs\n');
          expect(state(lab.producer, lab.remote)).toEqual(lab.before);
          cleaned(lab.last, payments);
        }
      );
    });
  }

  test(
    ...Scenario('Transfer the verified archive between isolated local workspaces'),
    async ({ Given, And, When, Then, lab, journey }) => {
      await Given(
        'a real local handoff is available or this checkpoint remains unverified pending hosted qualification',
        async () => {
          const receiver = process.env.CONTRACTUAL_NATIVE_HANDOFF ?? process.env.CONTRACTUAL_NATIVE_CLI;
          if (!receiver || !existsSync(receiver))
            throw Error(
              'Unverified H1: no local handoff receiver. Hosted qualification is pending.'
            );
          lab.original = { receiver };
        }
      );
      await And(
        'the isolated J4 journey provides the verified Payments archive for transfer',
        async () => {
          const j = journey;

          await j4(j, 'install');
          const file = success(j.last.result).releases[0].contracts.find(
            (c: { name: string }) => c.name === payments
          )?.archivePath;
          expect(file, 'H1 requires an archive made available by the publishing job').toBeTruthy();
          lab.archive = readFileSync(file);
          expect(lab.archive.equals(j.archive)).toBe(true);
          lab.original.count = String(writes(j.requests).length);
        }
      );
      await When(
        'the receiving workspace checks the transferred file against the original approval',
        async () => {
          const j = journey;

          const { run } = await import('./packages.js');
          const { isolated } = await import('./verdaccio.js');
          const path = 'payments-api-2.4.0.tgz';
          for (const bytes of [
            lab.archive,
            undefined,
            Buffer.concat([lab.archive, Buffer.from('changed')]),
          ]) {
            const cwd = lab.clone(j.r1);
            if (bytes) put(cwd, path, bytes);
            const env = isolated(lab.root, ['git']);
            const args = process.env.CONTRACTUAL_NATIVE_HANDOFF
              ? []
              : ['release', 'verify', path, '--format', 'json'];
            const result = await run(lab.original.receiver, args, cwd, env);
            lab.attempts.push({ cwd, env, result, hits: [], evidence: path, trace: [] });
          }
        }
      );
      await Then('the intact file is accepted with exactly the verified bytes', async () => {
        const j = journey;

        const intact = lab.attempts[0];
        expect(success(intact.result)).toMatchObject({
          releaseId: j.r1.id,
          commit: j.r1.commit,
          sha256: sha(j.archive),
          accepted: true,
        });
        expect(readFileSync(join(intact.cwd, intact.evidence)).equals(j.archive)).toBe(true);
      });
      await And('an absent or altered copy cannot be used for an attachment', async () => {
        failure(lab.attempts[1].result, /missing|absent|no such file/i);
        failure(lab.attempts[2].result, /mismatch|digest|changed|integrity/i);
      });
      await And('the handoff causes no further registry upload', async () => {
        const j = journey;

        expect(writes(j.requests)).toHaveLength(Number(lab.original.count));
      });
    }
  );
});
