import { lstatSync } from 'node:fs';
import { isAbsolute } from 'node:path';
import type { DataTable } from 'playwright-bdd';
import { Registry, writes } from '../registry/verdaccio.js';
import {
  Given,
  When,
  Then,
  expect,
  success,
  member,
  record,
  root,
  payments,
  orders,
  inventory,
  registryA,
  registryB,
  words,
  nextWords,
  identity,
  shallowHint,
  type Checkout,
} from './acme.js';

const command = (action: string, ...args: string[]) => [
  'release',
  action,
  ...args,
  '--format',
  'json',
];
const list = command('list'),
  plan = command('plan');
function tag(acme: Checkout, name: string, sha: string) {
  acme.git('--git-dir=' + acme.remote, 'update-ref', 'refs/tags/' + name, sha);
}
function tags(acme: Checkout) {
  return acme.git(
    '--git-dir=' + acme.remote,
    'for-each-ref',
    '--format=%(refname:short) %(objectname)',
    'refs/tags'
  );
}
function draft(acme: Checkout) {
  acme.config();
  acme.pair(true);
  acme.commit('Initial project');
  acme.share();
  acme.git('switch', '-qc', 'inventory-draft');
  acme.contract(inventory, '1.0.0', true);
  acme.proposal([inventory], 'bright-gray-sky');
  const draft = identity(acme.commit('Unmerged proposal'), 'bright-gray-sky');
  acme.share('inventory-draft');
  tag(acme, draft.id, draft.sha);
  acme.git('tag', draft.id, draft.sha);
  acme.git('switch', '-q', 'main');
  return draft.id;
}

Given('a side branch contains an unmerged Inventory proposal and a matching tag', ({ acme }) => {
  draft(acme);
});
Given(
  'a reviewed squash on the authorized branch introduces R1 with the words {string}',
  ({ acme }, label) => {
    acme.selector = label;
    acme.money(['currency']);
    acme.sources.push({ pr: 101, commit: acme.commit('Add currency (#101)') });
    acme.money(['currency', 'tax']);
    acme.sources.push({ pr: 102, commit: acme.commit('Amend Payments (#102)') });
    acme.git('switch', '-qc', 'r1-proposal');
  }
);
Given('R1 approves these members for registry A without a tag', ({ acme }, table: DataTable) => {
  for (const row of table.hashes()) {
    const name = row.package.split('/')[1];
    acme.json(root(name) + 'version.json', { version: row.version });
    acme.manifest(name, row.version);
  }
  acme.json(record, {
    words: acme.selector,
    producer: acme.remote,
    contracts: [
      { ...member(acme.dir, payments, registryA), sources: acme.sources },
      member(acme.dir, orders, registryA),
    ],
  });
  acme.commit('Propose R1');
  acme.git('switch', '-q', 'main');
  acme.git('merge', '--quiet', '--squash', 'r1-proposal');
  acme.r1 = identity(acme.commit('Approve R1'), acme.selector);
  acme.share();
  expect(tags(acme)).not.toContain(acme.r1.id);
});
Given(
  'R1 records both Payments source PRs and the full commits landing their changes, including an amendment',
  ({ acme }) => {
    expect(acme.data(record).contracts[0].sources).toEqual(acme.sources);
  }
);
Given('Orders has no verified source PR', ({ acme }) =>
  expect(acme.data(record).contracts[1].sources).toBeUndefined()
);
Given(
  /^a later commit changes Payments while retaining the same \.contractual\/release\.json$/,
  ({ acme }) => {
    acme.money(['currency', 'tax', 'fee']);
    acme.commit('Introduce fee');
  }
);
Given(
  'a reviewed merge introduces R2 by replacing that file with Payments 3.1.0 for registry B',
  ({ acme }) => {
    acme.git('switch', '-qc', 'r2-proposal');
    acme.json(root(payments) + 'version.json', { version: '3.1.0' });
    acme.manifest(payments, '3.1.0');
    acme.proposal([payments], nextWords, registryB);
    acme.commit('Propose R2');
    acme.git('switch', '-q', 'main');
    acme.git('merge', '--quiet', '--no-ff', '-m', 'Approve R2', 'r2-proposal');
    acme.r2 = identity(acme.git('rev-parse', 'HEAD'), nextWords);
    acme.share();
    acme.remember();
  }
);
When('I run "contractual release list"', ({ acme }) => {
  acme.run(list);
});
Then('the only approvals are R1 and R2, each listed once at its introducing commit', ({ acme }) => {
  const { releases } = JSON.parse(success(acme.result));
  expect(releases).toHaveLength(2);
  for (const { sha, id } of [acme.r1, acme.r2])
    expect(releases).toContainEqual(expect.objectContaining({ releaseId: id, approvalSha: sha }));
});
Then(
  "R1's ID is the first seven hexadecimal characters of its squash commit followed by {string}",
  ({ acme }, suffix) => {
    const row = JSON.parse(acme.result.stdout).releases.find(
      (item: { approvalSha: string }) => item.approvalSha === acme.r1.sha
    );
    expect(row.releaseId).toBe(acme.r1.sha.substring(0, 7) + suffix);
  }
);
When('I run "contractual release inspect" for R1 by its ID', ({ acme }) => {
  acme.run(command('inspect', acme.r1.id));
});
Then(
  "I see R1's full approval SHA, producer and both original package versions at A",
  ({ acme }) => {
    const report = JSON.parse(success(acme.result));
    expect(report).toMatchObject({
      releaseId: acme.r1.id,
      approvalSha: acme.r1.sha,
      producer: acme.remote,
    });
    expect(report.contracts).toHaveLength(2);
    for (const [name, version] of [
      [payments, '3.0.0'],
      [orders, '1.8.3'],
    ]) {
      expect(report.contracts).toContainEqual(
        expect.objectContaining({
          name,
          version,
          npm: { name: '@acme/' + name, registry: registryA },
        })
      );
    }
  }
);
Then(
  'the original R1 record in Git retains both Payments associations and attributes no PR to Orders',
  ({ acme }) => {
    const approved = JSON.parse(acme.git('show', acme.r1.sha + ':' + record));
    for (const { contracts } of [approved, JSON.parse(acme.result.stdout)]) {
      expect(contracts.find((c: { name: string }) => c.name === payments).sources).toEqual(
        acme.sources
      );
      expect(contracts.find((c: { name: string }) => c.name === orders).sources ?? []).toEqual([]);
    }
  }
);
Then('neither command changes files, Git refs or registry state', ({ acme }) => {
  acme.expectUnchanged();
  acme.expectOffline(2);
  expect(acme.state()).toEqual(acme.before);
});

