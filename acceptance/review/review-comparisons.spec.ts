import {
  test as base,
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
import { Feature } from '../mapper/mapper.js';
import { stringify } from 'yaml';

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

function checkPaymentsCompatibility(acme: Checkout) {
  acme.run(breaking);
}

Feature(base, 'acceptance/features/review-comparisons.feature', ({ test, Scenario, Examples }) => {
  for (const example of Examples('Compare the actual files at a selected revision')) {
    test(...example, async ({ Given, And, When, Then, row, acme }) => {
      await Given('R1 approved Payments 2.4.0', () => approved(acme));
      await And('a later commit added "currency" in a nested Payments document', () => {
        acme.money(['currency']);
        acme.commit('Add optional currency');
      });
      await And('R2 then approved only Orders with that field still present', () => {
        acme.r2 = acme.approve([orders], nextWords);
        acme.git('branch', 'orders-reviewed', acme.r2.sha);
      });
      await And(
        'the working copy alone adds "tax" to Payments without changing version 2.4.0',
        () => {
          acme.money(['currency', 'tax']);
        }
      );
      await When(`I run "contractual contract diff" for Payments ${row.selection}`, () => {
        const choice = row.selection;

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
      });
      await Then(`the comparison uses the entrypoint and references from ${row.baseline}`, () => {
        const baseline = row.baseline;

        const sha = baseline === 'R1' ? acme.r1.sha : acme.r2.sha;
        expect(acme.git('show', sha + ':' + root(payments) + 'openapi.yaml')).toContain(
          'components/Money.yaml'
        );
        expect(acme.git('show', sha + ':' + money).includes('currency')).toBe(baseline === 'R2');
        expect(comparison(acme.result).baseSha).toBe(sha);
      });
      await And(
        `the report shows the addition of "tax" and ${row.result} the addition of "currency"`,
        () => {
          const outcome = row.result;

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
      await And(
        'the comparison uses local Git history without fetching or writing snapshots',
        () => {
          acme.expectNoFetch();
          acme.expectUnchanged();
          acme.expectOffline(1);
        }
      );
    });
  }

  test(
    ...Scenario('Shallow history hides an earlier approval'),
    async ({ Given, When, Then, And, acme, clone }) => {
      await Given('a shallow clone lacks the ancestor that approved Payments', () => {
        approved(acme);
        acme.money(['tax']);
        acme.commit('Add tax');
        acme.share();
        acme.other = clone('shallow', '--depth=1');
        expect(acme.other.git('rev-parse', '--is-shallow-repository')).toBe('true');
        expect(acme.other.git('rev-list', 'HEAD')).not.toContain(acme.r1.sha);
      });
      await When('I request the default Payments diff', () => {
        acme.other.run(diff);
      });
      await Then('the command fails with instructions to obtain the missing history', () => {
        expect(acme.other.result.status).not.toBe(0);
        expect(acme.other.result.stderr).toMatch(shallowHint);
      });
      await And('it neither fetches history nor reports Payments as new or compatible', () => {
        acme.other.expectNoFetch();
        acme.other.expectUnchanged();
        expect(acme.other.result.stdout).not.toMatch(
          /:\s*"(?:new|compatible)"|"compatible"\s*:\s*true/
        );
      });
      await When('I fetch the missing history and repeat the comparison', () => {
        acme.other.git('fetch', '--quiet', '--unshallow', 'origin');
        expect(acme.other.git('rev-parse', '--is-shallow-repository')).toBe('false');
        acme.other.run(diff);
      });
      await Then('the findings agree with an independent full clone', () => {
        const full = clone('full');
        const actual = comparison(acme.other.result);
        expect(actual.baseSha).toBe(acme.r1.sha);
        expect(JSON.stringify(actual.findings)).toContain('tax');
        expect(actual.findings).toEqual(comparison(full.run(diff)).findings);
      });
    }
  );

  test(
    ...Scenario('The first local diff has no predecessor'),
    async ({ Given, When, Then, acme }) => {
      await Given('full history proves Inventory is new with initial version 1.0.0', () => {
        approved(acme);
        acme.contract(inventory, '1.0.0');
      });
      await When('I request the default Inventory diff', () => {
        acme.run(['contract', 'diff', inventory, '--format', 'json']);
      });
      await Then(
        'the report identifies Inventory as new and contains no synthetic schema comparison',
        () => {
          const report = comparison(acme.result);
          expect(report).toMatchObject({ contract: inventory, status: 'new', findings: [] });
          expect(report.suggestedBump).toBeFalsy();
        }
      );
    }
  );

  test(
    ...Scenario('A finding and a failing gate have different outcomes'),
    async ({ Given, And, When, Then, acme }) => {
      await Given('the approved Payments contract includes GET /legacy-payments', () =>
        approved(acme)
      );
      await And('the working copy removes that route', () =>
        acme.write(root(payments) + 'openapi.yaml', stringify(api(payments, '2.4.0', false)))
      );
      await When('I run "contractual contract diff" for Payments', () => {
        acme.run(diff);
      });
      await Then(
        'the report identifies the removed route as breaking without failing the gate',
        () => {
          success(acme.result);
          removed(acme.result);
        }
      );
      await When('I run "contractual contract breaking" for Payments', () =>
        checkPaymentsCompatibility(acme)
      );
      await Then('the command fails the compatibility policy for the removed route', () => {
        expect(acme.result.status).toBe(1);
        removed(acme.result);
      });
    }
  );

  for (const example of Examples(
    'Distinguish a completed comparison from an operational failure'
  )) {
    test(...example, async ({ Given, When, Then, row, acme }) => {
      await Given(`the working copy of an approved Payments contract ${row.change}`, () => {
        const change = row.change;

        approved(acme);
        if (change.startsWith('adds')) acme.money(['tax']);
        else if (change.startsWith('makes')) acme.money([], true);
        else acme.remove(money);
      });
      await When('I run "contractual contract breaking" for Payments', () =>
        checkPaymentsCompatibility(acme)
      );
      await Then(`the process reports ${row.outcome}`, () => {
        const outcome = row.outcome;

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
      });
    });
  }
});
