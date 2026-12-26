import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectNoWarning } from './contract-checks.js';
import path from 'node:path';
import { writeFile } from '../support/helpers.js';
import { lintJsonSchema } from '../../test-harness/adapters/json-schema-linter.js';
import { type BridgeState } from '../steps/bridge-state.js';

function writeSchemaWithDraft(bridge: BridgeState, workspace: Workspace, identifier: string) {
  bridge.file = path.join(workspace.dir, 'schema.json');
  writeFile(workspace.dir, 'schema.json', JSON.stringify({ $schema: identifier, type: 'object' }));
}

async function lintWithoutStyleOrMeta(bridge: BridgeState) {
  bridge.report = await lintJsonSchema(bridge.file!, {
    skipMetaValidation: true,
    skipStyleRules: true,
  });
}

function expectWarning(bridge: BridgeState, rule: string) {
  expect(bridge.report!.warnings.some((issue) => issue.rule === rule)).toBe(true);
}

Feature(
  base,
  'acceptance/features/schema-draft-identifiers.feature',
  ({ test, Scenario, Examples }) => {
    for (const example of Examples('Recognize the published identifier for <draft>')) {
      test(...example, async ({ Given, When, Then, row, bridge, workspace }) => {
        await Given(`an object schema file declares "${row.identifier}" as its $schema`, () =>
          writeSchemaWithDraft(bridge, workspace, row.identifier)
        );
        await When('I lint the file with style checks and meta-validation disabled', () =>
          lintWithoutStyleOrMeta(bridge)
        );
        await Then('the warnings omit "unknown-draft"', () =>
          expectNoWarning(bridge, 'unknown-draft')
        );
      });
    }

    for (const example of Examples('A different host places the official name in <position>')) {
      test(...example, async ({ Given, When, Then, row, bridge, workspace }) => {
        await Given(`an object schema file declares "${row.identifier}" as its $schema`, () =>
          writeSchemaWithDraft(bridge, workspace, row.identifier)
        );
        await When('I lint the file with style checks and meta-validation disabled', () =>
          lintWithoutStyleOrMeta(bridge)
        );
        await Then('the warnings include "unknown-draft"', () =>
          expectWarning(bridge, 'unknown-draft')
        );
      });
    }

    for (const example of Examples(
      'The official host alone cannot identify a draft with <problem>'
    )) {
      test(...example, async ({ Given, When, Then, row, bridge, workspace }) => {
        await Given(`an object schema file declares "${row.identifier}" as its $schema`, () =>
          writeSchemaWithDraft(bridge, workspace, row.identifier)
        );
        await When('I lint the file with style checks and meta-validation disabled', () =>
          lintWithoutStyleOrMeta(bridge)
        );
        await Then('the warnings include "unknown-draft"', () =>
          expectWarning(bridge, 'unknown-draft')
        );
      });
    }

    test(
      ...Scenario('A plain label cannot identify a draft'),
      async ({ Given, When, Then, bridge, workspace }) => {
        await Given('an object schema file declares "not-a-url" as its $schema', () =>
          writeSchemaWithDraft(bridge, workspace, 'not-a-url')
        );
        await When('I lint the file with style checks and meta-validation disabled', () =>
          lintWithoutStyleOrMeta(bridge)
        );
        await Then('the warnings include "unknown-draft"', () =>
          expectWarning(bridge, 'unknown-draft')
        );
      }
    );
  }
);
