import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectExitCode, runWithTimeout } from './contract-checks.js';
import { writeFile } from '../support/helpers.js';
import { config } from '../steps/project-documents.js';

function pattern(description: string) {
  const pairs = /^(\d+) pairs of (braces|parentheses) nested around x$/.exec(description);
  if (pairs) {
    const count = Number(pairs[1]);
    const [left, right] = pairs[2] === 'braces' ? '{}' : '()';
    return left.repeat(count) + 'x' + right.repeat(count);
  }
  const mixed = /^(\d+) copies of (.+) before x and (\d+) copies of (.+) after it$/.exec(
    description
  );
  if (mixed) return mixed[2].repeat(Number(mixed[1])) + 'x' + mixed[4].repeat(Number(mixed[3]));
  const repeated = /^(\d+) copies of (.+)$/.exec(description);
  if (!repeated) throw new Error('Unknown path pattern: ' + description);
  return repeated[2].repeat(Number(repeated[1]));
}

function setOpenApiGlob(workspace: Workspace, description: string) {
  const contracts = [{ name: 'api', type: 'openapi', path: pattern(description) + '*' }];
  writeFile(workspace.dir, 'contractual.yaml', JSON.stringify({ contracts }));
}

function expectErrorParts(workspace: Workspace, message: string, limit: string) {
  expect(workspace.result.stderr).toContain(message);
  expect(workspace.result.stderr).toContain(limit);
}

function expectRedactedPattern(workspace: Workspace, text: string) {
  expect(workspace.result.stderr).not.toContain(config(workspace.dir).contracts[0].path);
  expect(workspace.result.stderr).not.toContain(text);
}

Feature(base, 'acceptance/features/configuration-glob-errors.feature', ({ test, Examples }) => {
  for (const example of Examples('The length limit applies even to <shape>')) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(
        `the OpenAPI contract "api" uses a path made of ${row.pattern} and a final asterisk`,
        () => setOpenApiGlob(workspace, row.pattern)
      );
      await When('I run "contractual status" with a 5 second timeout', () =>
        runWithTimeout(workspace, 'contractual status', 5)
      );
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And(
        'standard error includes \'Glob for contract "api" exceeds\' and "1024 characters"',
        () => expectErrorParts(workspace, 'Glob for contract "api" exceeds', '1024 characters')
      );
      await And('standard error omits the full pattern and "Maximum call stack"', () =>
        expectRedactedPattern(workspace, 'Maximum call stack')
      );
    });
  }

  for (const example of Examples('A short path can still go too deep with <shape>')) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(
        `the OpenAPI contract "api" uses a path made of ${row.pattern} and a final asterisk`,
        () => setOpenApiGlob(workspace, row.pattern)
      );
      await When('I run "contractual status" with a 5 second timeout', () =>
        runWithTimeout(workspace, 'contractual status', 5)
      );
      await Then('the command exits with code 1', () => expectExitCode(workspace, 1));
      await And('standard error includes \'Glob for contract "api" exceeds\' and "32 levels"', () =>
        expectErrorParts(workspace, 'Glob for contract "api" exceeds', '32 levels')
      );
      await And('standard error omits the full pattern and "Maximum call stack"', () =>
        expectRedactedPattern(workspace, 'Maximum call stack')
      );
    });
  }
});
