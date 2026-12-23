import { Given, When, Then, expect } from '../support/bdd.js';
import { writeFile } from '../support/helpers.js';
import { config } from './project-documents.js';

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

Given(
  /^the OpenAPI contract "api" uses a path made of (.+) and a final asterisk$/,
  ({ workspace }, description: string) => {
    const contracts = [{ name: 'api', type: 'openapi', path: pattern(description) + '*' }];
    writeFile(workspace.dir, 'contractual.yaml', JSON.stringify({ contracts }));
  }
);

When(
  'I run {string} with a {int} second timeout',
  ({ workspace }, command: string, seconds: number) => {
    workspace.run(command, { timeout: seconds * 1000 });
  }
);

Then(
  'standard error includes {string} and {string}',
  ({ workspace }, message: string, limit: string) => {
    expect(workspace.result.stderr).toContain(message);
    expect(workspace.result.stderr).toContain(limit);
  }
);

Then('standard error omits the full pattern and {string}', ({ workspace }, text: string) => {
  expect(workspace.result.stderr).not.toContain(config(workspace.dir).contracts[0].path);
  expect(workspace.result.stderr).not.toContain(text);
});
