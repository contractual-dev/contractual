import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { appendFileSync, existsSync, readFileSync, readdirSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import type { DataTable } from 'playwright-bdd';
import { Given, When, Then, commit, failure, git, state, success } from './lab.js';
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

Given(
  'Payments has an npm manifest and an uncommitted edit to components\\/Money.yaml',
  async ({ lab }) => {
    await lab.start();
    const root = source(lab.producer, payments, '2.4.0');
    commit(lab.producer, 'Record the original schema');
    appendFileSync(join(root, 'components/Money.yaml'), 'description: edited money\n');
    lab.before = state(lab.producer, lab.remote);
    lab.checkout = join(lab.root, 'preview');
  }
);
Given('neither Node nor npm is available to the native CLI', async ({ lab }) => {
  lab.reader = lab.registry.env('reader', ['git']);
  expect(readdirSync(lab.reader.PATH!)).toEqual(['git']);
});
When('I run contractual package export for Payments', async ({ lab }) => {
  await lab.command(
    lab.producer,
    lab.reader,
    'package',
    'export',
    payments,
    '--output',
    lab.checkout
  );
});
Then(
  'the exported directory contains the edited Money bytes and openapi.yaml at its root',
  async ({ lab }) => {
    expect(lab.report.code, lab.report.stderr).toBe(0);
    for (const file of ['components/Money.yaml', 'openapi.yaml'])
      expect(readFileSync(join(lab.checkout, file))).toEqual(
        readFileSync(join(lab.producer, contractPath(), file))
      );
  }
);
Then('the entrypoint resolves offline with its nested dependencies', async ({ lab }) => {
  offline(lab.checkout);
});
Then(
  'contractual.json and the README identify a local preview without an approved SHA or release ID',
  async ({ lab }) => {
    const artifact = json(lab.checkout, 'contractual.json');
    expect(JSON.stringify(artifact.source)).toContain('workspace');
    expect(artifact.source.commit).toBeUndefined();
    expect(artifact.source.releaseId).toBeUndefined();
    const guide = readFileSync(join(lab.checkout, 'README.md'), 'utf8');
    expect(guide).toMatch(/preview|workspace/i);
    expect(guide).not.toMatch(/[0-9a-f]{40}\b|[0-9a-f]{7}-\w+-\w+-\w+/);
  }
);
Then(
  'the source tree outside the export destination and Git refs are unchanged',
  async ({ lab }) => {
    expect(state(lab.producer, lab.remote)).toEqual(lab.before);
  }
);
Then('no permanent dist directory, watcher or registry write is created', async ({ lab }) => {
  expect(existsSync(join(lab.producer, 'dist'))).toBe(false);
  const before = snapshot(lab.checkout);
  appendFileSync(join(lab.producer, contractPath(), 'components/Money.yaml'), '# later edit\n');
  expect(snapshot(lab.checkout)).toEqual(before);
  expect(lab.requests).toHaveLength(0);
});
Given(
  'Payments openapi.yaml references components\\/Money.yaml which references ..\\/common\\/Currency.yaml',
  async ({ lab }) => {
    await lab.start();
    offline(source(lab.producer, payments, '2.4.0'));
    commit(lab.producer, 'Complete Payments schema');
    lab.checkout = join(lab.root, 'preview');
  }
);
Given('common\\/Currency.yaml is missing from the workspace', async ({ lab }) => {
  rmSync(join(lab.producer, contractPath(), 'common/Currency.yaml'));
  lab.before = state(lab.producer, lab.remote);
});
Then(
  'export fails with the reference chain from openapi.yaml through components\\/Money.yaml to common\\/Currency.yaml',
  async ({ lab }) => {
    const report = failure(lab.report, /common\/Currency\.yaml/);
    expect(report).toMatchObject({ command: 'package export', success: false });
    expect(lab.report.stderr).toMatch(
      /openapi\.yaml[\s\S]*components\/Money\.yaml[\s\S]*common\/Currency\.yaml/
    );
    expect(lab.report.stderr).toMatch(/missing|unresolved|not found|cannot resolve|no such file/i);
  }
);
Then(
  'export makes no registry request and leaves the source and Git refs unchanged',
  async ({ lab }) => {
    expect(lab.requests).toHaveLength(0);
    expect(state(lab.producer, lab.remote)).toEqual(lab.before);
  }
);
Given(
  'a valid Git approval for @acme\\/payments-api@2.4.0 at registry A with all referenced files present',
  async ({ lab }) => {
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
    expect(lab.r1.members[0].npm).toEqual({ name: '@acme/payments-api', registry: lab.registry.url });
    offline(join(lab.checkout, contractPath()));
  }
);
Given(
  'the approved npm files selection excludes only the required common\\/Currency.yaml',
  async ({ lab }) => {
    const { files } = json(join(lab.checkout, contractPath()));
    const omitted = lab.r1.members[0].files.filter(({ path }) => !files.includes(path));
    expect(omitted.map(({ path }) => path)).toEqual(['common/Currency.yaml']);
  }
);
Given(
  'the publisher is authenticated with write access to A and the version is absent',
  async ({ lab }) => {
    expect(await npm(lab.checkout, lab.publisher, 'whoami')).toBe('publisher');
    expect((await lab.registry.direct('/@acme%2fpayments-api', 'publisher')).status).toBe(404);
    await absent(lab, payments, '2.4.0');
  }
);
When('I run contractual release publish for that Payments approval', async ({ lab }) => {
  await lab.publish(lab.r1, lab.checkout, lab.publisher);
});
Then(
  'publication fails because the npm files selection omits common\\/Currency.yaml',
  async ({ lab }) => {
    const report = failure(lab.report, /common\/Currency\.yaml/);
    expect(report).toMatchObject({ command: 'release publish', success: false });
    const diagnostic = lab.report.stderr.split(/\r?\n/).find(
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
Then('the registry receives no upload request', async ({ lab }) => {
  expect(writes(lab.requests)).toHaveLength(0);
});
Then('the registry has no new package version', async ({ lab }) => {
  await absent(lab, payments, '2.4.0');
});
Given(
  'the isolated J4 journey provides the publication and installation evidence for Payments and Orders',
  async ({ journey }) => {
    await j4(journey, 'install');
  }
);
Given('Payments includes a mapped usage guide and a license', async ({ journey: j }) => {
  expect(j.r1.members[0].files.map((f) => f.path)).toEqual(
    expect.arrayContaining(['docs/usage.md', 'LICENSE'])
  );
});
Given(
  'Checkout has package read access only, with no access to the producer repository',
  async ({ journey: j }) => {
    expect(
      j.requests.some((h) => h.actor === 'reader' && h.path.endsWith('payments-api-2.4.0.tgz'))
    ).toBe(true);
    expect(existsSync(join(j.original.checkout, '.git'))).toBe(false);
  }
);
When(
  'I inspect @acme\\/payments-api@2.4.0 from that run without another publication or installation',
  async ({ journey: j }) => {
    expect(j.attempts).toHaveLength(3);
    expect(j.archive.length).toBeGreaterThan(0);
  }
);
Then(
  'the npm pack archive, the submitted bytes and the downloaded archive are identical',
  async ({ journey: j }) => {
    expect(j.packed.equals(j.submitted)).toBe(true);
    expect(j.submitted.equals(j.archive)).toBe(true);
  }
);
Then(
  'independent registry integrity verification succeeds for the complete archive',
  async ({ journey: j }) => {
    expect('sha512-' + createHash('sha512').update(j.packed).digest('base64')).toBe(j.integrity);
  }
);
Then(
  'the Payments package contains exactly these files',
  async ({ journey: j }, table: DataTable) => {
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
  }
);
Then(
  'contractual.json has the approved file inventory, independently verified file hashes and reviewed digest',
  async ({ journey: j }) => {
    const dir = j4Consumer(j);
    const artifact = json(dir, 'contractual.json');
    expect(artifact.files).toEqual(j.r1.members[0].files);
    for (const item of artifact.files)
      expect(sha(readFileSync(join(dir, item.path)))).toBe(item.sha256);
    expect(artifact.integrity).toBe(j.r1.members[0].digest);
  }
);
Then(
  'its provenance matches the producer, contract path, full approval commit and release ID in Git',
  async ({ journey: j }) => {
    expect(json(j4Consumer(j), 'contractual.json').source).toEqual(manifest(j.r1, payments).source);
    expect(git(j.remote, 'rev-parse', 'refs/tags/' + j.r1.id)).toBe(j.r1.commit);
  }
);
Then('contractual.json has no distribution field', async ({ journey: j }) => {
  expect(json(j4Consumer(j), 'contractual.json')).not.toHaveProperty('distribution');
});
Then(
  'the npm contractual marker has exactly formatVersion, type, contract and entrypoint matching contractual.json',
  async ({ journey: j }) => {
    const { formatVersion, type, contract, entrypoint } = json(j4Consumer(j), 'contractual.json');
    expect(json(j4Consumer(j)).contractual).toEqual({ formatVersion, type, contract, entrypoint });
  }
);
Then(
  'both format versions are the string "0.1.0" independently of the package version "2.4.0"',
  async ({ journey: j }) => {
    const dir = j4Consumer(j);
    expect([
      json(dir, 'contractual.json').formatVersion,
      json(dir).contractual.formatVersion,
      json(dir).version,
    ]).toEqual(['0.1.0', '0.1.0', '2.4.0']);
  }
);
Then(
  'an independent reader resolves every installed Payments reference offline without Contractual',
  async ({ journey: j }) => {
    offline(j4Consumer(j));
  }
);
Then(
  'the completed publisher has cleaned up its temporary staging files',
  async ({ journey: j }) => {
    cleaned(j.last, payments);
  }
);

Given('the approved Payments files and a separate unapproved sentinel file', async ({ lab }) => {
  await lab.start();
  lab.approve({ [payments]: '2.4.0' });
});
Given('the real packaging attempt encounters {string}', async ({ lab }, fault: string) => {
  lab.fault = fault;
});
When('publication checks the staged contents and packed archive', async ({ lab }) => {
  await lab.publish(lab.r1, lab.producer);
});
Then('no unapproved bytes reach a registry or download', async ({ lab }) => {
  expect(existsSync(join(lab.last.evidence, 'injected')), lab.report.stderr).toBe(true);
  expect(readFileSync(join(lab.last.evidence, 'injected'), 'utf8')).toBe(lab.fault);
  expect(writes(lab.requests)).toHaveLength(0);
  await absent(lab, payments, '2.4.0');
});
Then('the CLI reports the mismatch or unsafe path', async ({ lab }) => {
  failure(lab.report, /mismatch|unsafe|changed|digest|link|missing|unexpected/i);
});
Then(
  'the sentinel and approved files are unchanged and temporary staging is cleaned up',
  async ({ lab }) => {
    expect(readFileSync(lab.sentinel, 'utf8')).toBe('outside approved inputs\n');
    expect(state(lab.producer, lab.remote)).toEqual(lab.before);
    cleaned(lab.last, payments);
  }
);

// H1 is conditional. Only a real receiver can qualify it. Publication by
// itself supplies neither attachment approval nor a transfer verdict.
Given(
  'a real local handoff is available or this checkpoint remains unverified pending hosted qualification',
  async ({ lab }) => {
    const receiver = process.env.CONTRACTUAL_NATIVE_HANDOFF;
    if (!receiver || !existsSync(receiver))
      throw Error('Unverified H1: no local handoff receiver. Hosted qualification is pending.');
    lab.original = { receiver };
  }
);
Given(
  'the isolated J4 journey provides the verified Payments archive for transfer',
  async ({ journey: j, lab }) => {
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
When(
  'the receiving workspace checks the transferred file against the original approval',
  async ({ journey: j, lab }) => {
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
      const result = await run(lab.original.receiver, [], cwd, env);
      lab.attempts.push({ cwd, env, result, hits: [], evidence: path, trace: [] });
    }
  }
);
Then('the intact file is accepted with exactly the verified bytes', async ({ lab, journey: j }) => {
  const intact = lab.attempts[0];
  expect(success(intact.result)).toMatchObject({
    releaseId: j.r1.id,
    commit: j.r1.commit,
    sha256: sha(j.archive),
    accepted: true,
  });
  expect(readFileSync(join(intact.cwd, intact.evidence)).equals(j.archive)).toBe(true);
});
Then('an absent or altered copy cannot be used for an attachment', async ({ lab }) => {
  failure(lab.attempts[1].result, /missing|absent|no such file/i);
  failure(lab.attempts[2].result, /mismatch|digest|changed|integrity/i);
});
Then('the handoff causes no further registry upload', async ({ lab, journey: j }) => {
  expect(writes(j.requests)).toHaveLength(Number(lab.original.count));
});
