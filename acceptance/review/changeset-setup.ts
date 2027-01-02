import { root, payments, orders, inventory, registryA, type Checkout } from './acme.js';

const apply = ['changeset', 'apply', '-y'];

export function setupApprovedContracts(acme: Checkout) {
  acme.pair(true);
  acme.contract(inventory, '1.0.0');
  const documentation = { 'guide.md': 'docs/usage.md' };
  acme.config({
    [payments]: { documentation, syncVersion: true },
    [orders]: { documentation, syncVersion: false },
  });
  acme.write('.npmrc', '@acme:registry=' + registryA + '\n');
  for (const name of [orders, payments]) {
    acme.write(root(name) + 'guide.md', '# Guide\n');
    acme.write(root(name) + 'CHANGELOG.md', '# Changelog\n');
  }
  acme.commit('Initialize producer');
  acme.r1 = acme.approve([payments, orders, inventory]);
}

export function applyChangesets(acme: Checkout) {
  acme.remember();
  acme.run(apply);
}
