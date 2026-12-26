import { test as base, expect, type Project } from '../support/project.js';
import { Feature } from '../mapper/mapper.js';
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

function providePaymentsDocument(project: Project) {
  writeOriginals(project, payments);
}

Feature(
  base,
  'acceptance/features/workspace-setup.feature',
  ({ test, Background, Scenario, Examples }) => {
    Background(async ({ Given, project }) => {
      await Given('the native CLI runs without Node or npm in a clean checkout', () => {
        project.init();
      });
    });

    test(
      ...Scenario('Initialize Payments without opting into publication'),
      async ({ Given, And, When, Then, project }) => {
        await Given('the application already has a root package.json', () => {
          writeFileSync(join(project.dir, 'package.json'), appManifest);
        });
        await And('the Payments OpenAPI document declares version 2.4.0', () =>
          providePaymentsDocument(project)
        );
        await When('I run "contractual project init" interactively for Payments', () => {
          project.begin(['project', 'init', '--name', payments]);
        });
        await Then('I can choose 2.4.0, 0.1.0 or a custom version', async () => {
          await project.prompt(/2\.4\.0/);
          await project.prompt(/0\.1\.0/);
          await project.prompt(/\bcustom\b/i);
          expect(existsSync(path(project, payments, 'version.json'))).toBe(false);
        });
        await When('I confirm 2.4.0 and decline npm setup', async () => {
          await declineNpm(project, '2.4.0');
        });
        await Then('.contractual/contracts/payments-api/version.json records 2.4.0', () => {
          expect(project.result.status, project.result.stderr).toBe(0);
          expectVersion(project, payments, '2.4.0');
          project.expectOffline(1);
        });
        await And('Payments has no package.json and the application manifest is unchanged', () => {
          expect(existsSync(path(project, payments, 'package.json'))).toBe(false);
          expect(readFileSync(join(project.dir, 'package.json'), 'utf8')).toBe(appManifest);
        });
      }
    );

    test(
      ...Scenario('An unattended setup uses the supplied version'),
      async ({ Given, When, Then, And, project }) => {
        await Given('the Payments OpenAPI document declares version 2.4.0', () =>
          providePaymentsDocument(project)
        );
        await When('I initialize Payments unattended with "--initial-version 1.0.0"', () => {
          const option = '--initial-version 1.0.0';

          project.run(['project', 'init', '--name', payments, ...option.split(' '), '-y']);
        });
        await Then('setup records 1.0.0 without prompting', () => {
          expect(project.result.status, project.result.stderr).toBe(0);
          expectUnattended(project);
          expectVersion(project, payments, '1.0.0');
        });
        await And('the OpenAPI document still declares 2.4.0', () => {
          const document = parse(readFileSync(path(project, payments, 'openapi.yaml'), 'utf8'));
          expect(document.info.version).toBe('2.4.0');
        });
      }
    );

    for (const example of Examples('Automation cannot omit the initial version')) {
      test(...example, async ({ Given, When, Then, And, row, project }) => {
        await Given('an OpenAPI document with a valid version', () =>
          writeOriginals(project, payments)
        );
        await When(
          `I run "${row.command}" unattended with every required input except --initial-version`,
          () => {
            const command = row.command.slice('contractual '.length);

            if (command === 'contract add') mkdirSync(join(project.dir, '.contractual/changesets'));
            project.run([...command.split(' '), '--name', payments, '-y']);
          }
        );
        await Then('setup fails without prompting and identifies the missing option', () => {
          const { status, stderr } = project.result;
          expect(status).not.toBe(0);
          expect(stderr).toContain('--initial-version');
          expect(stderr).toMatch(/\brequired\b|\bmissing\b|\bmust (?:supply|provide|specify)\b/i);
          expectUnattended(project);
        });
        await And('no initial version is inferred', () => {
          expect(existsSync(path(project, payments, 'version.json'))).toBe(false);
          project.expectUnchanged();
        });
      });
    }

    for (const example of Examples('Add a contract in its original format')) {
      test(...example, async ({ Given, When, Then, And, row, project }) => {
        await Given(`an initialized workspace and the original ${row.name} files`, () => {
          const name = row.name;

          mkdirSync(join(project.dir, '.contractual/changesets'), { recursive: true });
          writeOriginals(project, name);
        });
        await When(
          `I use "contractual contract add" to ${row.choice} and decline npm setup`,
          async () => {
            const choice = row.choice.slice(0, row.choice.lastIndexOf(' '));
            const version = row.choice.slice(row.choice.lastIndexOf(' ') + 1);

            const name = onlyContract(project);
            project.begin(['contract', 'add', '--name', name]);
            const custom = choice === 'enter the custom version';
            await project.prompt(
              custom ? /\bcustom\b/i : new RegExp(version.replaceAll('.', '\\.'))
            );
            expect(existsSync(path(project, name, 'version.json'))).toBe(false);
            // A blank line confirms the displayed suggestion. It is distinct from EOF.
            await declineNpm(project, choice === 'confirm the suggested' ? '' : version);
          }
        );
        await Then(
          `.contractual/contracts/${row.name} contains the original ${row.entrypoint} and its supporting files`,
          () => {
            const name = row.name;
            const entry = row.entrypoint;

            expect(project.result.status, project.result.stderr).toBe(0);
            const files = originals(name);
            expect(Object.keys(files)).toContain(entry);
            for (const [file, bytes] of Object.entries(files)) {
              expect(readFileSync(path(project, name, file), 'utf8')).toBe(bytes);
            }
            project.expectOffline(1);
          }
        );
        await And(`its own version.json records ${row.version}`, () => {
          const version = row.version;

          expectVersion(project, onlyContract(project), version);
        });
        await And('the contract stays Git-only without a second schema snapshot', () => {
          const name = onlyContract(project);
          expect(existsSync(path(project, name, 'package.json'))).toBe(false);
          expect(existsSync(join(project.dir, '.contractual/snapshots'))).toBe(false);
          const files = readdirSync(path(project, name, ''), {
            recursive: true,
            withFileTypes: true,
          });
          expect(files.filter((file) => file.isFile())).toHaveLength(
            Object.keys(originals(name)).length + 1
          );
        });
      });
    }

    test(
      ...Scenario('Removing only the manifest leaves the contract in Git'),
      async ({ Given, And, When, Then, project }) => {
        await Given('Payments has an npm manifest at 2.4.0 and Orders is Git-only', () => {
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
        await And(
          'Checkout consumes "@acme/inventory-api" with no local Inventory contract',
          () => {
            const reference = '@acme/inventory-api';

            const services = [{ name: 'checkout', consumes: [reference] }];
            writeFileSync(join(project.dir, 'contractual.yaml'), stringify({ services }));
          }
        );
        await When('I run "contractual contract list"', () => {
          project.run(['contract', 'list']);
        });
        await Then('only Payments and Orders appear, with npm enabled only for Payments', () => {
          const payment = listed(project);
          expect(payment).toContain('@acme/payments-api');
          expect(payment).not.toMatch(/git-only/i);
        });
        await When('I remove the Payments manifest and list the contracts again', () => {
          unlinkSync(path(project, payments, 'package.json'));
          project.run(['contract', 'list']);
        });
        await Then('Payments remains at 2.4.0 and both contracts are Git-only', () => {
          expect(listed(project)).toMatch(/git-only/i);
          expect(project.result.stdout).not.toMatch(/@[\w.-]+\//);
          expectVersion(project, payments, '2.4.0');
        });
        await And('no changeset or release proposal has been created', () => {
          project.expectUnchanged();
          project.expectOffline(2);
        });
      }
    );
  }
);
