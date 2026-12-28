import {
  test as base,
  commit,
  failure,
  git,
  invoke,
  state,
  success,
  type Attempt,
  type Lab,
} from './lab.js';
import { Feature } from '../mapper/mapper.js';
import { execFileSync } from 'node:child_process';
import {
  appendFileSync,
  cpSync,
  existsSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
} from 'node:fs';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { expect, test as playwright } from '@playwright/test';
import {
  absent,
  approved,
  checkDefault,
  confirmedAbsentBeforeUpload,
  original,
  verified,
} from './delivery.js';
import {
  consume,
  contractPath,
  download,
  installed,
  json,
  manifest,
  orders,
  payments,
  put,
  run,
  scoped,
  seed,
  sha,
  snapshot,
  source,
} from './packages.js';
import { member } from '../support/approval.js';
import { accepted, archiveRead, uploads, writes, type Hit } from './verdaccio.js';

const orderWrites = (hits: Hit[]) => uploads(hits).filter((h) => h.path === '/' + scoped(orders));

async function independentlyVerify(lab: Lab, name: string) {
  const expected = manifest(lab.r1, name);
  const { bytes } = await download(lab.registry, name, expected.version);
  const unpack = (file: string) =>
    execFileSync('tar', ['-xOzf', '-', 'package/' + file], { input: bytes });
  expect(JSON.parse(unpack('contractual.json').toString())).toMatchObject(expected);
  for (const file of expected.files) {
    const data = original(lab.r1, name, file.path === 'docs/usage.md' ? 'guide.md' : file.path);
    expect(sha(unpack(file.path))).toEqual(sha(data));
  }
  return bytes;
}

// T2 uses the writer's output throughout. The control tree exists only in
// the harness and never supplies a release record or a publisher input.
const record = '.contractual/release.json';

const requests = [
  { name: payments, version: '3.0.0', changeset: '.contractual/changesets/payments.md' },
  { name: orders, version: '1.8.3', changeset: '.contractual/changesets/orders.md' },
];

function checkAssociations(
  lab: Lab,
  contracts: { name: string; sources: { pr: number; commit: string }[] }[]
) {
  expect(contracts).toHaveLength(requests.length);
  for (const { name, version } of requests) {
    const found = contracts.find((item) => item.name === name);
    expect(found).toMatchObject({ name, version });
    expect(found!.sources).toHaveLength(lab.landed[name].length);
    expect(found!.sources).toEqual(expect.arrayContaining(lab.landed[name]));
  }
}

