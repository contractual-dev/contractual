import { appendFileSync, existsSync, readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import type { DataTable } from 'playwright-bdd';
import { Given, When, Then, failure, git, machine, state, success } from './lab.js';
import { approved, absent, j4, j4Consumer, original, uploadList, verified } from './delivery.js';
import {
  consume,
  download,
  installed,
  inventory,
  manifest,
  json,
  orders,
  payments,
  put,
  scoped,
  seed,
  sha,
  snapshot,
} from './packages.js';
import { Registry, accepted, archiveRead, uploads, writes } from './verdaccio.js';
Given(
  'the reviewed setup commit on the authorized branch approves these first npm publications at A',
  async ({ journey: j }, table: DataTable) => {
    await j4(j, 'setup');
    expect(j.r1.members.map((m) => [m.npm?.name, m.version])).toEqual(
      table.rows().map((r) => r.slice(0, 2))
    );
    expect(git(j.remote, 'rev-parse', 'refs/heads/main')).toBe(j.r1.commit);
    expect(git(j.remote, 'ls-tree', '-r', '--name-only', j.r1.commit + '^')).not.toContain(
      'package.json'
    );
  }
);
Given(
  'the complete approved inputs match and neither member has unresolved changesets',
  async ({ journey: j }) => {
    expect(git(j.remote, 'ls-tree', '-r', '--name-only', j.r1.commit)).not.toContain(
      '.contractual/changesets/'
    );
    for (const member of j.r1.members)
      for (const file of member.files)
        expect(
          sha(original(j.r1, member.name, file.path === 'docs/usage.md' ? 'guide.md' : file.path))
        ).toBe(file.sha256);
  }
);
Given('Payments includes a mapped docs\\/usage.md and a LICENSE', async ({ journey: j }) => {
  expect(j.r1.members[0].files.map((f) => f.path)).toEqual(
    expect.arrayContaining(['docs/usage.md', 'LICENSE'])
  );
});
Given(
  'one group tag named by the release ID points to that full commit',
  async ({ journey: j }) => {
    expect(git(j.remote, 'rev-parse', 'refs/tags/' + j.r1.id)).toBe(j.r1.commit);
  }
);
Given('the bare remote retains older per-contract tags', async ({ journey: j }) => {
  expect(git(j.remote, 'tag', '-l')).toContain('payments-api@2.4.0');
});
Given('both versions are absent and no local export is available', async ({ journey: j }) => {
  expect(existsSync(join(j.checkout, 'dist'))).toBe(false);
  expect(Object.keys(j.before.files).some((f) => f.endsWith('.tgz'))).toBe(false);
});
When(
  'I inspect the release and run "contractual release plan" with read access alone',
  async ({ journey }) => {
    await j4(journey, 'plan');
  }
);
Then('the inspection identifies both members at the approved commit', async ({ journey: j }) => {
  const report = success(j.attempts[0].result);
  expect(report).toMatchObject({ releaseId: j.r1.id, approvalSha: j.r1.commit });
  expect(report.contracts.map((c: { name: string }) => c.name).sort()).toEqual([orders, payments]);
});
Then('the plan identifies two pending uploads at A without any writes', async ({ journey: j }) => {
  const plan = success(j.attempts[1].result);
  expect(plan.pending).toMatchObject([{ releaseId: j.r1.id }]);
  for (const member of j.r1.members)
    expect(plan.pending[0].contracts).toContainEqual(
      expect.objectContaining({
        name: member.name,
        version: member.version,
        registry: j.registry.url,
        status: 'pending',
      })
    );
  expect(j.attempts.slice(0, 2).flatMap((a) => writes(a.hits))).toHaveLength(0);
});
When(
  'I run "contractual release publish" for the same ID with publication access',
  async ({ journey }) => {
    await j4(journey, 'publish');
  }
);
Then('the CLI verifies the exact group tag before any upload', async ({ journey: j }) => {
  const first = j.last.trace[0];
  expect(first).toContain(j.r1.id);
  expect(first).toMatch(/rev-parse|ls-remote|show-ref|for-each-ref/);
  expect(git(j.remote, 'rev-parse', 'refs/tags/' + j.r1.id)).toBe(j.r1.commit);
});
Then(
  'npm packs each approved package and uploads its verified archive exactly once to A',
  async ({ journey: j }) => {
    expect(uploadList(j.last)).toEqual([
      '/' + scoped(orders) + '@1.8.2',
      '/' + scoped() + '@2.4.0',
    ]);
    for (const m of j.r1.members) {
      const packed = readFileSync(join(j.last.evidence, m.name + '.tgz'));
      const published = readFileSync(
        join(j.last.evidence, 'publish-acme-' + m.name + '-' + m.version + '.tgz')
      );
      expect(packed.equals(published)).toBe(true);
      const hit = uploads(j.last.hits).find((h) => h.path === '/' + scoped(m.name))!;
      expect(accepted(hit) && hit.upload!.equals(packed)).toBe(true);
    }
  }
);
Then(
  'I retain the packed, submitted and independently downloaded Payments bytes for N2',
  async ({ journey: j }) => {
    for (const data of [j.packed, j.submitted, j.archive]) expect(data.length).toBeGreaterThan(0);
  }
);
Then(
  'the CLI verifies both exact versions from A before reporting completion',
  async ({ journey: j }) => {
    verified(j.last, j.r1);
  }
);
Then('the original versions and all Git refs remain unchanged', async ({ journey: j }) => {
  expect(state(j.checkout, j.remote)).toEqual(j.before);
});
When(
  'Checkout installs both exact versions with npm using read access alone and an empty cache without Contractual',
  async ({ journey }) => {
    await j4(journey, 'install');
  }
);
Then(
  'Orders matches the approved Git files byte for byte and resolves offline',
  async ({ journey: j }) => {
    approved(j4Consumer(j, orders), j.r1, orders);
  }
);
Then(
  'Checkout can use Orders alongside the separately versioned Payments package',
  async ({ journey: j }) => {
    expect(json(j4Consumer(j, orders)).version).toBe('1.8.2');
    expect(json(j4Consumer(j)).version).toBe('2.4.0');
  }
);

Given('the approved Payments package needs its first upload to A', async ({ lab }) => {
  await lab.start();
  lab.approve({ [payments]: '2.4.0' });
  await absent(lab, payments, '2.4.0');
});
Given('the publisher has valid access but no npm executable', async ({ lab }) => {
  lab.publisher = lab.registry.env('publisher', ['git', 'node']);
  expect(readdirSync(lab.publisher.PATH!)).not.toContain('npm');
});
When('I run "contractual release publish" for that approval', async ({ lab }) => {
  await lab.publish(lab.r1, lab.producer, lab.publisher);
});
Then(
  'the CLI reports the missing npm requirement and leaves delivery incomplete',
  async ({ lab }) => {
    failure(lab.report, /npm.{0,80}(required|missing|not found|unavailable)|requires? npm/i);
  }
);
Then('there is no upload attempt or change to the approved files', async ({ lab }) => {
  expect(writes(lab.requests)).toHaveLength(0);
  expect(state(lab.producer, lab.remote)).toEqual(lab.before);
});
Given(
  'tagging is disabled and the authorized branch contains three tagless approvals at A',
  async ({ lab }, table: DataTable) => {
    await lab.start();
    for (const row of table.hashes()) {
      const name = row.package.split('/')[1];
      const approval = lab.approve({ [name]: row.version }, { tag: false });
      if (row['registry evidence'] === 'verified match')
        lab.archive = await seed(lab.registry, row.version, name, undefined, approval);
      else await absent(lab, name, row.version);
    }
  }
);
const inventoryFiles = ['common/Count.json', 'components/Stock.json', 'schema.json'];
Given(
  'Inventory is a JSON Schema with nested references from schema.json through Stock.json to Count.json',
  async ({ lab }) => {
    expect(lab.r2.members).toMatchObject([
      { name: inventory, version: '1.1.0', type: 'json-schema', entrypoint: 'schema.json' },
    ]);
    expect(lab.r2.members[0].files.map((file) => file.path)).toEqual(inventoryFiles);
    const schema = JSON.parse(original(lab.r2, inventory, 'schema.json').toString());
    const stock = JSON.parse(original(lab.r2, inventory, 'components/Stock.json').toString());
    expect(schema.properties.stock.$ref).toBe('components/Stock.json');
    expect(stock.properties.count.$ref).toBe('../common/Count.json');
  }
);
When('I run "contractual release plan" with no selection and again for R1', async ({ lab }) => {
  await lab.command(lab.producer, lab.reader, 'release', 'plan');
  await lab.command(lab.producer, lab.reader, 'release', 'plan', lab.r1.id);
});
Then(
  'the first plan shows work for R1 and R2 only and the second shows R1 only',
  async ({ lab }) => {
    expect(
      success(lab.prior.result)
        .pending.map((r: { releaseId: string }) => r.releaseId)
        .sort()
    ).toEqual([lab.r1.id, lab.r2.id].sort());
    expect(success(lab.report).pending).toMatchObject([{ releaseId: lab.r1.id }]);
  }
);
Then('both plans leave the repository, tags and registry unchanged', async ({ lab }) => {
  expect(lab.attempts.flatMap((a) => writes(a.hits))).toHaveLength(0);
  expect(state(lab.producer, lab.remote)).toEqual(lab.before);
});
When('I run "contractual release publish" without a selection', async ({ lab }) => {
  await lab.command(lab.producer, lab.publisher, 'release', 'publish');
});
Then(
  'the only uploads are the approved Payments and Inventory versions, once each',
  async ({ lab }) => {
    expect(uploadList(lab.last)).toEqual([
      '/' + scoped(inventory) + '@1.1.0',
      '/' + scoped() + '@3.0.0',
    ]);
    const acceptedUploads = uploads(lab.last.hits).filter(accepted);
    expect(acceptedUploads).toHaveLength(2);
    const inventoryUpload = acceptedUploads.find((h) => h.path === '/' + scoped(inventory))!;
    const packed = readFileSync(join(lab.last.evidence, inventory + '.tgz'));
    const { bytes } = await download(lab.registry, inventory, '1.1.0');
    expect(inventoryUpload.upload!.equals(packed)).toBe(true);
    expect(bytes.equals(packed)).toBe(true);
  }
);
Then('both are verified, Orders is untouched and no tags are created', async ({ lab }) => {
  verified(lab.last, lab.r1);
  verified(lab.last, lab.r2);
  expect(lab.last.hits.some((hit) => archiveRead(hit, orders, '1.8.3'))).toBe(true);
  expect((await download(lab.registry, orders, '1.8.3')).bytes.equals(lab.archive)).toBe(true);
  expect(writes(lab.last.hits).some((h) => h.path.includes(orders))).toBe(false);
  expect(git(lab.remote, 'tag', '-l')).toBe('');
  expect(git(lab.producer, 'tag', '-l')).toBe('');
});
Then('a fresh default plan succeeds with no outstanding work', async ({ lab }) => {
  await lab.command(lab.clone(), lab.registry.env('reader'), 'release', 'plan');
  expect(success(lab.report).pending).toEqual([]);
});
When(
  'Checkout installs @acme\\/inventory-api@1.1.0 with npm in a clean workspace with an empty cache',
  async ({ lab }) => {
    lab.checkout = await consume(lab.registry, scoped(inventory) + '@1.1.0');
  }
);
Then(
  'the installed JSON Schema and both referenced files match the original R2 Git bytes',
  async ({ lab }) => {
    const dir = installed(lab.checkout, inventory);
    expect(json(dir)).toMatchObject({
      name: scoped(inventory),
      version: '1.1.0',
      contractual: {
        contract: inventory,
        entrypoint: 'schema.json',
        type: 'json-schema',
        formatVersion: '0.1.0',
      },
    });
    expect(json(dir, 'contractual.json')).toMatchObject(manifest(lab.r2, inventory));
    for (const path of inventoryFiles)
      expect(readFileSync(join(dir, path))).toEqual(original(lab.r2, inventory, path));
  }
);
Then(
  'schema.json resolves through components\\/Stock.json to common\\/Count.json offline without Contractual',
  async ({ lab }) => {
    const dir = installed(lab.checkout, inventory);
    const entry = json(dir, 'schema.json');
    expect(entry.properties.stock.$ref).toBe('components/Stock.json');
    const stock = json(dir, entry.properties.stock.$ref);
    expect(stock.properties.count.$ref).toBe('../common/Count.json');
    expect(json(join(dir, 'components'), stock.properties.count.$ref)).toEqual({
      type: 'integer',
      minimum: 0,
    });
  }
);
Given('Payments is restricted and exists at A under a reviewed approval', async ({ lab }) => {
  await lab.start();
  await seed(lab.registry, '2.4.0', payments, undefined, lab.approve({ [payments]: '2.4.0' }));
});
Given(
  'A denies Reporting access to that package even though another account can read it',
  async ({ lab }) => {
    lab.reader = lab.registry.env('denied');
    expect((await lab.registry.direct('/@acme%2fpayments-api', 'denied')).status).toBe(403);
    expect((await lab.registry.direct('/@acme%2fpayments-api')).status).toBe(200);
  }
);
When('Reporting plans and attempts delivery with its own credentials', async ({ lab }) => {
  await lab.command(lab.producer, lab.reader, 'release', 'plan', lab.r1.id);
  await lab.publish(lab.r1, lab.producer, lab.reader);
});
Then(
  'the plan leaves the approval unresolved and publication reports the access problem',
  async ({ lab }) => {
    expect(machine(lab.prior.result).pending).toMatchObject([
      { releaseId: lab.r1.id, contracts: [{ status: 'unresolved' }] },
    ]);
    failure(lab.report, /permission|denied|403|forbidden/i);
  }
);
Then(
  'there is no upload, credential fallback or disclosure of restricted contents',
  async ({ lab }) => {
    for (const attempt of lab.attempts) {
      expect(writes(attempt.hits)).toHaveLength(0);
      expect(attempt.hits.map((h) => h.actor)).toContain('denied');
      expect(attempt.hits.every((h) => h.actor === 'denied')).toBe(true);
      expect(attempt.result.stdout + attempt.result.stderr).not.toContain('Use Payments');
      lab.redacted(attempt.result.stdout + attempt.result.stderr);
    }
  }
);
Given(
  'a read-only plan confirms that the approved restricted Payments version is absent at A',
  async ({ lab }) => {
    await lab.start();
    lab.approve({ [payments]: '2.4.0' });
    await lab.command(lab.producer, lab.reader, 'release', 'plan', lab.r1.id);
    expect(success(lab.report).pending).toMatchObject([
      { releaseId: lab.r1.id, contracts: [{ status: 'pending' }] },
    ]);
    expect(writes(lab.requests)).toHaveLength(0);
    put(lab.producer, 'saved-plan.json', lab.report.stdout);
  }
);
Given('I have native publication access to A and a separate GitHub credential', async ({ lab }) => {
  lab.publisher.GITHUB_TOKEN = 'local-only-' + crypto.randomUUID();
  lab.registry.secrets.push(lab.publisher.GITHUB_TOKEN);
});
Given(
  "npm now routes the package's scope to B instead of the reviewed upload endpoint at A",
  async ({ lab }) => {
    lab.other = await Registry.start(lab.root);
    appendFileSync(lab.publisher.npm_config_userconfig!, '@acme:registry=' + lab.other.url + '\n');
  }
);
When('I run "contractual release publish" with the old plan still available', async ({ lab }) => {
  await lab.publish(lab.r1, lab.producer, lab.publisher);
});
Then(
  'the CLI reports a destination mismatch before sending an upload anywhere',
  async ({ lab }) => {
    failure(lab.report, /destination|registry mismatch|route changed/i);
    expect(writes([...lab.requests, ...lab.other!.requests])).toHaveLength(0);
  }
);
Then('B receives no credential for A and there is no public registry fallback', async ({ lab }) => {
  expect(lab.other!.requests.filter((h) => h.actor)).toHaveLength(0);
  expect(lab.registry.external).toEqual([]);
  expect(lab.other!.external).toEqual([]);
});
When('I restore the route to A and retry', async ({ lab }) => {
  appendFileSync(lab.publisher.npm_config_userconfig!, '@acme:registry=' + lab.registry.url + '\n');
  await lab.publish(lab.r1, lab.producer, lab.publisher);
});
Then('the CLI checks the exact version at A again and delivers it only there', async ({ lab }) => {
  const hits = lab.last.hits;
  expect(
    hits
      .slice(0, hits.indexOf(uploads(hits)[0]))
      .some((h) => h.path.includes(payments) && h.status === 404)
  ).toBe(true);
  expect(uploads(hits).filter(accepted)).toHaveLength(1);
  expect(writes(lab.other!.requests)).toHaveLength(0);
  verified(lab.last, lab.r1);
});
Then('neither third-party registry receives a GitHub credential', async ({ lab }) => {
  // Each observer rejects any credential not issued by its registry.
  expect(lab.last.hits.some((h) => h.actor === 'publisher')).toBe(true);
  expect(lab.other!.requests.some((h) => h.actor !== undefined)).toBe(false);
});
Then('no secrets appear in Git, the package, reports or logs', async ({ lab }) => {
  for (const a of lab.attempts) lab.redacted(a.result.stdout + a.result.stderr);
  for (const [path, kind] of Object.entries(snapshot(lab.producer))) {
    if (!kind.endsWith('/dir')) lab.redacted(readFileSync(join(lab.producer, path), 'utf8'));
  }
  const archive = await download(lab.registry, payments, '2.4.0');
  const { gunzipSync } = await import('node:zlib');
  lab.redacted(gunzipSync(archive.bytes).toString());
  for (const file of readdirSync(join(lab.publisher.npm_config_cache!, '_logs')))
    lab.redacted(readFileSync(join(lab.publisher.npm_config_cache!, '_logs', file), 'utf8'));
});
Given('the approved Payments version is absent from A', async ({ lab }) => {
  await lab.start();
  lab.approve({ [payments]: '2.4.0' });
  await absent(lab, payments, '2.4.0');
});
Given(
  'A lets the selected identity read the package scope but rejects its uploads',
  async ({ lab }) => {
    lab.actor = 'reader';
  }
);
When('I run "contractual release publish" for the approval', async ({ lab }) => {
  await lab.publish();
});
Then(
  'the registry rejects the write and the CLI reports missing publication access',
  async ({ lab }) => {
    failure(lab.report, /permission|denied|403|forbidden/i);
    expect(uploads(lab.requests).map((h) => h.status)).toEqual([403]);
  }
);
Then(
  'there is no retry as another identity, permission change or accepted upload',
  async ({ lab }) => {
    expect(lab.requests.every((h) => h.actor === 'reader')).toBe(true);
    expect(writes(lab.requests).filter(accepted)).toHaveLength(0);
    await absent(lab, payments, '2.4.0');
  }
);
Given('the reviewed Payments package has "private" set to true', async ({ lab }) => {
  await lab.start();
  lab.approve({ [payments]: '2.4.0' }, { extra: { private: true } });
});
When('I attempt to publish Payments to A with valid registry write access', async ({ lab }) => {
  await lab.publish();
});
Then('the CLI identifies the publication restriction and sends no upload', async ({ lab }) => {
  failure(lab.report, /private/i);
  expect(writes(lab.requests)).toHaveLength(0);
});
