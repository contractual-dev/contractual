import {
  Given,
  When,
  Then,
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

const status = ['pre', 'status', '--format', 'json'];
const apply = ['changeset', 'apply', '-y'];
function guide(acme: Checkout, name: string) {
  acme.write(root(name) + 'guide.md', '# Updated ' + name + ' usage\n');
  propose(acme.dir, name + '.md', { [name]: 'patch' }, 'Update ' + name + ' usage');
}
Given("separate checkouts of Acme's stable and beta branches", ({ acme, clone }) => {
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
Given('Payments and Orders have pending changes on the beta branch', ({ acme }) => {
  guide(acme, payments);
  guide(acme, orders);
  acme.remember();
});
Given('I monitor registry writes during this journey', ({ acme }) => {
  for (const checkout of [acme, acme.other]) {
    checkout.isolate();
    checkout.monitor();
  }
});
When('I use "contractual pre enter" to enter beta on that branch', ({ acme }) => {
  acme.run(['pre', 'enter', 'beta']);
});
Then('the warning names both Payments and Orders', ({ acme }) => {
  const text = success(acme.result) + acme.result.stderr;
  expect(text).toMatch(/warn|pending/i);
  expect(text).toContain(payments);
  expect(text).toContain(orders);
});
Then('their pending changesets are preserved', ({ acme }) => {
  for (const name of [payments, orders]) {
    const path = changes + name + '.md';
    expect(acme.read(path)).toBe(acme.before.files[path]);
  }
});
When('I run "contractual pre status" in a fresh process in each checkout', ({ acme }) => {
  for (const checkout of [acme, acme.other]) {
    checkout.remember();
    checkout.run(status);
  }
});
Then(
  'the beta checkout reports project-wide beta mode and the stable checkout reports stable mode',
  ({ acme }) => {
    expect(JSON.parse(success(acme.result))).toMatchObject({ active: true, tag: 'beta' });
    expect(JSON.parse(success(acme.other.result))).toMatchObject({ active: false });
  }
);
Then('neither status check changes files or refs', ({ acme }) => {
  for (const checkout of [acme, acme.other]) expect(checkout.state()).toEqual(checkout.before);
});
When('I apply the pending changesets on the beta branch', ({ acme }) => {
  acme.run(apply);
});
Then('the first proposal records prerelease versions of both Payments and Orders', ({ acme }) => {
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
});
When('I prepare a stable Orders patch in the other checkout', ({ acme }) => {
  guide(acme.other, orders);
  acme.other.run(apply);
});
Then('the stable proposal has no beta suffix and the beta proposal is unchanged', ({ acme }) => {
  success(acme.other.result);
  expect(acme.other.data(record).contracts).toMatchObject([{ name: orders, version: '1.8.3' }]);
  expect(acme.read(record)).toBe(acme.before.files[record]);
  acme.other.remember();
});
When(
  'I run "contractual pre exit" in the beta checkout and complete the ordinary versioning steps',
  ({ acme }) => {
    success(acme.run(['pre', 'exit']));
    success(acme.run(apply));
  }
);
Then('a fresh status check confirms the project has left beta mode', ({ acme }) => {
  expect(JSON.parse(success(acme.run(status)))).toMatchObject({ active: false });
});
Then('the other checkout is unchanged', ({ acme }) =>
  expect(acme.other.state()).toEqual(acme.other.before)
);
Then('no step published a package or changed a registry channel', ({ acme }) => {
  acme.expectOffline(6);
  acme.other.expectOffline(2);
});