function checkApprovedTree(lab: Lab, dir: string) {
  const sha = lab.r1.commit;
  expect(git(dir, 'rev-parse', sha + '^{tree}')).toBe(lab.proposalTree);
  const bytes = execFileSync('git', ['show', sha + ':' + record], {
    cwd: dir,
    env: { PATH: '/usr/bin:/bin', GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null' },
  });
  expect(bytes.equals(lab.proposalBytes)).toBe(true);
  checkAssociations(lab, JSON.parse(bytes.toString()).contracts);
}

async function approveUnpublishedPair(lab: Lab) {
  for (const m of lab.r1.members) await absent(lab, m.name, m.version);
  expect(git(lab.remote, 'rev-parse', 'refs/tags/' + lab.r1.id)).toBe(lab.r1.commit);
  expect(
    JSON.parse(git(lab.remote, 'show', lab.r1.commit + ':contractual.yaml')).release.github
  ).toBe(false);
}

async function rememberOriginalInputs(lab: Lab) {
  lab.checkout = lab.clone();
  lab.before = state(lab.checkout, lab.remote);
  lab.original = snapshot(lab.publisher.HOME!);
  expect(writes(lab.requests)).toHaveLength(0);
}

async function interruptOrderUpload(lab: Lab, timing: string) {
  lab.fault = timing;
  const interrupt = async () => {
    lab.observed = true;
    // Outlast native npm's configured fetch timeout in both cases. The
    // outcome is uncertain to that client, even after automatic retries.
    await delay(Number(lab.publisher.npm_config_fetch_timeout) + 250);
    return 'drop' as const;
  };
  let first: Hit | undefined;
  lab.registry.before = async (hit) => {
    if (first) return 'drop';
    if (!orderWrites([hit]).length) return;
    first = hit;
    if (timing.startsWith('before')) return interrupt();
  };
  lab.registry.after = async (hit) => {
    if (hit === first && accepted(hit) && timing.startsWith('after')) return interrupt();
  };
}

async function publishFirstApproval(lab: Lab) {
  await lab.publish(lab.r1, lab.checkout, lab.publisher);
  lab.registry.before = undefined;
  lab.registry.after = undefined;
  return lab.last;
}

async function interruptAfterVerifiedPayments(lab: Lab) {
  expect(lab.observed, lab.report.stderr).toBe(true);
  const hits = lab.last.hits;
  const first = hits.indexOf(orderWrites(hits)[0]);
  const write = hits.findIndex((h) => h.upload && h.path === '/' + scoped() && accepted(h));
  expect(write).toBeGreaterThanOrEqual(0);
  const read = hits.slice(write + 1, first).find((h) => archiveRead(h, payments, '3.0.0'));
  expect(read?.completed).toBeLessThanOrEqual(lab.requests.indexOf(hits[first]));
}

async function preventFurtherRequests(lab: Lab) {
  const hits = lab.last.hits;
  const first = hits.indexOf(orderWrites(hits)[0]);
  expect(first).toBeGreaterThan(0);
  expect(hits.slice(first + 1).filter((h) => h.forwarded)).toHaveLength(0);
}

async function expectUncertainOrder(lab: Lab) {
  const report = failure(lab.report, /timed? ?out|ETIMEDOUT|FETCH_ERROR/i);
  expect(report.releases).toMatchObject([
    {
      releaseId: lab.r1.id,
      contracts: expect.arrayContaining([
        expect.objectContaining({ name: payments, version: '3.0.0', verified: true }),
        expect.objectContaining({ name: orders, version: '1.8.3', status: 'unresolved' }),
      ]),
    },
  ]);
}

async function expectNoJournal(lab: Lab) {
  expect(state(lab.checkout, lab.remote)).toEqual(lab.before);
  const home = snapshot(lab.publisher.HOME!);
  for (const file of Object.keys(home).filter((f) => !(f in lab.original)))
    expect(file).toMatch(/^(git.trace$|cache\/(_logs|_cacache|_update-notifier-last-checked)\b)/);
  for (const path of Object.keys(lab.original)) expect(home[path]).toBe(lab.original[path]);
  expect(
    writes(lab.requests).every((h) => h.path.includes(payments) || h.path.includes(orders))
  ).toBe(true);
}

async function approveNewerPayments(lab: Lab) {
  for (const path of [lab.checkout, lab.publisher.HOME!, lab.last.evidence])
    rmSync(path, { recursive: true });
  lab.approve({ [payments]: '3.1.0' });
}

async function publishNewerPayments(lab: Lab) {
  await lab.publish(lab.r2);
}

async function expectOnlyNewerPayments(lab: Lab) {
  verified(lab.last, lab.r2);
  expect(success(lab.report).releases).toMatchObject([
    { releaseId: lab.r2.id, contracts: [{ name: payments, version: '3.1.0' }] },
  ]);
  expect(
    uploads(lab.last.hits)
      .filter(accepted)
      .map((h) => h.version)
  ).toEqual(['3.1.0']);
  lab.packed = (await download(lab.registry, payments, '3.1.0')).bytes;
}

async function expectNoOrderWrites(lab: Lab) {
  expect(writes(lab.last.hits).some((h) => h.path.includes(orders))).toBe(false);
}

async function addLaterChanges(lab: Lab) {
  for (const name of [payments, orders]) {
    put(
      lab.producer,
      '.contractual/changesets/later-' + name + '.md',
      '---\n' + name + ': patch\n---\nLater ' + name + ' changes\n'
    );
    appendFileSync(
      join(lab.producer, contractPath(name), 'components/Money.yaml'),
      'description: later ' + name + '\n'
    );
    commit(lab.producer, 'Later ' + name);
  }
  git(lab.producer, 'push', 'origin', 'main');
}

async function cloneForRetry(lab: Lab) {
  lab.checkout = lab.clone();
  lab.publisher = lab.registry.env('second');
  expect(readdirSync(lab.publisher.npm_config_cache!)).toEqual([]);
  expect(existsSync(lab.attempts[0].cwd)).toBe(false);
  expect(lab.publisher.HOME).not.toBe(lab.attempts[0].env.HOME);
}

async function retryFirstApproval(lab: Lab) {
  lab.before = state(lab.checkout, lab.remote);
  return lab.publish(lab.r1, lab.checkout, lab.publisher);
}

// A refused write is still a submission, even if it lacks a decoded attachment.
// A silent recorder cannot prove that a retry did nothing.
function retryEvidence(hits: Hit[], actor: 'second' | 'publisher' = 'second') {
  for (const { name, version } of requests) {
    if (!hits.some((h) => h.actor === actor && h.forwarded && archiveRead(h, name, version)))
      throw Error('Missing retry evidence for ' + name);
  }
  const submitted = writes(hits);
  return { submitted: submitted.length, accepted: submitted.filter(accepted).length };
}

function requireReadOnlyRetry(hits: Hit[], actor: 'second' | 'publisher' = 'second') {
  const evidence = retryEvidence(hits, actor);
  if (evidence.submitted) throw Error('Unexpected registry submission during retry');
  return evidence;
}

async function expectRegistryReadback(lab: Lab) {
  for (const m of lab.r1.members)
    expect(
      lab.last.hits.some((h) => h.actor === 'second' && archiveRead(h, m.name, m.version))
    ).toBe(true);
}

async function expectVerifiedSuccess(lab: Lab) {
  verified(lab.last, lab.r1);
  expect((await independentlyVerify(lab, payments)).equals(lab.archive)).toBe(true);
  return sha(await independentlyVerify(lab, orders));
}

async function expectRetryPreservedState(lab: Lab) {
  expect(state(lab.checkout, lab.remote)).toEqual(lab.before);
  expect((await download(lab.registry, payments, '3.1.0')).bytes.equals(lab.packed)).toBe(true);
}

async function verifyInstalledPackages(lab: Lab) {
  const cwd = await consume(lab.registry, scoped() + '@3.0.0', scoped(orders) + '@1.8.3');
  for (const m of lab.r1.members) approved(installed(cwd, m.name), lab.r1, m.name);
}

async function verifyDefaultPayments(lab: Lab) {
  await checkDefault(lab);
}

async function repeatPublication(lab: Lab) {
  await lab.publish();
}

async function expectVerifiedRetry(lab: Lab) {
  verified(lab.last, lab.r1);
  expect(requireReadOnlyRetry(lab.last.hits, 'publisher')).toEqual({ submitted: 0, accepted: 0 });
}

// Keep the witness outside every publisher home, checkout and npm cache.
// Only allow-listed scalars leave the lab, never request bodies or credentials.
function phase(attempt: Attempt) {
  const counts = (name: string, version: string) => {
    const sent = writes(attempt.hits).filter((h) => h.path.split('?')[0] === '/' + scoped(name));
    return {
      submitted: sent.length,
      forwarded: sent.filter((h) => h.forwarded).length,
      accepted: sent.filter(accepted).length,
      repliesFinished: sent.filter((h) => h.replyFinished).length,
      statuses: sent.map((h) => h.status ?? null),
      archiveReads: attempt.hits.filter((h) => archiveRead(h, name, version)).length,
    };
  };
  return {
    exit: attempt.result.code,
    payments: counts(payments, '3.0.0'),
    orders: counts(orders, '1.8.3'),
  };
}

async function retainEvidence(
  lab: Lab,
  first: Attempt,
  retry: Attempt,
  firstRead: string,
  retryArchive: string
) {
  const cli = process.env.CONTRACTUAL_NATIVE_CLI!;
  const build = execFileSync('go', ['version', '-m', cli], { encoding: 'utf8' });
  const cliCommit = build.match(/vcs\.revision=([0-9a-f]{40})\b/)?.[1];
  const modified = build.match(/vcs\.modified=(true|false)/)?.[1];
  expect(cliCommit).toBeDefined();
  expect(modified).toBeDefined();
  const timeout = (first.result.stdout + first.result.stderr).match(/timed? ?out|ETIMEDOUT/i)?.[0];
  expect(timeout).toBeDefined();
  const initial = phase(first);
  expect(initial.orders.repliesFinished).toBe(0);
  const id = playwright.info().tags.includes('@T1') ? 'T1' : 'T2';
  const evidence = JSON.stringify({
    id,
    harnessCommit: git(import.meta.dirname, 'rev-parse', 'HEAD'),
    harnessModified: git(import.meta.dirname, 'status', '--porcelain') !== '',
    cliCommit,
    cliModified: modified === 'true',
    cliSha256: sha(readFileSync(cli)),
    initial: { ...initial, timeout, readerOrders: firstRead },
    retry: { ...phase(retry), readerOrders: retryArchive },
    repeat: phase(lab.last),
  });
  lab.redacted(evidence);
  await playwright.info().attach(id + '-registry.json', {
    body: Buffer.from(evidence),
    contentType: 'application/json',
  });
  console.log('Registry evidence ' + evidence);
}

Feature(base, 'acceptance/features/release-recovery.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Orders times out before forwarding the request'),
    async ({ Given, And, When, Then, lab }) => {
      await Given(
        'an independently prepared R1 approves multi-file Payments 3.0.0 and Orders 1.8.3 at registry A',
        async () => {
          await lab.start();
          lab.approve({ [payments]: '3.0.0', [orders]: '1.8.3' });
        }
      );
      await And('both versions are absent, the group tag is valid and GitHub delivery is off', () =>
        approveUnpublishedPair(lab)
      );
      await And(
        "I retain R1's original Git inputs and registry request history outside the publisher's reach",
        () => rememberOriginalInputs(lab)
      );
      await And(
        'I arrange to interrupt the first Orders upload before forwarding the request',
        () => interruptOrderUpload(lab, 'before forwarding the request')
      );
      const first = await When('I run "contractual release publish" for R1', () =>
        publishFirstApproval(lab)
      );
      await And('I interrupt Orders only after Payments has been uploaded and verified', () =>
        interruptAfterVerifiedPayments(lab)
      );
      await And('I block every further registry request from that publisher until it exits', () =>
        preventFurtherRequests(lab)
      );
      await Then(
        'the publisher reports an Orders timeout and fails with Payments verified and Orders unresolved',
        () => expectUncertainOrder(lab)
      );
      await And(
        'the independent history shows Verdaccio received zero Orders uploads',
        async () => {
          const hits = orderWrites(lab.last.hits);
          expect(hits.length).toBeGreaterThan(0);
          expect(hits.filter((h) => h.forwarded)).toHaveLength(0);
        }
      );
      const firstRead = await And(
        'after the publisher exits an authorized reader verifies Payments and confirms Orders is absent with adequate access',
        async () => {
          lab.archive = await independentlyVerify(lab, payments);
          await absent(lab, orders, '1.8.3');
          return 'absent';
        }
      );
      await And(
        'there is no persistent Contractual attempt journal in the workspace, home, cache or remote state',
        () => expectNoJournal(lab)
      );
      await Given('I discard the first workspace and approve only Payments 3.1.0 as R2', () =>
        approveNewerPayments(lab)
      );
      await When('I publish R2 by its explicit ID', () => publishNewerPayments(lab));
      await Then('Payments 3.1.0 is delivered and verified as the only R2 member', () =>
        expectOnlyNewerPayments(lab)
      );
      await And('the publisher makes no attempt to upload Orders or change its channel', () =>
        expectNoOrderWrites(lab)
      );
      await Given('later commits add both unrelated intent and a new changeset for Orders', () =>
        addLaterChanges(lab)
      );
      await And(
        'I prepare a fresh clone, home, npm cache and valid credentials without previous reports',
        () => cloneForRetry(lab)
      );
      await And(
        'the clone has later Orders edits, a distinct staged edit and stale ignored output',
        async () => {
          const file = join(contractPath(orders), 'common/Currency.yaml');
          put(lab.checkout, file, 'type: string\nenum: [GBP]\n');
          git(lab.checkout, 'add', file);
          put(lab.checkout, file, 'type: string\nenum: [JPY]\n');
          put(lab.checkout, 'dist/package.json', { name: scoped(orders), version: '9.9.9' });
          expect(git(lab.checkout, 'status', '--short', '--ignored')).toContain('MM ' + file);
          expect(git(lab.checkout, 'check-ignore', 'dist/package.json')).toBe('dist/package.json');
        }
      );
      const retry = await When('I retry R1 by its explicit ID from that clone', () =>
        retryFirstApproval(lab)
      );
      await Then(
        'registry records show the retry checked Orders at A and confirmed absence before its single upload',
        async () => {
          confirmedAbsentBeforeUpload(lab, orders, '1.8.3');
        }
      );
      await And('the retry reads back both exact R1 versions from A', () =>
        expectRegistryReadback(lab)
      );
      const retryArchive = await And(
        'the CLI reports success only after verifying the producer and approved content for each',
        () => expectVerifiedSuccess(lab)
      );
      await And(
        'the retry makes no Payments upload attempt and exactly one Orders upload attempt',
        async () => {
          expect(retryEvidence(lab.last.hits)).toEqual({ submitted: 1, accepted: 1 });
          expect(orderWrites(lab.last.hits)).toHaveLength(1);
        }
      );
      await And('the registry accepts the single Orders upload during the retry', async () => {
        expect(orderWrites(lab.last.hits).filter(accepted)).toHaveLength(1);
      });
      await And(
        'R2, pending changesets, working files, ignored files, the index and refs are unchanged',
        () => expectRetryPreservedState(lab)
      );
      await And(
        "a clean install of the exact R1 versions matches R1's original files and approved generated content",
        () => verifyInstalledPackages(lab)
      );
      await And('a separate clean default install still selects Payments 3.1.0', () =>
        verifyDefaultPayments(lab)
      );
      await When('another fresh runner publishes R1 again', () => repeatPublication(lab));
      await Then(
        'it reads back and verifies both exact R1 versions successfully without attempting any upload',
        () => expectVerifiedRetry(lab)
      );
      await retainEvidence(lab, first, retry, firstRead, retryArchive);
    }
  );

  test(
    ...Scenario('Orders times out after acceptance but before the reply'),
    async ({ Given, And, When, Then, lab }) => {
      await Given(
        'Payments 2.4.0 has a breaking change with major intent and Orders 1.8.2 has a documentation patch',
        async () => {
          await lab.start();
          const dir = lab.producer;
          const pay = source(dir, payments, '2.4.0');
          const order = source(dir, orders, '1.8.2');
          put(order, 'guide.md', '# Orders\n');
          const docs = { documentation: { 'guide.md': 'docs/usage.md' }, syncVersion: false };
          put(dir, 'contractual.yaml', {
            release: { branch: 'main', tag: true, github: false },
            contracts: { [payments]: { ...docs, license: 'LICENSE' }, [orders]: docs },
          });
          put(dir, '.npmrc', '@acme:registry=' + lab.registry.url + '\n');
          put(dir, record, {
            producer: lab.remote,
            words: 'previous-blue-river',
            contracts: requests.map(({ name }) => member(dir, name, lab.registry.url)),
          });
          const base = commit(dir, 'Previous Acme approval');
          git(dir, 'tag', base.slice(0, 7) + '-previous-blue-river');

          const spec = json(pay, 'openapi.yaml');
          expect(spec.paths['/legacy-payments'].get).toBeDefined();
          delete spec.paths['/legacy-payments'];
          put(pay, 'openapi.yaml', spec);
          put(
            dir,
            requests[0].changeset,
            '---\npayments-api: major\n---\nRetire the legacy endpoint.\n'
          );
          const first = commit(dir, 'Retire legacy payments (#101)');
          appendFileSync(join(dir, requests[0].changeset), 'Use the current Payments endpoint.\n');
          const amendment = commit(dir, 'Amend the Payments migration instructions (#102)');
          put(order, 'guide.md', '# Orders\nRead one order by ID.\n');
          put(
            dir,
            requests[1].changeset,
            '---\norders-api: patch\n---\nCorrect the Orders usage guide.\n'
          );
          const documentation = commit(dir, 'Correct the Orders guide (#103)');
          git(dir, 'push', 'origin', 'main', '--tags');
          lab.landed[payments] = [
            { pr: 101, commit: first },
            { pr: 102, commit: amendment },
          ];
          lab.landed[orders] = [{ pr: 103, commit: documentation }];

          const control = mkdtempSync(join(lab.root, 'expected-'));
          for (const { name, version } of requests) {
            const path = join(control, contractPath(name));
            cpSync(join(dir, contractPath(name)), path, { recursive: true });
            put(path, 'version.json', { version });
            put(path, 'package.json', { ...json(path), version });
            lab.reviewed.push(member(control, name, lab.registry.url));
          }
        }
      );
      await And(
        'the verified source PRs and full landed commits include an amendment to Payments',
        async () => {
          for (const { name, changeset } of requests) {
            const revisions = git(
              lab.remote,
              'log',
              '--reverse',
              '--format=%H',
              'main',
              '--',
              changeset
            ).split('\n');
            expect(revisions).toEqual(lab.landed[name].map((s) => s.commit));
            for (const { commit } of lab.landed[name]) expect(commit).toMatch(/^[a-f0-9]{40}$/);
          }
        }
      );
      await When(
        'I run "contractual changeset plan" and "contractual changeset apply" for those changes',
        async () => {
          const dir = lab.producer;
          git(dir, 'switch', '-c', 'version-contracts');
          const env = lab.registry.env('reader', ['git']);
          const before = state(dir, lab.remote);
          const plan = await invoke(dir, env, 'changeset', 'plan');
          expect(state(dir, lab.remote)).toEqual(before);
          // Provisional attribution input for apply only. Approval and publication
          // authority still come exclusively from Git and isolated registry grants.
          const applied = await run(
            process.env.CONTRACTUAL_NATIVE_CLI!,
            ['changeset', 'apply', '-y'],
            dir,
            { ...env, CONTRACTUAL_VERIFIED_SOURCES: JSON.stringify(lab.landed) }
          );
          expect(applied.code, applied.stderr).toBe(0);
          lab.proposalBytes = readFileSync(join(dir, record));
          const result = success(plan);
          expect(result.contracts).toHaveLength(requests.length);
          for (const { name, version } of requests)
            expect(result.contracts).toContainEqual(expect.objectContaining({ name, version }));
          expect(state(dir, lab.remote).refs).toBe(before.refs);
          expect(git(lab.remote, 'show-ref', '--head')).toBe(before.remote);
          expect(writes(lab.requests)).toHaveLength(0);
        }
      );
      await Then(
        'the proposal records Payments 3.0.0 and Orders 1.8.3 at registry A with the original PR associations',
        async () => {
          const proposal = JSON.parse(lab.proposalBytes.toString());
          expect(proposal.producer).toBe(lab.remote);
          expect(proposal.words).toMatch(/^[a-z]+-[a-z]+-[a-z]+$/);
          checkAssociations(lab, proposal.contracts);
          for (const [index, expected] of lab.reviewed.entries()) {
            const changeset = requests[index].changeset;
            expect(existsSync(join(lab.producer, changeset))).toBe(false);
            expect(member(lab.producer, expected.name, lab.registry.url)).toEqual(expected);
            expect(proposal.contracts).toContainEqual(
              expect.objectContaining({ ...expected, changesets: [changeset] })
            );
          }
        }
      );
      await When(
        'I land the exact proposal and reviewed files on the authorized branch',
        async () => {
          const dir = lab.producer;
          const draft = commit(dir, 'Review the generated proposal');
          lab.proposalTree = git(dir, 'rev-parse', draft + '^{tree}');
          git(dir, 'switch', 'main');
          git(dir, 'merge', '--squash', 'version-contracts');
          const sha = commit(dir, 'Approve the reviewed Payments and Orders versions');
          git(dir, 'push', 'origin', 'main');
          const id = sha.slice(0, 7) + '-' + JSON.parse(lab.proposalBytes.toString()).words;
          lab.approvals.push({ producer: lab.remote, id, commit: sha, members: lab.reviewed });
        }
      );
      await Then(
        'the approval R1 contains the unmodified proposal bytes and reviewed inputs',
        async () => {
          expect(git(lab.remote, 'rev-parse', 'refs/heads/main')).toBe(lab.r1.commit);
          checkApprovedTree(lab, lab.remote);
          for (const item of lab.reviewed) {
            for (const file of item.files) {
              const sourcePath = file.path === 'docs/usage.md' ? 'guide.md' : file.path;
              expect(sha(original(lab.r1, item.name, sourcePath))).toBe(file.sha256);
            }
          }
        }
      );
      await Given('the group tag for R1 points to that full approval commit', async () => {
        git(lab.producer, 'tag', lab.r1.id, lab.r1.commit);
        git(lab.producer, 'push', 'origin', 'refs/tags/' + lab.r1.id);
        expect(git(lab.remote, 'rev-parse', 'refs/tags/' + lab.r1.id)).toBe(lab.r1.commit);
      });
      await And('both approved versions are absent at A and GitHub delivery is off', () =>
        approveUnpublishedPair(lab)
      );
      await And(
        "I retain R1's original Git inputs and registry request history outside the publisher's reach",
        () => rememberOriginalInputs(lab)
      );
      await And(
        'I arrange to interrupt the first Orders upload after acceptance but before the reply',
        () => interruptOrderUpload(lab, 'after acceptance but before the reply')
      );
      const first = await When('I run "contractual release publish" for R1', () =>
        publishFirstApproval(lab)
      );
      await And('I interrupt Orders only after Payments has been uploaded and verified', () =>
        interruptAfterVerifiedPayments(lab)
      );
      await And('I block every further registry request from that publisher until it exits', () =>
        preventFurtherRequests(lab)
      );
      await Then(
        'the publisher reports an Orders timeout and fails with Payments verified and Orders unresolved',
        () => expectUncertainOrder(lab)
      );
      await And(
        'the independent history shows Verdaccio committed Orders once before its acknowledgement was lost',
        async () => {
          const forwarded = orderWrites(lab.last.hits).filter((h) => h.forwarded);
          expect(forwarded).toHaveLength(1);
          expect(accepted(forwarded[0])).toBe(true);
        }
      );
      const firstRead = await And(
        'after the publisher exits an authorized reader verifies Payments and downloads and verifies the exact Orders package',
        async () => {
          lab.archive = await independentlyVerify(lab, payments);
          lab.submitted = await independentlyVerify(lab, orders);
          expect(lab.submitted.equals(orderWrites(lab.last.hits)[0].upload!)).toBe(true);
          return sha(lab.submitted);
        }
      );
      await And(
        'there is no persistent Contractual attempt journal in the workspace, home, cache or remote state',
        () => expectNoJournal(lab)
      );
      await Given('I discard the first workspace and approve only Payments 3.1.0 as R2', () =>
        approveNewerPayments(lab)
      );
      await When('I publish R2 by its explicit ID', () => publishNewerPayments(lab));
      await Then('Payments 3.1.0 is delivered and verified as the only R2 member', () =>
        expectOnlyNewerPayments(lab)
      );
      await And('the publisher makes no attempt to upload Orders or change its channel', () =>
        expectNoOrderWrites(lab)
      );
      await Given('later commits add both unrelated intent and a new changeset for Orders', () =>
        addLaterChanges(lab)
      );
      await And(
        'I prepare a fresh clone, home, npm cache and valid credentials without previous reports',
        () => cloneForRetry(lab)
      );
      await And('the clone has a clean current tree', async () => {
        expect(git(lab.checkout, 'status', '--porcelain')).toBe('');
      });
      const retry = await When('I retry R1 by its explicit ID from that clone', () =>
        retryFirstApproval(lab)
      );
      await Then(
        'registry records show the retry checked Orders at A and found the original R1 delivery',
        async () => {
          expect(lab.last.hits.some((h) => archiveRead(h, orders, '1.8.3'))).toBe(true);
          expect((await independentlyVerify(lab, orders)).equals(lab.submitted)).toBe(true);
        }
      );
      await And('the retry reads back both exact R1 versions from A', () =>
        expectRegistryReadback(lab)
      );
      const retryArchive = await And(
        'the CLI reports success only after verifying the producer and approved content for each',
        () => expectVerifiedSuccess(lab)
      );
      await And(
        'the retry makes no upload attempt for either package, including rejected attempts',
        async () => {
          expect(requireReadOnlyRetry(lab.last.hits)).toEqual({ submitted: 0, accepted: 0 });
        }
      );
      await And('the registry accepts no Orders uploads during the retry', async () => {
        expect(orderWrites(lab.last.hits).filter(accepted)).toHaveLength(0);
      });
      await And(
        'R2, pending changesets, working files, ignored files, the index and refs are unchanged',
        () => expectRetryPreservedState(lab)
      );
      await And(
        "a clean install of the exact R1 versions matches R1's original files and approved generated content",
        () => verifyInstalledPackages(lab)
      );
      await And('a separate clean default install still selects Payments 3.1.0', () =>
        verifyDefaultPayments(lab)
      );
      await When('I inspect R1 from the fresh clone after the retry', async () => {
        expect(json(lab.checkout, record).words).toBe(lab.r2.id.slice(8));
        await lab.command(
          lab.checkout,
          lab.registry.env('reader', ['git']),
          'release',
          'inspect',
          lab.r1.id
        );
      });
      await Then(
        'R1 still identifies the exact applied proposal and each original PR and full landed commit',
        async () => {
          const report = success(lab.report);
          expect(report).toMatchObject({
            releaseId: lab.r1.id,
            approvalSha: lab.r1.commit,
            producer: lab.remote,
          });
          checkAssociations(lab, report.contracts);
          checkApprovedTree(lab, lab.checkout);
          expect(writes(lab.last.hits)).toHaveLength(0);
          expect(state(lab.checkout, lab.remote)).toEqual(lab.before);
        }
      );
      await When('another fresh runner publishes R1 again', () => repeatPublication(lab));
      await Then(
        'it reads back and verifies both exact R1 versions successfully without attempting any upload',
        () => expectVerifiedRetry(lab)
      );
      await retainEvidence(lab, first, retry, firstRead, retryArchive);
    }
  );

  test(
    ...Scenario('Qualify the registry recorder independently of the publisher'),
    async ({ Given, When, Then, And, But, lab }) => {
      const reads = await Given(
        'the retry identity reads both seeded archives through the recorder',
        async () => {
          await lab.start();
          await seed(lab.registry, '3.0.0', payments);
          lab.archive = await seed(lab.registry, '1.8.3', orders);
          const start = lab.requests.length;
          for (const path of [
            '@acme/payments-api/-/payments-api-3.0.0.tgz',
            '@acme/orders-api/-/orders-api-1.8.3.tgz',
          ]) {
            const response = await fetch(lab.registry.url + path, {
              headers: { authorization: lab.registry.auth.get('second')! },
              redirect: 'error',
            });
            expect(response.status).toBe(200);
            await response.arrayBuffer();
          }
          return lab.requests.slice(start);
        }
      );
      await Then('the retry evidence shows zero submissions and zero acceptances', () => {
        expect(reads).toHaveLength(2);
        expect(requireReadOnlyRetry(reads)).toEqual({ submitted: 0, accepted: 0 });
      });
      await But('without both recorded reads the recorder cannot certify a clean retry', () => {
        const readerOnly = reads.map((hit) => ({ ...hit, actor: 'reader' as const }));
        for (const partial of [[], reads.slice(0, 1), reads.slice(1), readerOnly]) {
          expect.soft(() => requireReadOnlyRetry(partial)).toThrow(/missing retry evidence/i);
        }
      });
      const denied = await When(
        'Verdaccio rejects an additional Orders PUT with or without an archive',
        async () => {
          const start = lab.requests.length;
          for (const attached of [false, true]) {
            const response = await fetch(lab.registry.url + '@acme%2forders-api', {
              method: 'PUT',
              headers: {
                authorization: lab.registry.auth.get('denied')!,
                'content-type': 'application/json',
              },
              body: JSON.stringify({
                name: scoped(orders),
                versions: { '1.8.3': { name: scoped(orders), version: '1.8.3' } },
                'dist-tags': { latest: '1.8.3' },
                _attachments: attached
                  ? { 'orders-api-1.8.3.tgz': { data: lab.archive.toString('base64') } }
                  : undefined,
              }),
              redirect: 'error',
            });
            await response.arrayBuffer();
            expect(response.status).toBe(403);
          }
          return lab.requests.slice(start);
        }
      );
      await Then('either rejected write disqualifies the retry despite zero acceptances', () => {
        expect(denied.map((h) => Boolean(h.upload))).toEqual([false, true]);
        for (const hit of denied) {
          expect(hit).toMatchObject({
            method: 'PUT',
            path: '/@acme/orders-api',
            forwarded: true,
            status: 403,
          });
          const challenged = [...reads, hit];
          expect.soft(retryEvidence(challenged)).toEqual({ submitted: 1, accepted: 0 });
          expect
            .soft(() => requireReadOnlyRetry(challenged))
            .toThrow(/unexpected registry submission/i);
        }
      });
      await And('the independently downloaded Orders archive is unchanged', async () => {
        const current = await download(lab.registry, orders, '1.8.3');
        expect(sha(current.bytes)).toBe(sha(lab.archive));
      });
    }
  );
});
