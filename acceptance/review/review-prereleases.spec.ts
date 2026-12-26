import {
  test as base,
  expect,
  success,
  record,
  changes,
  root,
  payments,
  orders,
  propose,
  type Checkout,
} from './acme.js';
import { Feature } from '../mapper/mapper.js';

const status = ['pre', 'status', '--format', 'json'];

const apply = ['changeset', 'apply', '-y'];

function guide(acme: Checkout, name: string) {
  acme.write(root(name) + 'guide.md', '# Updated ' + name + ' usage\n');
  propose(acme.dir, name + '.md', { [name]: 'patch' }, 'Update ' + name + ' usage');
}

Feature(base, 'acceptance/features/review-prereleases.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Enter and leave beta on one branch'),
    async ({ Given, And, When, Then, acme, clone }) => {
      await Given("separate checkouts of Acme's stable and beta branches", () => {
        acme.pair(true);
        const docs = { documentation: { 'guide.md': 'docs/usage.md' } };
        acme.config({ [payments]: docs, [orders]: docs });
        for (const name of [payments, orders]) acme.write(root(name) + 'guide.md', '# Usage\n');
        acme.commit('Initialize Acme');
        acme.approve([payments, orders]);
        acme.other = clone('stable');
        acme.git('switch', '--quiet', '-c', 'beta');
        acme.config({ [payments]: docs, [orders]: docs }, false, 'beta');
        acme.commit('Track beta on its own branch');
        acme.share('beta');
      });
      await And('Payments and Orders have pending changes on the beta branch', () => {
        guide(acme, payments);
        guide(acme, orders);
        acme.remember();
      });
      await And('I monitor registry writes during this journey', () => {
        for (const checkout of [acme, acme.other]) {
          checkout.isolate();
          checkout.monitor();
        }
      });
      await When('I use "contractual pre enter" to enter beta on that branch', () => {
        acme.run(['pre', 'enter', 'beta']);
      });
      await Then('the warning names both Payments and Orders', () => {
        const text = success(acme.result) + acme.result.stderr;
        expect(text).toMatch(/warn|pending/i);
        expect(text).toContain(payments);
        expect(text).toContain(orders);
      });
      await And('their pending changesets are preserved', () => {
        for (const name of [payments, orders]) {
          const path = changes + name + '.md';
          expect(acme.read(path)).toBe(acme.before.files[path]);
        }
      });
      await When('I run "contractual pre status" in a fresh process in each checkout', () => {
        for (const checkout of [acme, acme.other]) {
          checkout.remember();
          checkout.run(status);
        }
      });
      await Then(
        'the beta checkout reports project-wide beta mode and the stable checkout reports stable mode',
        () => {
          expect(JSON.parse(success(acme.result))).toMatchObject({ active: true, tag: 'beta' });
          expect(JSON.parse(success(acme.other.result))).toMatchObject({ active: false });
        }
      );
      await And('neither status check changes files or refs', () => {
        for (const checkout of [acme, acme.other])
          expect(checkout.state()).toEqual(checkout.before);
      });
      await When('I apply the pending changesets on the beta branch', () => {
        acme.run(apply);
      });
      await Then(
        'the first proposal records prerelease versions of both Payments and Orders',
        () => {
          success(acme.result);
          const members = acme.data(record).contracts;
          expect(members).toHaveLength(2);
          expect(members).toContainEqual(
            expect.objectContaining({ name: payments, version: '2.4.1-beta.0' })
          );
          expect(members).toContainEqual(
            expect.objectContaining({ name: orders, version: '1.8.3-beta.0' })
          );
          acme.remember();
        }
      );
      await When('I prepare a stable Orders patch in the other checkout', () => {
        guide(acme.other, orders);
        acme.other.run(apply);
      });
      await Then(
        'the stable proposal has no beta suffix and the beta proposal is unchanged',
        () => {
          success(acme.other.result);
          expect(acme.other.data(record).contracts).toMatchObject([
            { name: orders, version: '1.8.3' },
          ]);
          expect(acme.read(record)).toBe(acme.before.files[record]);
          acme.other.remember();
        }
      );
      await When(
        'I run "contractual pre exit" in the beta checkout and complete the ordinary versioning steps',
        () => {
          success(acme.run(['pre', 'exit']));
          success(acme.run(apply));
        }
      );
      await Then('a fresh status check confirms the project has left beta mode', () => {
        expect(JSON.parse(success(acme.run(status)))).toMatchObject({ active: false });
      });
      await And('the other checkout is unchanged', () =>
        expect(acme.other.state()).toEqual(acme.other.before)
      );
      await And('no step published a package or changed a registry channel', () => {
        acme.expectOffline(6);
        acme.other.expectOffline(2);
      });
    }
  );
});
