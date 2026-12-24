import {
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  unlinkSync,
  writeFileSync,
} from 'node:fs';
import { dirname, join } from 'node:path';
import { parse, stringify } from 'yaml';
import { Given, When, Then, expect, type Project } from '../support/project.js';

const payments = 'payments-api';
const orders = 'orders-api';
const appManifest = '{"name":"@acme/checkout","private":true,"version":"9.0.0"}\n';

function path(project: Project, name: string, file: string) {
  return join(project.dir, '.contractual/contracts', name, file);
}

function onlyContract(project: Project) {
  const names = readdirSync(join(project.dir, '.contractual/contracts'));
  expect(names).toHaveLength(1);
  return names[0];
}

// Each entrypoint references a component which in turn references another local file.
function originals(name: string): Record<string, string> {
  const amount = { $ref: './components/Money.json' };
  const api = {
    openapi: '3.0.3',
    info: { title: name, version: name === payments ? '2.4.0' : '1.0.0' },
    paths: {},
    components: { schemas: { Amount: amount } },
  };
  const schema = { type: 'object', properties: { price: amount } };
  const entry: Record<string, string> =
    name === payments
      ? { 'openapi.yaml': '# Original Payments API\n' + stringify(api) }
      : name === orders
        ? { 'openapi.json': JSON.stringify(api, null, 2) + '\n' }
        : { 'schema.json': JSON.stringify(schema) + '\n' };
  return {
    ...entry,
    'components/Money.json':
      '{"type":"object","properties":{"currency":{"$ref":"../common/Currency.json"}}}\n',
    'common/Currency.json': '{"type":"string","enum":["USD","EUR"]}\n',
  };
}

function writeOriginals(project: Project, name: string) {
  for (const [file, bytes] of Object.entries(originals(name))) {
    const target = path(project, name, file);
    mkdirSync(dirname(target), { recursive: true });
    writeFileSync(target, bytes);
  }
}

function expectVersion(project: Project, name: string, version: string) {
  expect(JSON.parse(readFileSync(path(project, name, 'version.json'), 'utf8'))).toEqual({
    version,
  });
}

function expectUnattended(project: Project) {
  const { stdout, stderr } = project.result;
  expect(stdout + '\n' + stderr).not.toMatch(/\?|[yn]\/[yn]|press enter|\bcustom version\b/i);
  project.expectOffline(1);
}

async function declineNpm(project: Project, answer: string) {
  project.answer(answer);
  await project.prompt(/\bnpm\b.*(?:\?|[yn]\/[yn])/i);
  await project.complete('n');
}

Given('the application already has a root package.json', ({ project }) => {
  writeFileSync(join(project.dir, 'package.json'), appManifest);
});

Given('the Payments OpenAPI document declares version 2.4.0', ({ project }) => {
  writeOriginals(project, payments);
});

When('I run "contractual project init" interactively for Payments', ({ project }) => {
  project.begin(['project', 'init', '--name', payments]);
});

Then('I can choose 2.4.0, 0.1.0 or a custom version', async ({ project }) => {
  await project.prompt(/2\.4\.0/);
  await project.prompt(/0\.1\.0/);
  await project.prompt(/\bcustom\b/i);
  expect(existsSync(path(project, payments, 'version.json'))).toBe(false);
});

When('I confirm 2.4.0 and decline npm setup', async ({ project }) => {
  await declineNpm(project, '2.4.0');
});

Then(/^\.contractual\/contracts\/payments-api\/version\.json records 2\.4\.0$/, ({ project }) => {
  expect(project.result.status, project.result.stderr).toBe(0);
  expectVersion(project, payments, '2.4.0');
  project.expectOffline(1);
});

Then('Payments has no package.json and the application manifest is unchanged', ({ project }) => {
  expect(existsSync(path(project, payments, 'package.json'))).toBe(false);
  expect(readFileSync(join(project.dir, 'package.json'), 'utf8')).toBe(appManifest);
});

When('I initialize Payments unattended with {string}', ({ project }, option: string) => {
  project.run(['project', 'init', '--name', payments, ...option.split(' '), '-y']);
});

Then('setup records 1.0.0 without prompting', ({ project }) => {
  expect(project.result.status, project.result.stderr).toBe(0);
  expectUnattended(project);
  expectVersion(project, payments, '1.0.0');
});

Then('the OpenAPI document still declares 2.4.0', ({ project }) => {
  const document = parse(readFileSync(path(project, payments, 'openapi.yaml'), 'utf8'));
  expect(document.info.version).toBe('2.4.0');
});

Given('an OpenAPI document with a valid version', ({ project }) =>
  writeOriginals(project, payments)
);

When(
  /^I run "contractual (project init|contract add)" unattended with every required input except --initial-version$/,
  ({ project }, command: string) => {
    if (command === 'contract add') mkdirSync(join(project.dir, '.contractual/changesets'));
    project.run([...command.split(' '), '--name', payments, '-y']);
  }
);

