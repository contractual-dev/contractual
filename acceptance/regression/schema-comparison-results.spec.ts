import { test as base, expect } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { expectVersionComponents, expectProposedVersion } from './contract-checks.js';
import { checkCompatibility } from '../../test-harness/adapters/json-schema-differ.js';
import { compare, type Schema, type BridgeState } from '../steps/bridge-state.js';

function scalar(description: string): Schema {
  if (description === 'a string') return { type: 'string' };
  if (description === 'a number') return { type: 'number' };
  if (description === 'a string or a number') return { type: ['string', 'number'] };
  const match = /^a string with description "([^"]+)"$/.exec(description);
  if (match) return { type: 'string', description: match[1] };
  throw new Error('Unknown value definition: ' + description);
}

function setupStringContract(bridge: BridgeState) {
  bridge.schema = { type: 'string' };
}

function compareNumberRevision(bridge: BridgeState) {
  compare(bridge, { type: 'number' });
}

function expectTraceField(bridge: BridgeState, key: string) {
  for (const trace of bridge.comparison!.traces) expect(trace).toHaveProperty(key);
}

Feature(
  base,
  'acceptance/features/schema-comparison-results.feature',
  ({ test, Scenario, Examples }) => {
    test(
      ...Scenario('Follow a change from the old schema to the proposed schema'),
      async ({ Given, When, Then, And, bridge }) => {
        await Given('a contract currently accepts strings', () => setupStringContract(bridge));
        await When('I compare it with a revision accepting only numbers', () =>
          compareNumberRevision(bridge)
        );
        await Then('the comparison provides at least one change trace', () => {
          expect(bridge.comparison!.traces.length).toBeGreaterThan(0);
        });
        await And('each trace contains a "left" field', () => expectTraceField(bridge, 'left'));
        await And('each trace contains a "right" field', () => expectTraceField(bridge, 'right'));
        await And('each trace contains a "compatibility" field', () =>
          expectTraceField(bridge, 'compatibility')
        );
        await And('each compatibility value is "compatible", "incompatible" or "unknown"', () => {
          const first = 'compatible';
          const second = 'incompatible';
          const third = 'unknown';

          for (const trace of bridge.comparison!.traces) {
            expect([first, second, third]).toContain(trace.compatibility);
          }
        });
      }
    );

    for (const example of Examples('Find a reason for the verdict when a revision <change>')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given('a contract currently accepts strings', () => setupStringContract(bridge));
        await When(`I compare it with a revision accepting ${row.values}`, () => {
          switch (row.values) {
            case 'only numbers':
              return compareNumberRevision(bridge);

            case 'strings or numbers':
              compare(bridge, { type: ['string', 'number'] });

              break;
            default:
              throw new Error('Unknown values: ' + row.values);
          }
        });
        await Then(`at least one change trace is marked "${row.verdict}"`, () => {
          const verdict = row.verdict;

          expect(bridge.comparison!.traces.some((trace) => trace.compatibility === verdict)).toBe(
            true
          );
        });
      });
    }

    for (const example of Examples('Read the next version after <change> in 1.2.3')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given(`version 1.2.3 of the contract describes ${row.published}`, () => {
          const version = '1.2.3';
          const published = row.published;

          bridge.version = version;
          bridge.schema = scalar(published);
        });
        await When(`I compare it with a proposal describing ${row.proposed}`, () => {
          const proposed = row.proposed;

          compare(bridge, scalar(proposed));
        });
        await Then('the proposed version has exactly these components', (table) =>
          expectVersionComponents(bridge, table)
        );
      });
    }

    test(
      ...Scenario('The published version includes a tag prefix'),
      async ({ Given, When, Then, bridge }) => {
        await Given('a string contract whose current version is "v1.2.3"', () => {
          const version = 'v1.2.3';

          bridge.schema = { type: 'string' };
          bridge.version = version;
        });
        await When('I compare it with a revision accepting only numbers', () =>
          compareNumberRevision(bridge)
        );
        await Then('the proposed version string is "2.0.0"', () =>
          expectProposedVersion(bridge, '2.0.0')
        );
      }
    );

    test(
      ...Scenario('A breaking change alone does not supply a starting version'),
      async ({ Given, When, Then, bridge }) => {
        await Given('a string contract with no current version', () => {
          bridge.schema = { type: 'string' };
          delete bridge.version;
        });
        await When('I compare it with a revision accepting only numbers', () =>
          compareNumberRevision(bridge)
        );
        await Then('the comparison returns null for "newVersion"', () => {
          expect(bridge.comparison!.newVersion).toBeNull();
        });
      }
    );

    for (const example of Examples('Request a compatibility verdict for <change>')) {
      test(...example, async ({ Given, When, Then, row, bridge }) => {
        await Given(`the current contract describes ${row.published}`, () => {
          const description = row.published;

          bridge.schema = scalar(description);
        });
        await When(
          `I request the compatibility verdict for a revision describing ${row.proposed}`,
          () => {
            const description = row.proposed;

            bridge.verdict = checkCompatibility(bridge.schema!, scalar(description));
          }
        );
        await Then(`the verdict is "${row.verdict}"`, () => {
          const verdict = row.verdict;

          expect(bridge.verdict).toBe(verdict);
        });
      });
    }
  }
);
