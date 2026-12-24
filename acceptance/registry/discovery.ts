import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then, commit, machine, success, failure } from './lab.js';
import { payments, put, scoped, seed, snapshot, source } from './packages.js';
import { archiveRead, writes } from './verdaccio.js';

Given(
  'registry A is an isolated npm registry with independently prepared package versions',
  async ({ lab }) => {
    await lab.start();
  }
);
Given(
  'Reporting has package read access only and no producer checkout or Contractual project',
  async ({ lab }) => {
    expect(readdirSync(lab.consumer)).toEqual([]);
    put(lab.consumer, 'notes.txt', 'unrelated local work');
  }
);
Given(
  "I observe requests to A and protect a copy of Reporting's files and credentials",
  async ({ lab }) => {
    lab.saveReader();
  }
);
Given('A has a marked Payments package and an ordinary npm package', async ({ lab }) => {
  await seed(lab.registry, '2.4.0');
  await seed(lab.registry, '1.0.0', 'ordinary');
});
When('Reporting runs "contractual registry list"', async ({ lab }) => {
  await lab.command(lab.consumer, lab.reader, 'registry', 'list');
});
Then('the result describes the actual inventory coverage available at A', async ({ lab }) => {
  const result = machine(lab.report);
  expect(['unsupported', 'partial', 'complete']).toContain(result.coverage);
  expect(result.registry).toBe(lab.registry.url);
  if (result.coverage === 'complete')
    expect(result.packages.map((p: { name: string }) => p.name)).toContain(scoped());
});
Then(
  'an unsupported inventory is identified explicitly and cannot count as an empty list',
  async ({ lab }) => {
    const result = machine(lab.report);
    if (result.coverage === 'unsupported')
      expect(result).not.toMatchObject({ packages: [], complete: true });
    else
      expect(
        lab.last.hits.filter((h) => h.method === 'GET' && h.status === 200).length
      ).toBeGreaterThan(0);
  }
);
Then(
  'any confirmed Payments result includes the scoped name, type, version, prerelease status and entrypoint',
  async ({ lab }) => {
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
Then(
  'any available authorized source and history link or history are reported',
  async ({ lab }) => {
    const result = machine(lab.report);
    if (!result.packages?.length) expect(result.coverage).toMatch(/unsupported|partial/);
    else {
      expect(result.packages[0].source.repository).toBe('acme/contracts');
      expect(result.packages[0].history ?? result.packages[0].historyUrl).toBeTruthy();
    }
  }
);
Then('the ordinary package does not appear as a verified contract', async ({ lab }) => {
  expect(machine(lab.report).packages ?? []).not.toContainEqual(
    expect.objectContaining({ name: scoped('ordinary') })
  );
});
Then(
  'the evidence identifies the provider and leaves unexercised capabilities unverified',
  async ({ lab }) => {
    const result = machine(lab.report);
    expect(result.provider).toMatch(/verdaccio|npm/i);
    expect(result.capabilities?.githubInventory).not.toBe(true);
    expect(writes(lab.last.hits)).toEqual([]);
    lab.protected();
  }
);
Given('Reporting has no GitHub API credentials or inventory session', async ({ lab }) => {
  expect(Object.keys(lab.reader).filter((k) => /github|^gh_/i.test(k))).toEqual([]);
});
Given('@acme\\/payments-api at A has versions 2.4.0 and 3.0.0', async ({ lab }) => {
  await seed(lab.registry, '2.4.0');
  await seed(lab.registry, '3.0.0');
});
When(
  'Reporting runs "contractual registry inspect" for @acme\\/payments-api at 2.4.0',
  async ({ lab }) => {
    await lab.command(lab.consumer, lab.reader, 'registry', 'inspect', scoped() + '@2.4.0');
  }
);
Then('A records a read of the exact requested artifact', async ({ lab }) => {
  expect(
    lab.last.hits.some((h) => h.actor === 'reader' && archiveRead(h, payments, '2.4.0')),
    lab.report.stderr
  ).toBe(true);
});
Then('the result identifies Payments 2.4.0 and its verified entrypoint', async ({ lab }) => {
  expect(success(lab.report)).toMatchObject({
    name: scoped(),
    version: '2.4.0',
    contract: payments,
    entrypoint: 'openapi.yaml',
    verified: true,
  });
});
Then(
  'the embedded source commit is declared provenance without an independent Git check',
  async ({ lab }) => {
    expect(success(lab.report).source).toMatchObject({ commit: 'b'.repeat(40), verified: false });
  }
);
Then(
  'no credentials appear in the output and no project or dependency files are written',
  async ({ lab }) => {
    lab.protected();
  }
);
Given('a restricted package at A is visible to an inventory account', async ({ lab }) => {
  await seed(lab.registry, '2.4.0');
  expect((await lab.registry.direct('/@acme%2fpayments-api', 'reader')).status).toBe(200);
});
Given('the supplied npm identity has no package read permission', async ({ lab }) => {
  lab.reader = lab.registry.env('denied');
  lab.saveReader();
});
When('Reporting inspects that known package version', async ({ lab }) => {
  await lab.command(lab.consumer, lab.reader, 'registry', 'inspect', scoped() + '@2.4.0');
});
Then('inspection fails without claiming absence or successful verification', async ({ lab }) => {
  const result = failure(lab.report, /denied|forbidden|permission|403|401/i);
  expect(result.verified).not.toBe(true);
  expect(lab.report.stdout).not.toMatch(/not found|absent/i);
  expect(lab.last.hits.some((h) => h.status === 403 || h.status === 401)).toBe(true);
});
Then(
  'the command neither switches identities nor exposes credentials in its output',
  async ({ lab }) => {
    expect(lab.last.hits.every((h) => h.actor === 'denied')).toBe(true);
    lab.protected();
  }
);
Given('version 2.4.0 of @acme\\/payments-api contains GET \\/legacy-payments', async ({ lab }) => {
  await seed(lab.registry, '2.4.0');
});
Given('version 3.0.0 differs structurally only by removing that operation', async ({ lab }) => {
  await seed(lab.registry, '3.0.0');
});
Given('unrelated local edits disagree with both published versions', async ({ lab }) => {
  put(lab.consumer, 'openapi.yaml', 'openapi: 3.0.3\npaths: {/local: {}}\n');
  lab.saveReader();
});
When(
  'Reporting runs "contractual registry diff" from {string} to {string} of @acme\\/payments-api',
  async ({ lab }, old: string, next: string) => {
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
Then(
  'the result names {string} as the starting version and {string} as the ending version',
  async ({ lab }, old: string, next: string) => {
    expect(success(lab.report)).toMatchObject({ from: old, to: next });
  }
);
Then(
  'GET \\/legacy-payments is {string} with classification {string} and suggested bump {string}',
  async ({ lab }, change: string, classification: string, bump: string) => {
    const result = success(lab.report);
    expect(result.findings).toMatchObject([
      { method: 'GET', path: '/legacy-payments', change, classification },
    ]);
    expect(result.suggestedBump).toBe(bump);
  }
);
Then('neither local edits nor default registry tags affect the result', async ({ lab }) => {
  for (const version of ['2.4.0', '3.0.0'])
    expect(lab.last.hits.some((h) => archiveRead(h, payments, version))).toBe(true);
  expect(lab.report.stdout).not.toContain('/local');
  lab.protected();
});
When(
  'an independent checkout compares the same resolved schema trees at exact Git revisions in that direction with the same policy',
  async ({ lab }) => {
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
Then(
  'structural findings and classifications agree even if source locations and provenance differ',
  async ({ lab }) => {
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
Given('A has Payments 2.4.0 and 3.0.0 but no 2.9.9', async ({ lab }) => {
  await seed(lab.registry, '2.4.0');
  await seed(lab.registry, '3.0.0');
});
When('Reporting requests a registry diff of Payments from 2.4.0 to 2.9.9', async ({ lab }) => {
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
});
Then('the command fails identifying the unavailable 2.9.9 version', async ({ lab }) => {
  failure(lab.report, /2\.9\.9/);
  expect(lab.last.hits.some((h) => h.path.includes(payments))).toBe(true);
});
Then('the result contains no successful compatibility verdict', async ({ lab }) => {
  const result = machine(lab.report);
  expect(result.compatible).toBeUndefined();
  expect(result.suggestedBump).toBeUndefined();
});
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
Given('a real npm download from A presents {string}', async ({ lab }, fault: string) => {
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
Given(
  'an independent sentinel detects any package code execution or write outside the inspection workspace',
  async ({ lab }) => {
    delete lab.reader.npm_config_ignore_scripts;
    lab.original = snapshot(lab.root);
  }
);
When('Reporting inspects that exact version by its registry identity', async ({ lab }) => {
  await lab.command(lab.consumer, lab.reader, 'registry', 'inspect', scoped() + '@2.4.0');
});
Then(
  'inspection fails with the relevant integrity, format or safety diagnostic',
  async ({ lab }) => {
    failure(lab.report, diagnostics[lab.fault]);
    expect(lab.last.hits.some((h) => archiveRead(h, payments, '2.4.0'))).toBe(true);
    if (lab.fault === 'a tarball inconsistent with registry integrity')
      expect(lab.observed).toBe(true);
  }
);
Then('no package code executes and no unexpected files appear', async ({ lab }) => {
  expect(existsSync(join(lab.reader.HOME!, 'executed'))).toBe(false);
  expect(readFileSync(lab.sentinel, 'utf8')).toBe('outside approved inputs\n');
  const files = snapshot(lab.root);
  for (const path of Object.keys(files).filter((p) => !(p in lab.original)))
    expect(path).toMatch(/^(witness-[^/]+$|home-[^/]+\/(git.trace|cache\/(?:_logs|_cacache)\b))/);
});
Then("Reporting's original files and credentials remain unchanged", async ({ lab }) => {
  lab.protected();
});