Then('setup fails without prompting and identifies the missing option', ({ project }) => {
  const { status, stderr } = project.result;
  expect(status).not.toBe(0);
  expect(stderr).toContain('--initial-version');
  expect(stderr).toMatch(/\brequired\b|\bmissing\b|\bmust (?:supply|provide|specify)\b/i);
  expectUnattended(project);
});

Then('no initial version is inferred', ({ project }) => {
  expect(existsSync(path(project, payments, 'version.json'))).toBe(false);
  project.expectUnchanged();
});

Given('an initialized workspace and the original {word} files', ({ project }, name: string) => {
  mkdirSync(join(project.dir, '.contractual/changesets'), { recursive: true });
  writeOriginals(project, name);
});

When(
  /^I use "contractual contract add" to (confirm the document version|enter the custom version|confirm the suggested) ([\d.]+) and decline npm setup$/,
  async ({ project }, choice: string, version: string) => {
    const name = onlyContract(project);
    project.begin(['contract', 'add', '--name', name]);
    const custom = choice === 'enter the custom version';
    await project.prompt(custom ? /\bcustom\b/i : new RegExp(version.replaceAll('.', '\\.')));
    expect(existsSync(path(project, name, 'version.json'))).toBe(false);
    // A blank line confirms the displayed suggestion. It is distinct from EOF.
    await declineNpm(project, choice === 'confirm the suggested' ? '' : version);
  }
);

Then(
  /^\.contractual\/contracts\/([\w-]+) contains the original ([\w.]+) and its supporting files$/,
  ({ project }, name: string, entry: string) => {
    expect(project.result.status, project.result.stderr).toBe(0);
    const files = originals(name);
    expect(Object.keys(files)).toContain(entry);
    for (const [file, bytes] of Object.entries(files)) {
      expect(readFileSync(path(project, name, file), 'utf8')).toBe(bytes);
    }
    project.expectOffline(1);
  }
);

Then('its own version.json records {word}', ({ project }, version: string) => {
  expectVersion(project, onlyContract(project), version);
});

Then('the contract stays Git-only without a second schema snapshot', ({ project }) => {
  const name = onlyContract(project);
  expect(existsSync(path(project, name, 'package.json'))).toBe(false);
  expect(existsSync(join(project.dir, '.contractual/snapshots'))).toBe(false);
  const files = readdirSync(path(project, name, ''), { recursive: true, withFileTypes: true });
  expect(files.filter((file) => file.isFile())).toHaveLength(
    Object.keys(originals(name)).length + 1
  );
});

Given('Payments has an npm manifest at 2.4.0 and Orders is Git-only', ({ project }) => {
  for (const [name, version] of [
    [payments, '2.4.0'],
    [orders, '1.8.2'],
  ]) {
    writeOriginals(project, name);
    writeFileSync(path(project, name, 'version.json'), JSON.stringify({ version }));
  }
  writeFileSync(
    path(project, payments, 'package.json'),
    '{"name":"@acme/payments-api","version":"2.4.0"}\n'
  );
});

Given(
  'Checkout consumes {string} with no local Inventory contract',
  ({ project }, reference: string) => {
    const services = [{ name: 'checkout', consumes: [reference] }];
    writeFileSync(join(project.dir, 'contractual.yaml'), stringify({ services }));
  }
);

When('I run "contractual contract list"', ({ project }) => {
  project.run(['contract', 'list']);
});

function listed(project: Project) {
  const { status, stdout, stderr } = project.result;
  expect(status, stderr).toBe(0);
  expect(stdout).not.toContain('inventory-api');
  const rows = stdout.split(/\r?\n/).filter((line) => /\d+\.\d+\.\d+/.test(line));
  expect(rows).toHaveLength(2);
  const payment = rows.find((line) => /\bpayments-api\b/.test(line));
  const order = rows.find((line) => /\borders-api\b/.test(line));
  expect(payment).not.toBe(order);
  expect(payment).toMatch(/(?<![\w.+-])2\.4\.0(?![\w.+-])/);
  expect(order).toMatch(/(?<![\w.+-])1\.8\.2(?![\w.+-])/);
  expect(order).toMatch(/git-only/i);
  expect(order).not.toMatch(/@[\w.-]+\//);
  return payment;
}

Then('only Payments and Orders appear, with npm enabled only for Payments', ({ project }) => {
  const payment = listed(project);
  expect(payment).toContain('@acme/payments-api');
  expect(payment).not.toMatch(/git-only/i);
});

When('I remove the Payments manifest and list the contracts again', ({ project }) => {
  unlinkSync(path(project, payments, 'package.json'));
  project.run(['contract', 'list']);
});

Then('Payments remains at 2.4.0 and both contracts are Git-only', ({ project }) => {
  expect(listed(project)).toMatch(/git-only/i);
  expect(project.result.stdout).not.toMatch(/@[\w.-]+\//);
  expectVersion(project, payments, '2.4.0');
});

Then('no changeset or release proposal has been created', ({ project }) => {
  project.expectUnchanged();
  project.expectOffline(2);
});
