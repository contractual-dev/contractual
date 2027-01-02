import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import {
  expectSuccess,
  trackOrderWithoutSnapshot,
  expectSuccessfulOutput,
} from './contract-checks.js';
import { readFile, writeFile } from '../support/helpers.js';
import { compareWithRelease, order, orderFile } from '../steps/project-documents.js';

const edits: Record<string, string> = {
  'drops customer_email': 'field-removed',
  'disallows extra fields in metadata': 'additional-props-denied',
  'makes customer_email mandatory': 'required-added',
  'changes amount from string to number': 'type-changed',
  'removes the status "delivered"': 'enum-value-removed',
  'adds the status "cancelled"': 'enum-value-added',
  'cuts ZIP codes from 10 to 5 characters and notes from 500 to 200': 'constraint-tightened',
  'adds an optional tracking_number': 'optional-field-added',
  'revises the description only': 'description-changed',
};

function propose(dir: string, edit: string) {
  if (Object.hasOwn(edits, edit)) {
    compareWithRelease(dir, order, orderFile, 'json-schema/order-' + edits[edit] + '.json');
    return;
  }
  compareWithRelease(dir, order, orderFile, orderFile);
  const schema = JSON.parse(readFile(dir, order.path));
  const fields = schema.properties;
  switch (edit) {
    case 'cuts the ZIP code limit alone from 10 to 5 characters':
      fields.shipping_address.properties.zip.maxLength = 5;
      break;
    case 'changes each item SKU from text to number':
      fields.items.items.properties.sku.type = 'number';
      break;
    case 'makes id numeric, drops amount and removes the shipped and delivered statuses':
      fields.id.type = 'number';
      fields.status.enum = ['pending', 'processing'];
      for (const field of ['amount', 'shipping_address', 'customer_email', 'notes', 'metadata'])
        delete fields[field];
      schema.required = ['id', 'status', 'currency', 'items', 'created_at', 'customer_email'];
      break;
    case 'makes id numeric while adding tracking_number and the cancelled status':
      schema.description = 'An order in the e-commerce system';
      fields.id.type = 'number';
      fields.status.enum.push('cancelled');
      fields.tracking_number = { type: 'string', description: 'Shipment tracking number' };
      break;
    default:
      throw new Error('Missing Order edit: ' + edit);
  }
  writeFile(dir, order.path, JSON.stringify(schema, null, 2));
}

type Change = { category: string; severity: string; path: string; message: string };

type Comparison = {
  changes: Change[];
  summary: { breaking: number; nonBreaking: number; patch: number };
};

function comparison(workspace: Workspace): Comparison {
  return JSON.parse(workspace.result.stdout).results[0];
}

function finding(workspace: Workspace, category: string) {
  const change = comparison(workspace).changes.find((item) => item.category === category);
  expect(change, 'Expected a ' + category + ' finding').toBeDefined();
  workspace.state.findingMessage = change!.message;
  return change!;
}

function changeOrderSchema(workspace: Workspace, edit: string) {
  propose(workspace.dir, edit);
}

function expectBreakingVerdict(workspace: Workspace, code: number, breaks: string) {
  expect(workspace.result.exitCode).toBe(code);
  expect(JSON.parse(workspace.result.stdout).hasBreaking).toBe(breaks === 'true');
}

function expectFindingPath(
  workspace: Workspace,
  severity: string,
  category: string,
  field: string
) {
  const change = finding(workspace, category);
  expect(change.severity).toBe(severity);
  expect(change.path).toContain(field);
}

