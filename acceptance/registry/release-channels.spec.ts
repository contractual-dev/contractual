import { test as base, Lab, failure } from './lab.js';
import { Feature } from '../mapper/mapper.js';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { expect } from '@playwright/test';
import { absent, checkDefault, verified } from './delivery.js';
import {
  consume,
  download,
  installed,
  json,
  manifest,
  payments,
  scoped,
  seed,
  sha,
} from './packages.js';
import { Registry, accepted, archiveRead, uploads, writes, type Actor, type Hit } from './verdaccio.js';

function gate(lab: Lab) {
  let resume!: () => void;
  const wait = new Promise<void>((resolve) => {
    resume = resolve;
  });
  lab.blockers.push(resume);
  return { resume, wait };
}

function versionWrites(hits: Hit[]) {
  return uploads(hits).filter((h) => h.path === '/' + scoped());
}

function readManifest(archive: Buffer) {
  return JSON.parse(
    execFileSync('tar', ['-xOzf', '-', 'package/contractual.json'], {
      input: archive,
      encoding: 'utf8',
    })
  );
}

Feature(base, 'acceptance/features/release-channels.feature', ({ test, Scenario, Examples }) => {
  for (const example of Examples('Two publishers race to upload the same name and version')) {
    test(...example, async ({ Given, And, When, Then, row, lab }) => {
      await Given(
        'two authorized publishers independently confirm @acme/payments-api@3.0.0 is absent',
        async () => {
          await lab.start();
          lab.approve({ [payments]: '3.0.0' });
          for (const actor of ['publisher', 'second'] as const)
            expect((await lab.registry.direct('/@acme%2fpayments-api', actor)).status).toBe(404);
        }
      );
      await And(`their reviewed packages have ${row.identity}`, async () => {
        const identity = row.identity;

        lab.fault = identity;
        if (identity === 'different approved contents')
          lab.approve({ [payments]: '3.0.0' }, { alternative: true });
        if (identity === 'different producers with matching data') {
          lab.fork = new Lab();
          await lab.fork.start(lab.registry);
          lab.fork.approve({ [payments]: '3.0.0' });
          expect(lab.fork.r1.members[0].digest).toBe(lab.r1.members[0].digest);
          expect(lab.fork.remote).not.toEqual(lab.remote);
        }
      });
      await When(
        'I release both CLI processes and record every upload request and accepted write',
        async () => {
          const release = gate(lab);
          const seen = new Set<Actor>();
          lab.registry.after = async (h) => {
            if (h.path.includes(payments) && h.method === 'GET' && h.status === 404 && h.actor) {
              seen.add(h.actor);
              if (seen.size === 2) release.resume();
              await release.wait;
            }
          };
          const other = lab.fork?.r1 ?? lab.r2 ?? lab.r1;
          lab.tasks = [
            lab.publish(lab.r1),
            lab.publish(other, lab.clone(other), lab.registry.env('second')),
          ];
          // A missing CLI exits before either barrier. Release a waiting peer on
          // early exit as well, but do not credit the race without both witnesses.
          await Promise.race(lab.tasks);
          release.resume();
          const results = await Promise.all(lab.tasks);
          expect([...seen].sort(), results.map((a) => a.result.stderr).join('\n')).toEqual([
            'publisher',
            'second',
          ]);
        }
      );
      await Then('exactly one content identity is stored and remains unchanged', async () => {
        const winners = versionWrites(lab.requests).filter(accepted);
        expect(winners).toHaveLength(1);
        const { bytes } = await download(lab.registry, payments, '3.0.0');
        expect(sha(bytes)).toBe(sha(winners[0].upload!));
        lab.archive = bytes;
        const winningApproval =
          winners[0].actor === 'publisher' ? lab.r1 : (lab.fork?.r1 ?? lab.r2 ?? lab.r1);
        expect(readManifest(bytes)).toMatchObject(manifest(winningApproval, payments));
      });
      await And('each publisher verifies the stored version against its own approval', async () => {
        const stored = readManifest(lab.archive);
        const digest = createHash('sha512').update(lab.archive).digest('base64');
        for (const [i, attempt] of (await Promise.all(lab.tasks)).entries()) {
          const approval = i === 0 ? lab.r1 : (lab.fork?.r1 ?? lab.r2 ?? lab.r1);
          const actor = i === 0 ? 'publisher' : 'second';
          expect(
            lab.requests.some(
              (h) => h.actor === actor && archiveRead(h, payments, '3.0.0') && h.digest === digest
            )
          ).toBe(true);
          if (
            stored.source.repository === approval.producer &&
            stored.integrity === approval.members[0].digest
          )
            verified(attempt, approval);
          else failure(attempt.result, /conflict|producer mismatch|different content/i);
        }
      });
      await And(row.result, async () => {
        switch (row.result) {
          case 'both complete after verifying the same package':
            expect(lab.attempts.map((a) => a.result.code)).toEqual([0, 0]);

            break;
          case 'only the matching approval succeeds and the other reports conflict':
          case 'only the matching producer succeeds and the other reports conflict': {
            const kind = row.result.includes('matching producer') ? 'producer' : 'approval';

            expect(lab.attempts.filter((a) => a.result.code === 0)).toHaveLength(1);
            const rejected = lab.attempts.find((a) => a.result.code !== 0)!;
            failure(
              rejected.result,
              kind === 'producer' ? /producer|origin/i : /conflict|content|digest/i
            );

            break;
          }
          default:
            throw new Error('Unknown result: ' + row.result);
        }
      });
      await And(
        'neither publisher deletes, overwrites or bumps the contested version',
        async () => {
          expect(writes(lab.requests).some((h) => h.method === 'DELETE')).toBe(false);
          expect(uploads(lab.requests).every((h) => h.version === '3.0.0')).toBe(true);
          const meta = await lab.registry.direct('/@acme%2fpayments-api');
          expect(Object.keys(JSON.parse(meta.body.toString()).versions)).toEqual(['3.0.0']);
          expect((await download(lab.registry, payments, '3.0.0')).bytes.equals(lab.archive)).toBe(
            true
          );
        }
      );
    });
  }

  test(
    ...Scenario('A delayed update cannot send consumers back to Payments 3.0.0'),
    async ({ Given, And, When, Then, lab }) => {
      await Given(
        'I independently record every change to Payments latest until both publishers exit',
        async () => {
          await lab.start();
          lab.approve({ [payments]: '3.0.0' });
          lab.approve({ [payments]: '3.1.0' });
          expect(lab.registry.latest).toHaveLength(0);
        }
      );
      await And(
        "I hold the older CLI's submitted 3.0.0 update before Verdaccio accepts it",
        async () => {
          const resume = gate(lab),
            paused = gate(lab);
          let inFlight: Hit | undefined;
          lab.registry.before = async (h) => {
            if (!writes([h]).length || !h.path.includes(payments)) return;
            if (
              !lab.held &&
              h.actor === 'publisher' &&
              h.version === '3.0.0' &&
              (h.channel === 'latest' || h.path.endsWith('/latest'))
            ) {
              lab.held = h;
              paused.resume();
              await resume.wait;
            }
            // Fail on overlapping tag writes: reading the registry after both
            // landed could hide a transient rollback. No artificial serialization.
            if (inFlight) throw Error('Concurrent writes made the channel history inconclusive');
            inFlight = h;
          };
          lab.registry.after = async (h) => {
            if (inFlight === h) inFlight = undefined;
          };
          const env = lab.registry.env('publisher');
          env.npm_config_fetch_timeout = '30000';
          const old = lab.publish(lab.r1, lab.clone(), env).finally(() => {
            lab.olderExited = true;
          });
          lab.tasks.push(old);
          const early = await Promise.race([old, paused.wait]);
          if (early)
            throw Error(
              'Publisher exited before submitting the held update: ' + early.result.stderr
            );
          expect(lab.held?.forwarded).toBe(false);
        }
      );
      await When(
        'a second CLI finishes publishing Payments 3.1.0 while the older request is pending',
        async () => {
          const newer = await lab.publish(lab.r2, lab.clone(lab.r2), lab.registry.env('second'));
          verified(newer, lab.r2);
          expect(lab.held?.forwarded).toBe(false);
          expect(lab.olderExited).toBe(false);
        }
      );
      await Then('an ordinary npm install in a clean consumer selects 3.1.0', async () => {
        await checkDefault(lab);
      });
      await When(
        'I release the held request and observe the older publisher resume and finish',
        async () => {
          expect(lab.olderExited).toBe(false);
          expect(lab.held?.disconnected).not.toBe(true);
          lab.blockers[0]();
          const older = await lab.tasks[0];
          expect(lab.held).toMatchObject({ forwarded: true, replyFinished: true, latest: '3.1.0' });
          expect(lab.held!.completed).toBeDefined();
          expect(lab.held!.status).toBeDefined();
          expect(lab.held!.disconnected).not.toBe(true);
          if (older.result.code === 0) verified(older, lab.r1);
          else failure(older.result, /conflict|stale|newer|channel/i);
        }
      );
      await Then(
        'the complete registry history shows latest stayed at 3.1.0 from its first selection onward',
        async () => {
          const history = lab.registry.latest;
          expect(history.length).toBe(
            writes(lab.requests).filter((h) => h.path.includes(payments)).length
          );
          const first = history.indexOf('3.1.0');
          expect(first).toBeGreaterThanOrEqual(0);
          expect(history.length).toBeGreaterThan(first + 1);
          expect(history.slice(first).every((v) => v === '3.1.0')).toBe(true);
        }
      );
      await And('a fresh default install with a new cache selects 3.1.0', async () => {
        await checkDefault(lab);
      });
    }
  );

  test(
    ...Scenario('A beta remains available only by explicit choice'),
    async ({ Given, When, Then, And, lab }) => {
      await Given('Payments 3.1.0 is the stable default', async () => {
        await lab.start(await Registry.start(lab.root, 'stock'));
        await seed(lab.registry, '3.1.0');
        await checkDefault(lab);
      });
      await When('I publish the approved Payments 3.2.0-beta.0 on the beta channel', async () => {
        const beta = lab.approve({ [payments]: '3.2.0-beta.0' });
        const attempt = await lab.publish(beta);
        verified(attempt, beta);
        expect(uploads(attempt.hits).map((h) => h.channel)).toEqual(['beta']);
      });
      await Then('a clean npm install selecting beta resolves to 3.2.0-beta.0', async () => {
        expect(json(installed(await consume(lab.registry, scoped() + '@beta'))).version).toBe(
          '3.2.0-beta.0'
        );
      });
      await And('latest remains at 3.1.0 throughout delivery', async () => {
        expect(lab.registry.latest.length).toBeGreaterThan(1);
        expect(lab.registry.latest.every((v) => v === '3.1.0')).toBe(true);
      });
      await And('a separate clean default install resolves to 3.1.0', async () => {
        await checkDefault(lab);
      });
    }
  );

  test(
    ...Scenario('The registry has no demonstrated protection for a first beta'),
    async ({ Given, And, When, Then, lab }) => {
      await Given('the first approved Payments version is 1.0.0-beta.0', async () => {
        await lab.start(await Registry.start(lab.root, 'stock'));
        lab.approve({ [payments]: '1.0.0-beta.0' });
      });
      await And(
        'this registry has no evidence that default installs exclude it and beta installs select it',
        async () => {
          expect((await lab.registry.direct('/@acme%2fpayments-api')).status).toBe(404);
        }
      );
      await When('I attempt to publish that first version', async () => {
        await lab.publish();
      });
      await Then('publication is blocked before any upload or channel change', async () => {
        failure(
          lab.report,
          /first prerelease|first beta|channel safety|unverified provider|default install/i
        );
        expect(writes(lab.requests)).toHaveLength(0);
        await absent(lab, payments, '1.0.0-beta.0');
      });
    }
  );

  test(
    ...Scenario('A registry without a monotonic latest policy cannot promote a stable version'),
    async ({ Given, And, When, Then, lab }) => {
      await Given('stock Verdaccio serves Payments 3.1.0 as the default', async () => {
        await lab.start(await Registry.start(lab.root, 'stock'));
        await seed(lab.registry, '3.1.0');
        await checkDefault(lab);
      });
      await And('a new approval selects Payments 3.2.0', () => {
        lab.approve({ [payments]: '3.2.0' });
      });
      await When('I plan and attempt this stable publication', async () => {
        await lab.command(lab.producer, lab.reader, 'release', 'plan', lab.r1.id);
        await lab.publish();
      });
      await Then('both commands report the missing channel protection', () => {
        expect(lab.attempts).toHaveLength(2);
        for (const attempt of lab.attempts) {
          failure(attempt.result, /unsafe latest promotion/i);
          expect(
            attempt.hits.some((h) => h.path === '/-/contractual/v1/latest/' + scoped())
          ).toBe(true);
        }
      });
      await And('neither command submits an upload or a tag change', async () => {
        expect(writes(lab.attempts.flatMap((a) => a.hits))).toEqual([]);
        await absent(lab, payments, '3.2.0');
      });
      await And('a clean consumer still installs Payments 3.1.0', async () => {
        await checkDefault(lab);
      });
    }
  );
});
