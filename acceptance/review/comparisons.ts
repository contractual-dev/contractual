import { stringify } from 'yaml';
import {
  Given,
  When,
  Then,
  expect,
  success,
  root,
  payments,
  orders,
  inventory,
  nextWords,
  shallowHint,
  api,
  type Checkout,
  type Run,
} from './acme.js';

const diff = ['contract', 'diff', payments, '--format', 'json'];
const breaking = ['contract', 'breaking', payments, '--format', 'json'];
const money = root(payments) + 'components/Money.yaml';

function approved(acme: Checkout) {
  acme.pair();
  acme.config();
  acme.commit('Set up Acme');
  acme.r1 = acme.approve([payments]);
}
function comparison(result: Run) {
  const report = JSON.parse(success(result));
  expect(report).toMatchObject({ command: 'contract diff', success: true });
  return report;
}

Given('R1 approved Payments 2.4.0', ({ acme }) => approved(acme));
Given('a later commit added "currency" in a nested Payments document', ({ acme }) => {
  acme.money(['currency']);
  acme.commit('Add optional currency');
});
Given('R2 then approved only Orders with that field still present', ({ acme }) => {
  acme.r2 = acme.approve([orders], nextWords);
  acme.git('branch', 'orders-reviewed', acme.r2.sha);
});
Given(
  'the working copy alone adds "tax" to Payments without changing version 2.4.0',
  ({ acme }) => {
    acme.money(['currency', 'tax']);
  }
);
When(
  /^I run "contractual contract diff" for Payments (without --since|with --since naming the R2 branch|with --since naming the R2 commit|with --since naming the R2 tag|with --since naming the R2 ID|with --since naming a tagless R2 ID)$/,
  ({ acme }, choice: string) => {
    const revision = choice.endsWith('branch')
      ? 'orders-reviewed'
      : choice.endsWith('commit')
        ? acme.r2.sha
        : choice.endsWith('tag')
          ? 'orders-reviewed-tag'
          : acme.r2.id;
    if (choice.endsWith('tag') || choice.endsWith('the R2 ID'))
      acme.git('tag', revision, acme.r2.sha);
    acme.run([...diff, ...(choice === 'without --since' ? [] : ['--since', revision])]);
  }
);
Then(/^the comparison uses the entrypoint and references from (R1|R2)$/, ({ acme }, baseline) => {
  const sha = baseline === 'R1' ? acme.r1.sha : acme.r2.sha;
  expect(acme.git('show', sha + ':' + root(payments) + 'openapi.yaml')).toContain(
    'components/Money.yaml'
  );
  expect(acme.git('show', sha + ':' + money).includes('currency')).toBe(baseline === 'R2');
  expect(comparison(acme.result).baseSha).toBe(sha);
});
Then(
  /^the report shows the addition of "tax" and (shows|omits) the addition of "currency"$/,
  ({ acme }, outcome) => {
    const findings = comparison(acme.result).findings;
    const added = (field: string) =>
      expect.objectContaining({
        code: expect.stringMatching(/add/i),
        location: expect.stringContaining(field),
      });
    expect(findings).toContainEqual(added('tax'));
    if (outcome === 'shows') expect(findings).toContainEqual(added('currency'));
    else expect(JSON.stringify(findings)).not.toContain('currency');
  }
);
Then('the comparison uses local Git history without fetching or writing snapshots', ({ acme }) => {
  acme.expectNoFetch();
  acme.expectUnchanged();
  acme.expectOffline(1);
});