Feature(base, 'acceptance/features/compare-json-schema.feature', ({ test, Scenario, Examples }) => {
  for (const example of Examples('Check what is no longer allowed in <field>')) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(`the proposed Order schema ${row.edit}`, () =>
        changeOrderSchema(workspace, row.edit)
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 1 and reports hasBreaking as true', () =>
        expectBreakingVerdict(workspace, 1, 'true')
      );
      await And(
        `a breaking "${row.category}" finding points to a path containing "${row.field}"`,
        () => expectFindingPath(workspace, 'breaking', row.category, row.field)
      );
    });
  }

  test(
    ...Scenario('Orders submitted without an email used to be valid'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the proposed Order schema makes customer_email mandatory', () =>
        changeOrderSchema(workspace, 'makes customer_email mandatory')
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 1 and reports hasBreaking as true', () =>
        expectBreakingVerdict(workspace, 1, 'true')
      );
      await And(
        'a breaking "required-added" finding at "/required" names "customer_email" in its message',
        () => {
          const category = 'required-added';
          const path = '/required';
          const field = 'customer_email';

          const change = finding(workspace, category);
          expect(change.severity).toBe('breaking');
          expect(change.path).toBe(path);
          expect(change.message).toContain(field);
        }
      );
    }
  );

  test(
    ...Scenario('A total sent as text no longer matches the expected amount'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the proposed Order schema changes amount from string to number', () =>
        changeOrderSchema(workspace, 'changes amount from string to number')
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 1 and reports hasBreaking as true', () =>
        expectBreakingVerdict(workspace, 1, 'true')
      );
      await And('a breaking "type-changed" finding points to a path containing "amount"', () =>
        expectFindingPath(workspace, 'breaking', 'type-changed', 'amount')
      );
      await And('its message mentions the type or describes a string followed by a number', () => {
        expect(workspace.state.findingMessage).toMatch(/string.*number|type/i);
      });
    }
  );

  for (const example of Examples('The team <edit> the order status "<value>"')) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(`the proposed Order schema ${row.edit} the status "${row.value}"`, () =>
        changeOrderSchema(workspace, `${row.edit} the status "${row.value}"`)
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then(
        `the command exits with code ${row.code} and reports hasBreaking as ${row.breaks}`,
        () => expectBreakingVerdict(workspace, Number(row.code), row.breaks)
      );
      await And(
        `the "${row.category}" finding has severity "${row.severity}" and a path containing "status"`,
        () => {
          const category = row.category;
          const severity = row.severity;
          const path = 'status';

          const change = finding(workspace, category);
          expect(change.severity).toBe(severity);
          expect(change.path).toContain(path);
        }
      );
      await And(`its message names "${row.value}"`, () => {
        const value = row.value;

        expect(workspace.state.findingMessage?.toLowerCase()).toContain(value.toLowerCase());
      });
    });
  }

  test(
    ...Scenario('Shorter text limits put existing shipping details at risk'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the proposed Order schema cuts ZIP codes from 10 to 5 characters and notes from 500 to 200',
        () =>
          changeOrderSchema(
            workspace,
            'cuts ZIP codes from 10 to 5 characters and notes from 500 to 200'
          )
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 1 and reports hasBreaking as true', () =>
        expectBreakingVerdict(workspace, 1, 'true')
      );
      await And(
        'a breaking "constraint-tightened" finding mentions "maxLength" or a constraint',
        () => {
          const change = finding(workspace, 'constraint-tightened');
          expect(change.severity).toBe('breaking');
          expect(change.message).toMatch(/maxLength|constraint/i);
        }
      );
    }
  );

  for (const example of Examples('Locate the affected field inside <container>')) {
    test(...example, async ({ Given, When, Then, And, row, workspace }) => {
      await Given(`the proposed Order schema ${row.edit}`, () =>
        changeOrderSchema(workspace, row.edit)
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 1 and reports hasBreaking as true', () =>
        expectBreakingVerdict(workspace, 1, 'true')
      );
      await And(
        `the path for "${row.category}" contains both "${row.container}" and "${row.field}"`,
        () => {
          const category = row.category;
          const container = row.container;
          const field = row.field;

          const { path } = finding(workspace, category);
          expect(path).toContain(container);
          expect(path).toContain(field);
        }
      );
    });
  }

  test(
    ...Scenario('Older orders need no tracking number'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the proposed Order schema adds an optional tracking_number', () =>
        changeOrderSchema(workspace, 'adds an optional tracking_number')
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 0 and reports hasBreaking as false', () =>
        expectBreakingVerdict(workspace, 0, 'false')
      );
      await And(
        'a non-breaking "property-added" finding points to a path containing "tracking_number"',
        () => expectFindingPath(workspace, 'non-breaking', 'property-added', 'tracking_number')
      );
      await And('the summary counts at least one non-breaking change and no breaks', () => {
        const { summary } = comparison(workspace);
        expect(summary.nonBreaking).toBeGreaterThan(0);
        expect(summary.breaking).toBe(0);
      });
    }
  );

  test(
    ...Scenario('Clarifying how orders work calls for a patch'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the proposed Order schema revises the description only', () =>
        changeOrderSchema(workspace, 'revises the description only')
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 0 and reports hasBreaking as false', () =>
        expectBreakingVerdict(workspace, 0, 'false')
      );
      await And('the "description-changed" finding has severity "patch"', () => {
        const category = 'description-changed';
        const severity = 'patch';

        expect(finding(workspace, category).severity).toBe(severity);
      });
      await And('the summary counts at least one patch and no breaks', () => {
        const { summary } = comparison(workspace);
        expect(summary.patch).toBeGreaterThan(0);
        expect(summary.breaking).toBe(0);
      });
    }
  );

  test(
    ...Scenario('A reviewer can see more than the first incompatibility'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the proposed Order schema makes id numeric, drops amount and removes the shipped and delivered statuses',
        () =>
          changeOrderSchema(
            workspace,
            'makes id numeric, drops amount and removes the shipped and delivered statuses'
          )
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 1 and reports hasBreaking as true', () =>
        expectBreakingVerdict(workspace, 1, 'true')
      );
      await And(
        'at least two breaking findings include "type-changed" plus "enum-value-removed" or "property-removed"',
        () => {
          const type = 'type-changed';
          const enumRemoval = 'enum-value-removed';
          const fieldRemoval = 'property-removed';

          const categories = comparison(workspace)
            .changes.filter((change) => change.severity === 'breaking')
            .map((change) => change.category);
          expect(categories.length).toBeGreaterThanOrEqual(2);
          expect(categories).toContain(type);
          expect(categories.includes(enumRemoval) || categories.includes(fieldRemoval)).toBe(true);
        }
      );
    }
  );

  test(
    ...Scenario('Safe additions remain visible when another edit blocks the release'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given(
        'the proposed Order schema makes id numeric while adding tracking_number and the cancelled status',
        () =>
          changeOrderSchema(
            workspace,
            'makes id numeric while adding tracking_number and the cancelled status'
          )
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 1 and reports hasBreaking as true', () =>
        expectBreakingVerdict(workspace, 1, 'true')
      );
      await And('the summary counts both breaking and non-breaking changes', () => {
        const { summary } = comparison(workspace);
        expect(summary.breaking).toBeGreaterThan(0);
        expect(summary.nonBreaking).toBeGreaterThan(0);
      });
    }
  );

  test(
    ...Scenario('A clean checkout has nothing to review'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the working Order schema matches the saved version', () => {
        compareWithRelease(workspace.dir, order, orderFile, 'json-schema/order-identical.json');
      });
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command exits with code 0 and reports hasBreaking as false', () =>
        expectBreakingVerdict(workspace, 0, 'false')
      );
      await And(
        'the first result has no changes and zero counts for breaking, non-breaking and patch',
        () => {
          const { changes, summary } = comparison(workspace);
          expect(changes).toHaveLength(0);
          expect(summary).toMatchObject({ breaking: 0, nonBreaking: 0, patch: 0 });
        }
      );
    }
  );

  test(
    ...Scenario('The team checks orders before its first release'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the project tracks the original Order schema without a snapshot', () =>
        trackOrderWithoutSnapshot(workspace)
      );
      await When('I run "contractual breaking --format json"', () =>
        workspace.run('contractual breaking --format json')
      );
      await Then('the command succeeds', () => expectSuccess(workspace));
      await And(
        'the report sets hasBreaking to false with no changes in the first result, if present',
        () => {
          const report = JSON.parse(workspace.result.stdout);
          expect(report.hasBreaking).toBe(false);
          if (report.results.length) expect(report.results[0].changes).toHaveLength(0);
        }
      );
    }
  );

  test(
    ...Scenario('The team has opted orders out of compatibility checks'),
    async ({ Given, When, Then, workspace }) => {
      await Given(
        'the project disables breaking checks for order-schema and the proposed schema drops customer_email',
        () => {
          compareWithRelease(
            workspace.dir,
            { ...order, breaking: false },
            orderFile,
            'json-schema/order-field-removed.json'
          );
        }
      );
      await When('I run "contractual breaking"', () => workspace.run('contractual breaking'));
      await Then('the command succeeds and prints "No changes detected"', () =>
        expectSuccessfulOutput(workspace, 'No changes detected')
      );
    }
  );
});
