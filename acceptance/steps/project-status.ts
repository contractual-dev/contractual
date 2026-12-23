import { existsSync, mkdirSync, unlinkSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { stripVTControlCharacters } from 'node:util';
import { stringify } from 'yaml';
import { Given, When, Then, expect } from '../support/project.js';

const payments = '.contractual/contracts/payments-api';
const missing =
  /\b(?:missing|unresolved|unknown|not found|does not exist|no such file|cannot (?:find|resolve))\b/i;

Given('Checkout has no local contracts or installed packages', ({ project }) => {
  for (const path of ['.contractual/contracts', 'node_modules']) {
    expect(existsSync(join(project.dir, path))).toBe(false);
  }
});

Given(
  'its only service {string} consumes {string} in contractual.yaml',
  ({ project }, name, reference) => {
    const config = { services: [{ name, consumes: [reference] }] };
    writeFileSync(join(project.dir, 'contractual.yaml'), stringify(config));
  }
);

When(/^I run "contractual project status( --format json)?"$/, ({ project }, json) => {
  project.run(json ? ['project', 'status', '--format', 'json'] : ['project', 'status']);
});

Then(/^the command (succeeds|fails) without prompts or spinners$/, ({ project }, outcome) => {
  const { status, stdout, stderr } = project.result;
  const detail = 'exit ' + status + '\nstdout: ' + stdout + '\nstderr: ' + stderr;
  if (outcome === 'succeeds') expect.soft(status, detail).toBe(0);
  else expect.soft(status, detail).not.toBe(0);
  const interactive =
    /[\u2801-\u28ff]|\r(?!\n)|\x1b\[|\by\/n\b|\bn\/y\b|press (?:enter|return)|^\s*\?/im;
  expect.soft(stdout + '\n' + stderr, detail).not.toMatch(interactive);
});

Then(
  /^the entire stdout parses as one versioned JSON project status report showing (success|failure)$/,
  ({ project }, outcome) => {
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
);

Then(
  'stderr identifies {string} as an unresolved local contract for {string}',
  ({ project }, reference, service) => {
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

Given('Payments has no contractual.yaml', ({ project }) => {
  expect(existsSync(join(project.dir, 'contractual.yaml'))).toBe(false);
});

Given(
  /^\.contractual\/contracts\/payments-api contains openapi\.yaml and version\.json declaring (2\.4\.0)$/,
  ({ project }, version) => {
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

Then('the human-readable status lists payments-api at 2.4.0', ({ project }) => {
  // A failed discovery must not prevent the second invocation with version.json removed.
  const { status, stdout, stderr } = project.result;
  expect.soft(status, stderr).toBe(0);
  const text = stripVTControlCharacters(stdout);
  expect.soft(text).not.toMatch(/^\s*(?:\{|\[)/);
  expect
    .soft(text)
    .toMatch(/(?<![\w.-])payments-api(?![\w.-])[^\n]*(?<![\w.+-])v?2\.4\.0(?![\w.+-])/);
});

When('I remove only version.json and repeat the status check', ({ project }) => {
  unlinkSync(join(project.dir, payments, 'version.json'));
  project.run(['project', 'status']);
});

Then('the command fails and identifies the missing version file', ({ project }) => {
  const { status, stderr } = project.result;
  expect.soft(status, stderr).not.toBe(0);
  const diagnostic = stderr
    .split(/\r?\n/)
    .find((line) => /\bversion\.json\b/i.test(line) && missing.test(line));
  expect.soft(diagnostic, stderr).toBeDefined();
});

Then('it neither invents a version nor changes the checkout', ({ project }) => {
  const { stdout, stderr } = project.result;
  expect.soft(stdout).not.toMatch(/\bv?\d+\.\d+\.\d+\b/);
  expect
    .soft(stderr)
    .not.toMatch(/\b(?:using|adopting|defaulting to|falling back to)\b[^\n]*\bv?\d+\.\d+\.\d+\b/i);
  project.expectUnchanged();
});