Given('a shallow clone lacks the ancestor that approved Payments', ({ acme, clone }) => {
  approved(acme);
  acme.money(['tax']);
  acme.commit('Add tax');
  acme.share();
  acme.other = clone('shallow', '--depth=1');
  expect(acme.other.git('rev-parse', '--is-shallow-repository')).toBe('true');
  expect(acme.other.git('rev-list', 'HEAD')).not.toContain(acme.r1.sha);
});
When('I request the default Payments diff', ({ acme }) => {
  acme.other.run(diff);
});
Then('the command fails with instructions to obtain the missing history', ({ acme }) => {
  expect(acme.other.result.status).not.toBe(0);
  expect(acme.other.result.stderr).toMatch(shallowHint);
});
Then('it neither fetches history nor reports Payments as new or compatible', ({ acme }) => {
  acme.other.expectNoFetch();
  acme.other.expectUnchanged();
  expect(acme.other.result.stdout).not.toMatch(/:\s*"(?:new|compatible)"|"compatible"\s*:\s*true/);
});
When('I fetch the missing history and repeat the comparison', ({ acme }) => {
  acme.other.git('fetch', '--quiet', '--unshallow', 'origin');
  expect(acme.other.git('rev-parse', '--is-shallow-repository')).toBe('false');
  acme.other.run(diff);
});
Then('the findings agree with an independent full clone', ({ acme, clone }) => {
  const full = clone('full');
  const actual = comparison(acme.other.result);
  expect(actual.baseSha).toBe(acme.r1.sha);
  expect(JSON.stringify(actual.findings)).toContain('tax');
  expect(actual.findings).toEqual(comparison(full.run(diff)).findings);
});

Given('full history proves Inventory is new with initial version 1.0.0', ({ acme }) => {
  approved(acme);
  acme.contract(inventory, '1.0.0');
});
When('I request the default Inventory diff', ({ acme }) => {
  acme.run(['contract', 'diff', inventory, '--format', 'json']);
});
Then(
  'the report identifies Inventory as new and contains no synthetic schema comparison',
  ({ acme }) => {
    const report = comparison(acme.result);
    expect(report).toMatchObject({ contract: inventory, status: 'new', findings: [] });
    expect(report.suggestedBump).toBeFalsy();
  }
);
Given(/^the approved Payments contract includes GET \/legacy-payments$/, ({ acme }) =>
  approved(acme)
);
Given('the working copy removes that route', ({ acme }) =>
  acme.write(root(payments) + 'openapi.yaml', stringify(api(payments, '2.4.0', false)))
);
When('I run "contractual contract diff" for Payments', ({ acme }) => {
  acme.run(diff);
});
function removed(result: Run) {
  const findings = JSON.parse(result.stdout).findings;
  expect(findings).toContainEqual(
    expect.objectContaining({
      severity: 'breaking',
      code: expect.stringMatching(/remov|delet/i),
      location: expect.stringContaining('legacy-payments'),
    })
  );
}
Then('the report identifies the removed route as breaking without failing the gate', ({ acme }) => {
  success(acme.result);
  removed(acme.result);
});
When('I run "contractual contract breaking" for Payments', ({ acme }) => {
  acme.run(breaking);
});
Then('the command fails the compatibility policy for the removed route', ({ acme }) => {
  expect(acme.result.status).toBe(1);
  removed(acme.result);
});
Given(
  /^the working copy of an approved Payments contract (adds an optional request field|makes an optional request field required|has a missing local reference)$/,
  ({ acme }, change: string) => {
    approved(acme);
    if (change.startsWith('adds')) acme.money(['tax']);
    else if (change.startsWith('makes')) acme.money([], true);
    else acme.remove(money);
  }
);
Then(
  /^the process reports (a successful compatibility check|a policy failure|an operational error with no verdict)$/,
  ({ acme }, outcome: string) => {
    const { status, stdout, stderr } = acme.result;
    expect(stdout, stderr).not.toBe('');
    const result = JSON.parse(stdout);
    if (outcome.startsWith('an operational')) {
      expect(status).toBe(2);
      expect(result.compatible).toBeUndefined();
      expect(stderr).toContain('Money.yaml');
    } else {
      const compatible = outcome.startsWith('a successful');
      expect(status).toBe(compatible ? 0 : 1);
      expect(result.compatible).toBe(compatible);
      if (!compatible) expect(JSON.stringify(result.findings)).toMatch(/note/);
    }
  }
);