Given(
  'the full authorized history contains only the initial project and an npm opt-in',
  ({ acme }) => {
    acme.config();
    acme.pair();
    acme.commit('First workspace');
    acme.manifest(payments, '2.4.0');
    acme.commit('Opt in to npm');
    acme.share();
    acme.remember();
  }
);
When('I run "contractual release list" and "contractual release plan"', ({ acme }) => {
  acme.runs = [acme.run(list), acme.run(plan)];
});
Then('both commands succeed with no approved releases and no pending deliveries', ({ acme }) => {
  expect(JSON.parse(success(acme.runs[0])).releases).toEqual([]);
  expect(JSON.parse(success(acme.runs[1])).pending).toEqual([]);
});
Then('no tag or upload is requested', ({ acme }) => {
  expect(tags(acme)).toBe('');
  acme.expectOffline(2);
  expect(acme.state()).toEqual(acme.before);
});
Given(
  'a shallow clone contains a later copy of the release record but lacks its introducing commit',
  ({ acme, clone }) => {
    acme.config();
    acme.pair();
    acme.commit('Set up');
    acme.r1 = acme.approve([payments]);
    acme.write('README.md', 'Another commit');
    acme.commit('Retain same release');
    acme.share();
    acme.other = clone('shallow', '--depth=1');
    expect(acme.other.git('rev-parse', '--is-shallow-repository')).toBe('true');
    expect(acme.other.git('rev-list', 'HEAD')).not.toContain(acme.r1.sha);
    expect(acme.other.read(record)).toEqual(acme.read(record));
  }
);
When(
  'I run "contractual release list" and "contractual release plan" in that clone',
  ({ acme }) => {
    acme.runs = [acme.other.run(list), acme.other.run(plan)];
  }
);
Then('both commands fail with instructions to obtain the missing history', ({ acme }) => {
  for (const run of acme.runs) {
    expect(run.status).not.toBe(0);
    expect(run.stderr).toMatch(shallowHint);
  }
});
Then('neither reports a new approval or an empty backlog', ({ acme }) => {
  for (const run of acme.runs) {
    const report = JSON.parse(run.stdout);
    expect(report.success).toBe(false);
    expect(report.releases).toBeUndefined();
    expect(report.pending).toBeUndefined();
  }
});
Then('the CLI makes no automatic fetch or registry write', ({ acme }) => {
  acme.other.expectOffline(2);
  acme.other.expectNoFetch();
  acme.other.expectUnchanged();
});

