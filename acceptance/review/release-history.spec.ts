import {
  test as base,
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
import { Feature } from '../mapper/mapper.js';
import { lstatSync, renameSync, symlinkSync, writeFileSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';
import { Registry, writes } from '../registry/verdaccio.js';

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

// Use the test-only bridge for Git's display-ID inputs. The shipping CLI
// still parses the real Git log, reads every record and makes the decision.
function fixtureGit(checkout: Checkout, ...introductions: string[]) {
  const bridge = process.env.CONTRACTUAL_NATIVE_TEST_BRIDGE;
  if (!bridge || !isAbsolute(bridge)) throw new Error('Expected the native test bridge');
  const bin = join(checkout.dir, '..', 'bin');
  renameSync(join(bin, 'git'), join(bin, 'git.native'));
  writeFileSync(join(bin, 'introductions'), introductions.join('\n'), { flag: 'wx' });
  symlinkSync(bridge, join(bin, 'git'));
}

const notifications = 'notifications-api';

Feature(base, 'acceptance/features/release-history.feature', ({ test, Scenario, Examples }) => {
  test(
    ...Scenario('A later proposal replaces the file but preserves both approvals'),
    async ({ Given, And, When, Then, acme }) => {
      await Given(
        'a side branch contains an unmerged Inventory proposal and a matching tag',
        () => {
          draft(acme);
        }
      );
      await And(
        'a reviewed squash on the authorized branch introduces R1 with the words "brave-silver-ocean"',
        () => {
          const label = 'brave-silver-ocean';

          acme.selector = label;
          acme.money(['currency']);
          acme.sources.push({ pr: 101, commit: acme.commit('Add currency (#101)') });
          acme.money(['currency', 'tax']);
          acme.sources.push({ pr: 102, commit: acme.commit('Amend Payments (#102)') });
          acme.git('switch', '-qc', 'r1-proposal');
        }
      );
      await And('R1 approves these members for registry A without a tag', (table) => {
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
      await And(
        'R1 records both Payments source PRs and the full commits landing their changes, including an amendment',
        () => {
          expect(acme.data(record).contracts[0].sources).toEqual(acme.sources);
        }
      );
      await And('Orders has no verified source PR', () =>
        expect(acme.data(record).contracts[1].sources).toBeUndefined()
      );
      await And(
        'a later commit changes Payments while retaining the same .contractual/release.json',
        () => {
          acme.money(['currency', 'tax', 'fee']);
          acme.commit('Introduce fee');
        }
      );
      await And(
        'a reviewed merge introduces R2 by replacing that file with Payments 3.1.0 for registry B',
        () => {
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
      await When('I run "contractual release list"', () => {
        acme.run(list);
      });
      await Then(
        'the only approvals are R1 and R2, each listed once at its introducing commit',
        () => {
          const { releases } = JSON.parse(success(acme.result));
          expect(releases).toHaveLength(2);
          for (const { sha, id } of [acme.r1, acme.r2])
            expect(releases).toContainEqual(
              expect.objectContaining({ releaseId: id, approvalSha: sha })
            );
        }
      );
      await And(
        'R1\'s ID is the first seven hexadecimal characters of its squash commit followed by "-brave-silver-ocean"',
        () => {
          const suffix = '-brave-silver-ocean';

          const row = JSON.parse(acme.result.stdout).releases.find(
            (item: { approvalSha: string }) => item.approvalSha === acme.r1.sha
          );
          expect(row.releaseId).toBe(acme.r1.sha.substring(0, 7) + suffix);
        }
      );
      await When('I run "contractual release inspect" for R1 by its ID', () => {
        acme.run(command('inspect', acme.r1.id));
      });
      await Then(
        "I see R1's full approval SHA, producer and both original package versions at A",
        () => {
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
      await And(
        'the original R1 record in Git retains both Payments associations and attributes no PR to Orders',
        () => {
          const approved = JSON.parse(acme.git('show', acme.r1.sha + ':' + record));
          for (const { contracts } of [approved, JSON.parse(acme.result.stdout)]) {
            expect(contracts.find((c: { name: string }) => c.name === payments).sources).toEqual(
              acme.sources
            );
            expect(
              contracts.find((c: { name: string }) => c.name === orders).sources ?? []
            ).toEqual([]);
          }
        }
      );
      await And('neither command changes files, Git refs or registry state', () => {
        acme.expectUnchanged();
        acme.expectOffline(2);
        expect(acme.state()).toEqual(acme.before);
      });
    }
  );

  test(
    ...Scenario('A project with complete history has never approved a release'),
    async ({ Given, When, Then, And, acme }) => {
      await Given(
        'the full authorized history contains only the initial project and an npm opt-in',
        () => {
          acme.config();
          acme.pair();
          acme.commit('First workspace');
          acme.manifest(payments, '2.4.0');
          acme.commit('Opt in to npm');
          acme.share();
          acme.remember();
        }
      );
      await When('I run "contractual release list" and "contractual release plan"', () => {
        acme.runs = [acme.run(list), acme.run(plan)];
      });
      await Then(
        'both commands succeed with no approved releases and no pending deliveries',
        () => {
          expect(JSON.parse(success(acme.runs[0])).releases).toEqual([]);
          expect(JSON.parse(success(acme.runs[1])).pending).toEqual([]);
        }
      );
      await And('no tag or upload is requested', () => {
        expect(tags(acme)).toBe('');
        acme.expectOffline(2);
        expect(acme.state()).toEqual(acme.before);
      });
    }
  );

  test(
    ...Scenario('A shallow checkout hides the approval that introduced the current record'),
    async ({ Given, When, Then, And, acme, clone }) => {
      await Given(
        'a shallow clone contains a later copy of the release record but lacks its introducing commit',
        () => {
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
      await When(
        'I run "contractual release list" and "contractual release plan" in that clone',
        () => {
          acme.runs = [acme.other.run(list), acme.other.run(plan)];
        }
      );
      await Then('both commands fail with instructions to obtain the missing history', () => {
        for (const run of acme.runs) {
          expect(run.status).not.toBe(0);
          expect(run.stderr).toMatch(shallowHint);
        }
      });
      await And('neither reports a new approval or an empty backlog', () => {
        for (const run of acme.runs) {
          const report = JSON.parse(run.stdout);
          expect(report.success).toBe(false);
          expect(report.releases).toBeUndefined();
          expect(report.pending).toBeUndefined();
        }
      });
      await And('the CLI makes no automatic fetch or registry write', () => {
        acme.other.expectOffline(2);
        acme.other.expectNoFetch();
        acme.other.expectUnchanged();
      });
    }
  );

  for (const example of Examples('A plausible name cannot authorize a different approval')) {
    test(...example, async ({ Given, When, Then, And, row, acme, clone }) => {
      let expectedRuns = 2;
      await Given(`the supplied release identity ${row.problem}`, () => {
        switch (row.problem) {
          case 'identifies only a tagged draft outside the authorized branch':
            acme.selector = draft(acme);
            acme.remember();

            break;
          case "combines one approval's commit prefix with a different word set":
            acme.config();
            acme.pair(true);
            acme.commit('Set up');
            acme.r1 = acme.approve([payments]);
            acme.approve([orders], nextWords);
            acme.selector = identity(acme.r1.sha, nextWords).id;
            acme.remember();

            break;
          case 'matches two approvals with the same short prefix and three words': {
            const bundle = process.env.CONTRACTUAL_AMBIGUOUS_HISTORY;
            if (bundle === undefined) {
              acme.config();
              acme.pair(true);
              acme.commit('Set up');
              const first = acme.approve([payments]);
              const single = clone('single');
              fixtureGit(single, first.sha);
              const selector = 'a83f912-' + words;
              const inspected = JSON.parse(success(single.run(command('inspect', selector))));
              expect(inspected).toMatchObject({
                releaseId: selector,
                approvalSha: 'a83f912' + '1'.repeat(33),
                contracts: [expect.objectContaining({ name: payments })],
              });
              single.expectOffline(1);
              single.expectUnchanged();

              const second = acme.approve([orders]);
              fixtureGit(acme, first.sha, second.sha);
              const { releases } = JSON.parse(success(acme.run(list)));
              expectedRuns++;
              expect(releases).toMatchObject([
                {
                  releaseId: selector,
                  approvalSha: 'a83f912' + '2'.repeat(33),
                  contracts: [expect.objectContaining({ name: orders })],
                },
                {
                  releaseId: selector,
                  approvalSha: inspected.approvalSha,
                  contracts: [expect.objectContaining({ name: payments })],
                },
              ]);
              acme.selector = selector;
              acme.r2 = identity(releases[0].approvalSha, words);
              acme.remember();
              break;
            }
            // Only an absolute path to a reviewed, self-contained Acme test bundle.
            // Its main branch must introduce two distinct .contractual/release.json
            // records with equal review words and equal seven-character display prefixes.
            // The disposable clone has no hooks, real credentials or network transports.
            if (!isAbsolute(bundle) || !lstatSync(bundle).isFile())
              throw new Error('Expected a local Git bundle file');
            acme.git('bundle', 'verify', bundle);
            acme.git(
              'fetch',
              '--quiet',
              '--no-recurse-submodules',
              '--no-tags',
              bundle,
              'refs/heads/main'
            );
            acme.git('switch', '-q', '-C', 'main', 'FETCH_HEAD');
            acme.share();
            const seen = new Map<string, string>();
            const commits = acme
              .git('log', '--first-parent', '--format=%H', '--', record)
              .split('\n');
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

            break;
          }
          default:
            throw new Error('Unknown problem: ' + row.problem);
        }
      });
      await When('I try to inspect and then publish that identity with the CLI', () => {
        acme.runs = ['inspect', 'publish'].map((action) =>
          acme.run(command(action, acme.selector))
        );
      });
      await Then(
        'both operations report that the identity cannot establish a unique approval',
        () => {
          for (const run of acme.runs) {
            expect(run.status).not.toBe(0);
            expect(run.stderr).toContain(acme.selector);
            if (acme.selector === acme.r2?.id) {
              expect(run.stderr).toMatch(/ambiguous|not unique|multiple/i);
              const result = JSON.parse(run.stdout);
              expect(result.success).toBe(false);
              expect(result.error).toMatch(/ambiguous|not unique|multiple/i);
              expect(result.approvalSha).toBeUndefined();
              expect(result.releases).toBeUndefined();
            }
            expect(run.stderr).toMatch(
              /ambiguous|unapproved|unknown release|not (?:found|approved|unique)|mismatch|no .*approval/i
            );
          }
        }
      );
      await And('no tag, package or channel changes', () =>
        expect(acme.state()).toEqual(acme.before)
      );
      await And('there is no upload attempt', () => {
        acme.expectOffline(expectedRuns);
        acme.expectNoPackageTools();
        acme.expectUnchanged();
      });
    });
  }

  for (const example of Examples('A missing or misplaced group tag stops publication')) {
    test(...example, async ({ Given, And, When, Then, row, acme }) => {
      await Given(
        'R1 approves Payments and Orders for an empty registry with tagging enabled',
        async () => {
          const registry = (acme.registry = await Registry.start(acme.base));
          acme.config({}, true);
          acme.pair(true);
          acme.commit('Acme');
          acme.r1 = acme.approve([payments, orders], words, registry.url);
          for (const name of [payments, orders])
            expect((await registry.direct('/@acme%2f' + name)).status).toBe(404);
        }
      );
      await And('the bare Git remote has historical per-contract tags', () => {
        for (const name of [payments, orders])
          tag(acme, name + '-historical', acme.git('rev-parse', 'HEAD^'));
      });
      await And(`the bare R1 release ID ${row['tag state']}`, () => {
        const state = row['tag state'];

        if (state !== 'is missing') {
          acme.write('README.md', 'Later change');
          const later = acme.commit('Retain the same record');
          acme.share();
          tag(acme, acme.r1.id, later);
        }
        acme.remember();
      });
      await When(
        'I run "contractual release plan" and then "contractual release publish" for R1',
        async () => {
          const registry = acme.registry!;
          acme.runs = [await acme.online(command('plan', acme.r1.id), registry.env('reader'))];
          expect(acme.state()).toEqual(acme.before);
          expect(writes(registry.requests)).toEqual([]);
          acme.runs.push(
            await acme.online(command('publish', acme.r1.id), registry.env('publisher'))
          );
        }
      );
      await Then('the plan leaves the Git remote and registry untouched', () => {
        expect(acme.runs[0].stdout + acme.runs[0].stderr).toContain(acme.r1.id);
        expect(acme.refs().remote).toEqual(acme.before.refs.remote);
        expect(writes(acme.registry!.requests)).toEqual([]);
      });
      await And(`publication ${row.outcome}`, () => {
        const outcome = row.outcome;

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
      });
      await And('all original tag names and full targets remain unchanged', () =>
        expect(acme.refs()).toEqual(acme.before.refs)
      );
    });
  }

  for (const example of Examples('Notifications stays in Git with no npm distribution')) {
    test(...example, async ({ Given, And, When, Then, row, acme }) => {
      await Given('Notifications 1.0.0 has a reviewed approval without a package manifest', () => {
        acme.contract(notifications, '1.0.0');
        acme.commit('Notifications');
      });
      await And(`GitHub Releases are off and ${row['tag policy']}`, () => {
        const policy = row['tag policy'];

        const enabled = policy.startsWith('the default');
        acme.config({}, enabled);
        acme.r1 = acme.approve([notifications]);
        if (enabled) tag(acme, acme.r1.id, acme.r1.sha);
        acme.remember();
      });
      await And('this workspace has no Node, npm or registry credentials', () => {
        acme.isolate();
        acme.monitor();
      });
      await When('I list the releases, plan delivery and run "contractual release publish"', () => {
        acme.runs = [list, plan, command('publish')].map((args) => acme.run(args));
      });
      await Then('the approval is listed and delivery is complete', () => {
        const [history, plan, delivery] = acme.runs.map((run) => JSON.parse(success(run)));
        expect(history.releases).toMatchObject([
          { releaseId: acme.r1.id, approvalSha: acme.r1.sha },
        ]);
        expect(plan.pending).toEqual([]);
        expect(delivery).toMatchObject({
          publishStatus: 'complete',
          published: false,
          publishedPackages: [],
        });
      });
      await And(`the remote retains ${row.tags}`, () => {
        const expected = row.tags;

        expect(tags(acme)).toBe(expected === 'no tags' ? '' : acme.r1.id + ' ' + acme.r1.sha);
      });
      await And('there is no package operation, registry request or GitHub download', () => {
        acme.expectOffline(3);
        acme.expectNoPackageTools();
        expect(acme.state()).toEqual(acme.before);
      });
    });
  }
});
