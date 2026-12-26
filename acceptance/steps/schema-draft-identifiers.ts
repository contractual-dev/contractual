import path from 'node:path';
import { Given, When, Then, expect } from '../support/bdd.js';
import { writeFile } from '../support/helpers.js';
import { lintJsonSchema } from '../../test-harness/adapters/json-schema-linter.js';

Given(
  'an object schema file declares {string} as its $schema',
  ({ bridge, workspace }, identifier: string) => {
    bridge.file = path.join(workspace.dir, 'schema.json');
    writeFile(
      workspace.dir,
      'schema.json',
      JSON.stringify({ $schema: identifier, type: 'object' })
    );
  }
);

When('I lint the file with style checks and meta-validation disabled', async ({ bridge }) => {
  bridge.report = await lintJsonSchema(bridge.file!, {
    skipMetaValidation: true,
    skipStyleRules: true,
  });
});

Then('the warnings include {string}', ({ bridge }, rule: string) => {
  expect(bridge.report!.warnings.some((issue) => issue.rule === rule)).toBe(true);
});

Then('the warnings omit {string}', ({ bridge }, rule: string) => {
  expect(bridge.report!.warnings.some((issue) => issue.rule === rule)).toBe(false);
});