Given(
  'the supplied release identity identifies only a tagged draft outside the authorized branch',
  ({ acme }) => {
    acme.selector = draft(acme);
    acme.remember();
  }
);
Given(
  "the supplied release identity combines one approval's commit prefix with a different word set",
  ({ acme }) => {
    acme.config();
    acme.pair(true);
    acme.commit('Set up');
    acme.r1 = acme.approve([payments]);
    acme.approve([orders], nextWords);
    acme.selector = identity(acme.r1.sha, nextWords).id;
    acme.remember();
  }
);
Given(
  'the supplied release identity matches two approvals with the same short prefix and three words',
  ({ acme }) => {
    // Only an absolute path to a reviewed, self-contained Acme test bundle.
    // Its main branch must introduce two distinct .contractual/release.json
    // records with equal review words and equal seven-character display prefixes.
    // The disposable clone has no hooks, real credentials or network transports.
    const bundle = process.env.CONTRACTUAL_AMBIGUOUS_HISTORY;
    if (!bundle)
      throw new Error(
        'Missing Git fixture CONTRACTUAL_AMBIGUOUS_HISTORY with two matching display IDs'
      );
    if (!isAbsolute(bundle) || !lstatSync(bundle).isFile())
      throw new Error('Expected a local Git bundle file');
    acme.git('bundle', 'verify', bundle);
    acme.git('fetch', '--quiet', '--no-recurse-submodules', '--no-tags', bundle, 'refs/heads/main');
    acme.git('switch', '-q', '-C', 'main', 'FETCH_HEAD');
    acme.share();
    const seen = new Map<string, string>();
    const commits = acme.git('log', '--first-parent', '--format=%H', '--', record).split('\n');
    for (const sha of commits) {
      const introduction = acme.git('show', sha + ':' + record);
      const { words } = JSON.parse(introduction);
      const { id } = identity(sha, words);
      if (seen.has(id) && seen.get(id) !== introduction) {
        acme.selector = id;
        acme.r2 = identity(sha, words);
        break;
      }
      seen.set(id, introduction);
    }
    expect(acme.selector).toMatch(/^[0-9a-f]{7}(-[a-z]+){3}$/);
    acme.remember();
  }
);
When('I try to inspect and then publish that identity with the CLI', ({ acme }) => {
  acme.runs = ['inspect', 'publish'].map((action) => acme.run(command(action, acme.selector)));
});
Then('both operations report that the identity cannot establish a unique approval', ({ acme }) => {
  for (const run of acme.runs) {
    expect(run.status).not.toBe(0);
    expect(run.stderr).toContain(acme.selector);
    if (acme.selector === acme.r2?.id) expect(run.stderr).toMatch(/ambiguous|not unique|multiple/i);
    expect(run.stderr).toMatch(
      /ambiguous|unapproved|unknown release|not (?:found|approved|unique)|mismatch|no .*approval/i
    );
  }
});
Then('no tag, package or channel changes', ({ acme }) => expect(acme.state()).toEqual(acme.before));
Then('there is no upload attempt', ({ acme }) => acme.expectOffline(2));

