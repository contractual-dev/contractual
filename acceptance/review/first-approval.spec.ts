import { Feature } from '../mapper/mapper.js';
import { test as base, expect, success, type Checkout, payments, root, record } from './acme.js';

const source = 'services/payments/openapi.yaml';
const document = 'openapi: 3.1.0\ninfo: {title: Payments, version: 2.4.0}\n';
const repository = 'acme/demo';

async function action(acme: Checkout, operation: string, request: object) {
  acme.begin(['action', operation]);
  await acme.complete(JSON.stringify({ protocolVersion: 1, repository, ...request }));
  return JSON.parse(success(acme.result));
}

Feature(base, 'acceptance/features/first-approval.feature', ({ test, Rule, Scenario }) => {
  Rule('Registration establishes a version without inventing a predecessor', () => {
    test(...Scenario('Review the first registration and the next service edit'), async ({
      acme, Given, When, Then, But,
    }) => {
      let baseSha: string, headSha: string, proposedMergeSha: string, approval: string;
      let review: Awaited<ReturnType<typeof action>>;
      let plan: {
        contracts: object[];
        files: { path: string; content: string | null }[];
      };
      await Given('a service has an unregistered OpenAPI document with GET /payments', () => {
        acme.git('remote', 'set-url', 'origin', 'https://github.com/' + repository + '.git');
        acme.write(source, document + "paths:\n  /payments:\n    get:\n      responses:\n        '200': {description: OK}\n");
        baseSha = acme.commit('Existing application');
      });
      await When('I register the existing document at 2.4.0 and review the registration PR', async () => {
        acme.git('switch', '-qc', 'adopt');
        success(acme.run(['project', 'init', '--name', payments, '--path', source, '--yes', '--initial-version', '2.4.0']));
        headSha = acme.commit('Register Payments');
        // Simulate the two-parent test merge without updating main.
        proposedMergeSha = acme.git('commit-tree', 'HEAD^{tree}', '-p', baseSha, '-p', headSha, '-m', 'Registration');
        review = await action(acme, 'check', { baseSha, headSha, proposedMergeSha });
      });
      await Then('Payments is initial at 2.4.0 with no comparison baseline or compatibility verdict', () => {
        expect(review.errors).toEqual([]);
        expect(review.decisions[payments]).toMatchObject({ status: 'initial', prior: '', next: '2.4.0' });
        expect(review.pr.results).toEqual([]);
        expect(review.cumulative).toMatchObject({ baselines: {}, results: [] });
        expect(review.findings).toEqual([]);
      });
      await When('the registration lands and I request the Version Contracts proposal', async () => {
        acme.git('switch', '-q', 'main');
        acme.git('merge', '--ff-only', proposedMergeSha);
        plan = await action(acme, 'proposal', {
          baseSha: proposedMergeSha, associations: [{ number: 1, mergeSha: proposedMergeSha, headSha }],
        });
      });
      await Then('it proposes exactly 2.4.0 with the registration PR as its source', () => {
        expect(plan.contracts).toEqual([{ name: payments, prior: '', next: '2.4.0' }]);
        const release = JSON.parse(plan.files.find((file) => file.path === record)!.content!);
        expect(release.contracts).toMatchObject([{
          name: payments, version: '2.4.0', prior: '',
          sources: [{ number: 1, mergeSha: proposedMergeSha, headSha }],
          changesets: [{ bump: 'initial', mergeSha: proposedMergeSha }],
        }]);
      });
      await But('it does not rewrite the service document or its version metadata', () => {
        expect(plan.files.map((f) => f.path).sort()).toEqual([
          root(payments) + 'CHANGELOG.md', record, '.contractual/changesets/initial-' + payments + '.md',
        ].sort());
        expect(acme.git('diff', baseSha, '--', source)).toBe('');
      });
      await When('I merge the proposal and remove GET /payments from the original document', () => {
        acme.git('switch', '-qc', 'contractual/version-contracts');
        for (const f of plan.files) {
          if (f.content === null) acme.remove(f.path);
          else acme.write(f.path, f.content);
        }
        const proposal = acme.commit('Version Contracts');
        acme.git('switch', '-q', 'main');
        acme.git('merge', '--no-ff', '-qm', 'Approve Payments', proposal);
        approval = acme.git('rev-parse', 'HEAD');
        acme.write(source, document + 'paths: {}\n');
        acme.run(['contract', 'diff', payments, '--format', 'json']);
      });
      await Then('the next comparison uses the approval commit and reports a breaking removal', () => {
        const report = JSON.parse(success(acme.result));
        expect(report).toMatchObject({ baseSha: approval, compatible: false, suggestedBump: 'major' });
        expect(report.findings).toContainEqual(expect.objectContaining({ code: 'path-removed', path: '/payments' }));
        acme.expectNoFetch();
        acme.expectOffline(4);
      });
    });
  });
});
