import { execFileSync } from 'node:child_process';
import { appendFileSync, existsSync, readdirSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { expect } from '@playwright/test';
import { Given, When, Then, commit, failure, git, state, success, type Lab } from './lab.js';
import { absent, approved, checkDefault, original, verified } from './delivery.js';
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
Given(
  'approval R1 covers multi-file Payments 3.0.0 and Orders 1.8.3 at registry A',
  async ({ lab }) => {
    await lab.start();
    lab.approve({ [payments]: '3.0.0', [orders]: '1.8.3' });
  }
);
Given(
  'both versions are absent, the group tag is valid and GitHub delivery is off',
  async ({ lab }) => {
    for (const m of lab.r1.members) await absent(lab, m.name, m.version);
    expect(git(lab.remote, 'rev-parse', 'refs/tags/' + lab.r1.id)).toBe(lab.r1.commit);
    expect(
      JSON.parse(git(lab.remote, 'show', lab.r1.commit + ':contractual.yaml')).release.github
    ).toBe(false);
  }
);
Given(
  "I retain R1's original Git inputs and registry request history outside the publisher's reach",
  async ({ lab }) => {
    lab.checkout = lab.clone();
    lab.before = state(lab.checkout, lab.remote);
    lab.original = snapshot(lab.publisher.HOME!);
    expect(lab.requests).toHaveLength(0);
  }
);
Given(
  /^I arrange to interrupt the first Orders upload (before forwarding the request|after acceptance but before the reply)$/,
  async ({ lab }, timing: string) => {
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
);
When('I run "contractual release publish" for R1', async ({ lab }) => {
  await lab.publish(lab.r1, lab.checkout, lab.publisher);
  lab.registry.before = undefined;
  lab.registry.after = undefined;
});
When('I interrupt Orders only after Payments has been uploaded and verified', async ({ lab }) => {
  expect(lab.observed, lab.report.stderr).toBe(true);
  const hits = lab.last.hits;
  const first = hits.indexOf(orderWrites(hits)[0]);
  const write = hits.findIndex((h) => h.upload && h.path === '/' + scoped() && accepted(h));
  expect(write).toBeGreaterThanOrEqual(0);
  const read = hits.slice(write + 1, first).find((h) => archiveRead(h, payments, '3.0.0'));
  expect(read?.completed).toBeLessThanOrEqual(first);
});
When(
  'I block every further registry request from that publisher until it exits',
  async ({ lab }) => {
    const hits = lab.last.hits;
    const first = hits.indexOf(orderWrites(hits)[0]);
    expect(first).toBeGreaterThan(0);
    expect(hits.slice(first + 1).filter((h) => h.forwarded)).toHaveLength(0);
  }
);
Then(
  'the publisher reports an Orders timeout and fails with Payments verified and Orders unresolved',
  async ({ lab }) => {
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
);
Then('the independent history shows Verdaccio received zero Orders uploads', async ({ lab }) => {
  const hits = orderWrites(lab.last.hits);
  expect(hits.length).toBeGreaterThan(0);
  expect(hits.filter((h) => h.forwarded)).toHaveLength(0);
});
Then(
  'the independent history shows Verdaccio committed Orders once before its acknowledgement was lost',
  async ({ lab }) => {
    const forwarded = orderWrites(lab.last.hits).filter((h) => h.forwarded);
    expect(forwarded).toHaveLength(1);
    expect(accepted(forwarded[0])).toBe(true);
  }
);
Then(
  'after the publisher exits an authorized reader verifies Payments and confirms Orders is absent with adequate access',
  async ({ lab }) => {
    lab.archive = await independentlyVerify(lab, payments);
    await absent(lab, orders, '1.8.3');
  }
);
Then(
  'after the publisher exits an authorized reader verifies Payments and downloads and verifies the exact Orders package',
  async ({ lab }) => {
    lab.archive = await independentlyVerify(lab, payments);
    lab.submitted = await independentlyVerify(lab, orders);
    expect(lab.submitted.equals(orderWrites(lab.last.hits)[0].upload!)).toBe(true);
  }
);
Then(
  'there is no persistent Contractual attempt journal in the workspace, home, cache or remote state',
  async ({ lab }) => {
    expect(state(lab.checkout, lab.remote)).toEqual(lab.before);
    const home = snapshot(lab.publisher.HOME!);
    for (const file of Object.keys(home).filter((f) => !(f in lab.original)))
      expect(file).toMatch(/^(git.trace$|cache\/(_logs|_cacache|_update-notifier-last-checked)\b)/);
    for (const path of Object.keys(lab.original)) expect(home[path]).toBe(lab.original[path]);
    expect(
      writes(lab.requests).every((h) => h.path.includes(payments) || h.path.includes(orders))
    ).toBe(true);
  }
);
Given('I discard the first workspace and approve only Payments 3.1.0 as R2', async ({ lab }) => {
  for (const path of [lab.checkout, lab.publisher.HOME!, lab.last.evidence])
    rmSync(path, { recursive: true });
  lab.approve({ [payments]: '3.1.0' });
});
When('I publish R2 by its explicit ID', async ({ lab }) => {
  await lab.publish(lab.r2);
});
Then('Payments 3.1.0 is delivered and verified as the only R2 member', async ({ lab }) => {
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
});
Then('the publisher makes no attempt to upload Orders or change its channel', async ({ lab }) => {
  expect(writes(lab.last.hits).some((h) => h.path.includes(orders))).toBe(false);
});
Given('later commits add both unrelated intent and a new changeset for Orders', async ({ lab }) => {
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
});
Given(
  'I prepare a fresh clone, home, npm cache and valid credentials without previous reports',
  async ({ lab }) => {
    lab.checkout = lab.clone();
    lab.publisher = lab.registry.env('second');
    expect(readdirSync(lab.publisher.npm_config_cache!)).toEqual([]);
    expect(existsSync(lab.attempts[0].cwd)).toBe(false);
    expect(lab.publisher.HOME).not.toBe(lab.attempts[0].env.HOME);
  }
);
Given(
  'the clone has later Orders edits, a distinct staged edit and stale ignored output',
  async ({ lab }) => {
    const file = join(contractPath(orders), 'common/Currency.yaml');
    put(lab.checkout, file, 'type: string\nenum: [GBP]\n');
    git(lab.checkout, 'add', file);
    put(lab.checkout, file, 'type: string\nenum: [JPY]\n');
    put(lab.checkout, 'dist/package.json', { name: scoped(orders), version: '9.9.9' });
    expect(git(lab.checkout, 'status', '--short', '--ignored')).toContain('MM ' + file);
    expect(git(lab.checkout, 'check-ignore', 'dist/package.json')).toBe('dist/package.json');
  }
);
Given('the clone has a clean current tree', async ({ lab }) => {
  expect(git(lab.checkout, 'status', '--porcelain')).toBe('');
});
When('I retry R1 by its explicit ID from that clone', async ({ lab }) => {
  lab.before = state(lab.checkout, lab.remote);
  await lab.publish(lab.r1, lab.checkout, lab.publisher);
});
Then(
  'registry records show the retry checked Orders at A and confirmed absence before its single upload',
  async ({ lab }) => {
    const hits = lab.last.hits;
    const writes = orderWrites(hits);
    expect(writes).toHaveLength(1);
    expect(
      hits
        .slice(0, hits.indexOf(writes[0]))
        .some((h) => h.method === 'GET' && h.path.includes(orders) && h.status === 404)
    ).toBe(true);
  }
);
Then(
  'registry records show the retry checked Orders at A and found the original R1 delivery',
  async ({ lab }) => {
    expect(lab.last.hits.some((h) => archiveRead(h, orders, '1.8.3'))).toBe(true);
    expect((await independentlyVerify(lab, orders)).equals(lab.submitted)).toBe(true);
  }
);
Then('the retry reads back both exact R1 versions from A', async ({ lab }) => {
  for (const m of lab.r1.members)
    expect(
      lab.last.hits.some((h) => h.actor === 'second' && archiveRead(h, m.name, m.version))
    ).toBe(true);
});
Then(
  'the CLI reports success only after verifying the producer and approved content for each',
  async ({ lab }) => {
    verified(lab.last, lab.r1);
    expect((await independentlyVerify(lab, payments)).equals(lab.archive)).toBe(true);
    await independentlyVerify(lab, orders);
  }
);
Then(
  'the retry makes zero Payments uploads and {int} Orders upload attempts including rejected attempts',
  async ({ lab }, count: number) => {
    expect(uploads(lab.last.hits)).toHaveLength(count);
    expect(orderWrites(lab.last.hits)).toHaveLength(count);
  }
);
Then(
  'the registry accepts {int} Orders uploads during the retry',
  async ({ lab }, count: number) => {
    expect(orderWrites(lab.last.hits).filter(accepted)).toHaveLength(count);
  }
);
Then(
  'R2, pending changesets, working files, ignored files, the index and refs are unchanged',
  async ({ lab }) => {
    expect(state(lab.checkout, lab.remote)).toEqual(lab.before);
    expect((await download(lab.registry, payments, '3.1.0')).bytes.equals(lab.packed)).toBe(true);
  }
);
Then(
  "a clean install of the exact R1 versions matches R1's original files and approved generated content",
  async ({ lab }) => {
    const cwd = await consume(lab.registry, scoped() + '@3.0.0', scoped(orders) + '@1.8.3');
    for (const m of lab.r1.members) approved(installed(cwd, m.name), lab.r1, m.name);
  }
);
Then('a separate clean default install still selects Payments 3.1.0', async ({ lab }) => {
  await checkDefault(lab);
});
When('another fresh runner publishes R1 again', async ({ lab }) => {
  await lab.publish();
});
Then(
  'it reads back and verifies both exact R1 versions successfully without attempting any upload',
  async ({ lab }) => {
    verified(lab.last, lab.r1);
    expect(uploads(lab.last.hits)).toHaveLength(0);
    if (lab.fault.startsWith('after')) await compareAppliedProposal(lab);
  }
);

// T2 has an independent proposal witness. Replay the earlier editing history
// after the fault exercise so a proposal failure cannot hide a duplicate PUT.
async function compareAppliedProposal(lab: Lab) {
  const dir = lab.clone();
  git(dir, 'switch', '--detach', lab.r1.commit + '^');
  put(dir, 'contractual.yaml', git(lab.remote, 'show', lab.r1.commit + ':contractual.yaml') + '\n');
  const oldPayments = source(dir, payments, '2.4.0');
  const oldOrders = source(dir, orders, '1.8.2');
  const metadata = json(oldOrders);
  put(oldOrders, 'package.json', { ...metadata, description: 'Old Orders description' });
  put(dir, '.contractual/release.json', {
    producer: lab.remote,
    words: 'previous-blue-river',
    contracts: [payments, orders].map((name) => member(dir, name, lab.registry.url)),
  });
  commit(dir, 'Earlier approved contracts');
  put(oldPayments, 'openapi.yaml', original(lab.r1, payments, 'openapi.yaml'));
  put(oldOrders, 'package.json', metadata);
  put(
    dir,
    '.contractual/changesets/payment.md',
    '---\npayments-api: major\n---\nRemove the old operation\n'
  );
  put(
    dir,
    '.contractual/changesets/orders.md',
    '---\norders-api: patch\n---\nUpdate package metadata\n'
  );
  commit(dir, 'Pending intent for both contracts');
  const before = lab.requests.length;
  const applied = await run(
    process.env.CONTRACTUAL_NATIVE_CLI!,
    ['changeset', 'apply', '-y'],
    dir,
    lab.registry.env('reader', ['git'])
  );
  expect(applied.code, applied.stderr).toBe(0);
  const proposal = json(dir, '.contractual/release.json');
  expect(proposal.producer).toBe(lab.remote);
  expect(proposal.contracts).toHaveLength(2);
  for (const expected of lab.r1.members) {
    const actual = proposal.contracts.find((c: { name: string }) => c.name === expected.name);
    expect(actual).toMatchObject({
      name: expected.name,
      version: expected.version,
      type: expected.type,
      entrypoint: expected.entrypoint,
      files: expected.files,
      digest: expected.digest,
      npm: expected.npm,
    });
  }
  expect(writes(lab.requests.slice(before))).toHaveLength(0);
}