Given(
  'R1 approves Payments and Orders for an empty registry with tagging enabled',
  async ({ acme }) => {
    const registry = (acme.registry = await Registry.start(acme.base));
    acme.config({}, true);
    acme.pair(true);
    acme.commit('Acme');
    acme.r1 = acme.approve([payments, orders], words, registry.url);
    for (const name of [payments, orders])
      expect((await registry.direct('/@acme%2f' + name)).status).toBe(404);
  }
);
Given('the bare Git remote has historical per-contract tags', ({ acme }) => {
  for (const name of [payments, orders])
    tag(acme, name + '-historical', acme.git('rev-parse', 'HEAD^'));
});
Given(
  /^the bare R1 release ID (is missing|points at a later commit carrying the same record)$/,
  ({ acme }, state) => {
    if (state !== 'is missing') {
      acme.write('README.md', 'Later change');
      const later = acme.commit('Retain the same record');
      acme.share();
      tag(acme, acme.r1.id, later);
    }
    acme.remember();
  }
);
When(
  'I run "contractual release plan" and then "contractual release publish" for R1',
  async ({ acme }) => {
    const registry = acme.registry!;
    acme.runs = [await acme.online(command('plan', acme.r1.id), registry.env('reader'))];
    expect(acme.state()).toEqual(acme.before);
    expect(writes(registry.requests)).toEqual([]);
    acme.runs.push(await acme.online(command('publish', acme.r1.id), registry.env('publisher')));
  }
);
Then('the plan leaves the Git remote and registry untouched', ({ acme }) => {
  expect(acme.runs[0].stdout + acme.runs[0].stderr).toContain(acme.r1.id);
  expect(acme.refs().remote).toEqual(acme.before.refs.remote);
  expect(writes(acme.registry!.requests)).toEqual([]);
});
Then(
  /^publication (stops before upload and identifies the missing required tag|reports a tag conflict before any upload)$/,
  ({ acme }, outcome: string) => {
    const { stderr, status } = acme.runs[1];
    expect(status).not.toBe(0);
    expect(stderr).toContain(acme.r1.id);
    expect(stderr).toMatch(/tag/i);
    expect(stderr).toMatch(
      outcome.startsWith('stops')
        ? /missing|required|not found/i
        : /conflict|mismatch|different|wrong/i
    );
    expect(writes(acme.registry!.requests)).toEqual([]);
  }
);
Then('all original tag names and full targets remain unchanged', ({ acme }) =>
  expect(acme.refs()).toEqual(acme.before.refs)
);

const notifications = 'notifications-api';
Given('Notifications 1.0.0 has a reviewed approval without a package manifest', ({ acme }) => {
  acme.contract(notifications, '1.0.0');
  acme.commit('Notifications');
});
Given(
  /^GitHub Releases are off and (the default group tag already points at the approved commit|tagging is explicitly disabled and there is no tag)$/,
  ({ acme }, policy: string) => {
    const enabled = policy.startsWith('the default');
    acme.config({}, enabled);
    acme.r1 = acme.approve([notifications]);
    if (enabled) tag(acme, acme.r1.id, acme.r1.sha);
    acme.remember();
  }
);
Given('this workspace has no Node, npm or registry credentials', ({ acme }) => {
  acme.isolate();
  acme.monitor();
});
When('I list the releases, plan delivery and run "contractual release publish"', ({ acme }) => {
  acme.runs = [list, plan, command('publish')].map((args) => acme.run(args));
});
Then('the approval is listed and delivery is complete', ({ acme }) => {
  const [history, plan, delivery] = acme.runs.map((run) => JSON.parse(success(run)));
  expect(history.releases).toMatchObject([{ releaseId: acme.r1.id, approvalSha: acme.r1.sha }]);
  expect(plan.pending).toEqual([]);
  expect(delivery).toMatchObject({
    publishStatus: 'complete',
    published: false,
    publishedPackages: [],
  });
});
Then(
  /^the remote retains (one tag named exactly by the release ID|no tags)$/,
  ({ acme }, expected) => {
    expect(tags(acme)).toBe(expected === 'no tags' ? '' : acme.r1.id + ' ' + acme.r1.sha);
  }
);
Then('there is no package operation, registry request or GitHub download', ({ acme }) => {
  acme.expectOffline(3);
  acme.expectNoPackageTools();
  expect(acme.state()).toEqual(acme.before);
});
