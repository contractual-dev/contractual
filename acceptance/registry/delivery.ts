import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import {
  type Approval,
  consume,
  contractPath,
  download,
  guide,
  installed,
  json,
  manifest,
  offline,
  orders,
  payments,
  scoped,
  sha,
  source,
} from './packages.js';
import { type Attempt, type Lab, commit, git, state, success, test } from './lab.js';
import { accepted, archiveRead, uploads } from './verdaccio.js';

export function original(approval: Approval, name: string, path: string) {
  return execFileSync(
    'git',
    [
      '--git-dir',
      approval.producer,
      'show',
      approval.commit + ':' + contractPath(name) + '/' + path,
    ],
    { env: { PATH: '/usr/bin:/bin', GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null' } }
  );
}
export function approved(dir: string, approval: Approval, name: string) {
  const expected = manifest(approval, name);
  for (const file of expected.files) {
    const data = original(approval, name, file.path === 'docs/usage.md' ? 'guide.md' : file.path);
    expect(sha(readFileSync(join(dir, file.path)))).toEqual(sha(data));
  }
  expect(json(dir, 'contractual.json')).toMatchObject(expected);
  expect(json(dir)).toMatchObject({
    name: scoped(name),
    version: expected.version,
    contractual: {
      contract: name,
      entrypoint: expected.entrypoint,
      type: expected.type,
      formatVersion: '0.1.0',
    },
  });
  expect(readFileSync(join(dir, 'README.md'), 'utf8')).toBe(guide(name, expected.version));
  offline(dir);
}
export function verified(attempt: Attempt, approval: Approval) {
  const report = success(attempt.result);
  for (const m of approval.members) {
    expect(
      attempt.hits.some((h) => archiveRead(h, m.name, m.version)),
      'publisher must read ' + m.name + '@' + m.version
    ).toBe(true);
    expect(report.releases).toContainEqual(
      expect.objectContaining({
        releaseId: approval.id,
        contracts: expect.arrayContaining([
          expect.objectContaining({ name: m.name, version: m.version, verified: true }),
        ]),
      })
    );
  }
}
export async function absent(lab: Lab, name: string, version: string) {
  const result = await lab.registry.direct('/@acme%2f' + name);
  expect([200, 404]).toContain(result.status);
  expect(JSON.parse(result.body.toString()).versions?.[version]).toBeUndefined();
}
export function confirmedAbsentBeforeUpload(lab: Lab, name: string, version: string) {
  const path = '/' + scoped(name);
  const attempts = uploads(lab.last.hits);
  expect(attempts).toHaveLength(1);
  const upload = attempts[0];
  expect(upload).toMatchObject({ path, version });
  // Requests enter the log on arrival. A GET still in flight when the PUT
  // arrived is not evidence of absence, even if it eventually returned 404.
  const index = lab.requests.indexOf(upload);
  expect(
    lab.last.hits.some((hit) => {
      const [target] = hit.path.split('?');
      return (
        hit.method === 'GET' &&
        (target === path || target === path + '/' + version) &&
        hit.status === 404 &&
        hit.replyFinished &&
        hit.completed !== undefined &&
        hit.completed <= index
      );
    }),
    'Expected a completed absence check for ' + scoped(name) + '@' + version + ' before upload'
  ).toBe(true);
}
export function cleaned(attempt: Attempt, name: string) {
  const staging = readFileSync(join(attempt.evidence, name + '.stage'), 'utf8');
  expect(existsSync(staging)).toBe(false);
  expect(readdirSync(attempt.env.TMPDIR!)).toEqual([]);
}
export async function checkDefault(lab: Lab) {
  const consumer = await consume(lab.registry, scoped());
  expect(json(installed(consumer)).version).toBe('3.1.0');
}
export function uploadList(attempt: Attempt) {
  return uploads(attempt.hits)
    .map((h) => h.path + '@' + h.version)
    .sort();
}

// Stop at the boundary requested by the step. A standalone archive check can
// perform all setup itself, while a complete run keeps one J4 set of bytes.
export async function j4(lab: Lab, stage: 'setup' | 'plan' | 'publish' | 'install') {
  // Playwright clears outputDir before each run, but keeps it on worker replacement.
  // Never recreate a lost publication just to turn a later checkpoint green.
  const output = test.info().project.outputDir;
  const marker = join(output, 'j4-publication-started');
  if (!lab.registry) {
    if (existsSync(marker)) {
      throw Error(
        'J4 checkpoint blocked: the previous worker ended after starting publication. Its evidence is unavailable.'
      );
    }
    await lab.start();
    const root = source(lab.producer, payments, '2.4.0');
    rmSync(join(root, 'package.json'));
    const prior = commit(lab.producer, 'Existing Payments in Git');
    git(lab.producer, 'tag', 'payments-api@2.4.0', prior);
    lab.approve({ [payments]: '2.4.0', [orders]: '1.8.2' });
    for (const item of lab.r1.members) await absent(lab, item.name, item.version);
    lab.checkout = lab.clone();
    lab.before = state(lab.checkout, lab.remote);
  }
  if (stage === 'setup') return;
  if (!lab.attempts.length) {
    await lab.command(lab.checkout, lab.reader, 'release', 'inspect', lab.r1.id);
    await lab.command(lab.checkout, lab.reader, 'release', 'plan', lab.r1.id);
  }
  if (stage === 'plan') return;
  if (lab.attempts.length === 2) {
    success(lab.attempts[0].result);
    success(lab.attempts[1].result);
    mkdirSync(output, { recursive: true });
    writeFileSync(marker, lab.r1.id, { flag: 'wx' });
    const attempt = await lab.publish(lab.r1, lab.checkout, lab.publisher);
    success(attempt.result);
    const packed = join(attempt.evidence, payments + '.tgz');
    lab.packed = readFileSync(packed);
    lab.submitted = uploads(attempt.hits).find(
      (h) => h.path === '/' + scoped() && accepted(h)
    )!.upload!;
    const { bytes, integrity } = await download(lab.registry, payments, '2.4.0');
    lab.archive = bytes;
    lab.integrity = integrity;
  }
  if (stage === 'publish') return;
  if (!lab.original?.checkout) {
    const checkout = await consume(lab.registry, scoped() + '@2.4.0', scoped(orders) + '@1.8.2');
    lab.original = { checkout };
  }
}
export function j4Consumer(lab: Lab, name = payments) {
  return installed(lab.original.checkout, name);
}
