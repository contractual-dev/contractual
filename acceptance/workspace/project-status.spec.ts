import { test as base, expect, type Project } from '../support/project.js';
import { Feature } from '../mapper/mapper.js';
import { existsSync, mkdirSync, unlinkSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { stripVTControlCharacters } from 'node:util';
import { stringify } from 'yaml';

const payments = '.contractual/contracts/payments-api';

const missing =
  /\b(?:missing|unresolved|unknown|not found|does not exist|no such file|cannot (?:find|resolve))\b/i;

function emptyCheckout(project: Project) {
  for (const path of ['.contractual/contracts', 'node_modules']) {
    expect(existsSync(join(project.dir, path))).toBe(false);
  }
}

function consumeContract(project: Project, name: string, reference: string) {
  const config = { services: [{ name, consumes: [reference] }] };
  writeFileSync(join(project.dir, 'contractual.yaml'), stringify(config));
}

function runStatus(project: Project, json: string | undefined) {
  project.run(json ? ['project', 'status', '--format', 'json'] : ['project', 'status']);
}

function expectNonInteractiveStatus(project: Project, outcome: string) {
  const { status, stdout, stderr } = project.result;
  const detail = 'exit ' + status + '\nstdout: ' + stdout + '\nstderr: ' + stderr;
  if (outcome === 'succeeds') expect.soft(status, detail).toBe(0);
  else expect.soft(status, detail).not.toBe(0);
  const interactive =
    /[\u2801-\u28ff]|\r(?!\n)|\x1b\[|\by\/n\b|\bn\/y\b|press (?:enter|return)|^\s*\?/im;
  expect.soft(stdout + '\n' + stderr, detail).not.toMatch(interactive);
}

function expectStatusReport(project: Project, outcome: string) {
  const { stdout, stderr } = project.result;
  let report: unknown;
  expect
    .soft(() => {
      report = JSON.parse(stdout);
    }, 'Expected one JSON report. stderr: ' + stderr)
    .not.toThrow();
  if (report === undefined) return;

  // Provisional envelope pending the public report schema. Do not pin a schema revision.
  expect.soft(report).toMatchObject({
    reportVersion: expect.stringMatching(/^v?\d+(?:\.\d+)*$/),
    command: 'project status',
    success: outcome === 'success',
  });
}

function expectNoInstallation(project: Project) {
  project.expectOffline(1);
  project.expectNoInstall();
}

function expectUnchangedCheckout(project: Project) {
  project.expectUnchanged();
}

Feature(base, 'acceptance/features/project-status.feature', ({ test, Background, Scenario }) => {
  Background(async ({ Given, And, project }) => {
    await Given('the native CLI runs without Node or npm in a clean checkout', () => {
      project.init();
    });
    await And(
      'it has a fresh home and cache, closed stdin, no credentials and no network access',
      () => {
        project.isolate();
      }
    );
    await And('I monitor all network attempts and capture stdout and stderr separately', () => {
      project.monitor();
    });
  });

  test(
    ...Scenario('Checkout consumes an external package without installing it'),
    async ({ Given, And, When, Then, project }) => {
      await Given('Checkout has no local contracts or installed packages', () =>
        emptyCheckout(project)
      );
      await And(
        'its only service "checkout" consumes "@acme/inventory-api" in contractual.yaml',
        () => consumeContract(project, 'checkout', '@acme/inventory-api')
      );
      await When('I run "contractual project status --format json"', () =>
        runStatus(project, ' --format json')
      );
      await Then('the command succeeds without prompts or spinners', () =>
        expectNonInteractiveStatus(project, 'succeeds')
      );
      await And(
        'the entire stdout parses as one versioned JSON project status report showing success',
        () => {
          expectStatusReport(project, 'success');
          expect(JSON.parse(project.result.stdout).project).toMatchObject({
            contracts: [],
            services: [{ name: 'checkout', consumes: ['@acme/inventory-api'] }],
          });
        }
      );
      await And('the CLI attempts no network requests and installs nothing', () =>
        expectNoInstallation(project)
      );
      await And(
        'all files including ignored and untracked files, the Git index and refs remain unchanged',
        () => expectUnchangedCheckout(project)
      );
    }
  );

  test(
    ...Scenario('Checkout refers to a missing local contract'),
    async ({ Given, And, When, Then, project }) => {
      await Given('Checkout has no local contracts or installed packages', () =>
        emptyCheckout(project)
      );
      await And('its only service "checkout" consumes "orders-api" in contractual.yaml', () =>
        consumeContract(project, 'checkout', 'orders-api')
      );
      await When('I run "contractual project status --format json"', () =>
        runStatus(project, ' --format json')
      );
      await Then('the command fails without prompts or spinners', () =>
        expectNonInteractiveStatus(project, 'fails')
      );
      await And(
        'the entire stdout parses as one versioned JSON project status report showing failure',
        () => {
          expectStatusReport(project, 'failure');
          const { error } = JSON.parse(project.result.stdout);
          expect(error.message).toContain('orders-api');
          expect(error.message).toMatch(missing);
        }
      );
      await And(
        'stderr identifies "orders-api" as an unresolved local contract for "checkout"',
        () => {
          const reference = 'orders-api';
          const service = 'checkout';

          const diagnostic = project.result.stderr.split(/\r?\n/).find((line: string) => {
            const words = line.split(/[^a-zA-Z0-9_/-]+/);
            return (
              words.includes(reference) &&
              words.includes(service) &&
              /\bcontract\b/i.test(line) &&
              missing.test(line)
            );
          });
          expect.soft(diagnostic, project.result.stderr).toBeDefined();
        }
      );
      await And('the CLI attempts no network requests and installs nothing', () =>
        expectNoInstallation(project)
      );
      await And(
        'all files including ignored and untracked files, the Git index and refs remain unchanged',
        () => expectUnchangedCheckout(project)
      );
    }
  );

  test(
    ...Scenario('Payments can check its status without project configuration'),
    async ({ Given, And, When, Then, project }) => {
      await Given('Payments has no contractual.yaml', () => {
        expect(existsSync(join(project.dir, 'contractual.yaml'))).toBe(false);
      });
      await And(
        '.contractual/contracts/payments-api contains openapi.yaml and version.json declaring 2.4.0',
        () => {
          const version = '2.4.0';

          const dir = join(project.dir, payments);
          mkdirSync(dir, { recursive: true });
          // Synchronization is opt-in. A different document version exposes accidental fallback.
          writeFileSync(
            join(dir, 'openapi.yaml'),
            'openapi: 3.0.3\ninfo:\n  title: Payments\n  version: 1.3.0\npaths: {}\n'
          );
          writeFileSync(join(dir, 'version.json'), JSON.stringify({ version }) + '\n');
        }
      );
      await When('I run "contractual project status"', () => runStatus(project, undefined));
      await Then('the human-readable status lists payments-api at 2.4.0', () => {
        // A failed discovery must not prevent the second invocation with version.json removed.
        const { status, stdout, stderr } = project.result;
        expect.soft(status, stderr).toBe(0);
        const text = stripVTControlCharacters(stdout);
        expect.soft(text).not.toMatch(/^\s*(?:\{|\[)/);
        expect
          .soft(text)
          .toMatch(/(?<![\w.-])payments-api(?![\w.-])[^\n]*(?<![\w.+-])v?2\.4\.0(?![\w.+-])/);
      });
      await When('I remove only version.json and repeat the status check', () => {
        unlinkSync(join(project.dir, payments, 'version.json'));
        project.run(['project', 'status']);
      });
      await Then('the command fails and identifies the missing version file', () => {
        const { status, stderr } = project.result;
        expect.soft(status, stderr).not.toBe(0);
        const diagnostic = stderr
          .split(/\r?\n/)
          .find((line) => /\bversion\.json\b/i.test(line) && missing.test(line));
        expect.soft(diagnostic, stderr).toBeDefined();
      });
      await And('it neither invents a version nor changes the checkout', () => {
        const { stdout, stderr } = project.result;
        expect.soft(stdout).not.toMatch(/\bv?\d+\.\d+\.\d+\b/);
        expect
          .soft(stderr)
          .not.toMatch(
            /\b(?:using|adopting|defaulting to|falling back to)\b[^\n]*\bv?\d+\.\d+\.\d+\b/i
          );
        project.expectUnchanged();
      });
      await And('neither check attempts a network request', () => {
        project.expectOffline(2);
      });
    }
  );
});
