import type {
  CompareResult,
  LintIssue,
  LintResult,
  ResolvedContract,
  StrandsCompatibility,
} from '../../test-harness/adapters/types.js';
import { compareSchemas } from '../../test-harness/adapters/json-schema-differ.js';

export type Schema = Record<string, unknown>;
type Rules = typeof import('../../test-harness/adapters/json-schema-rules.js');

export interface BridgeState {
  schema?: Schema;
  nestedField?: Schema;
  condition?: Schema;
  version?: string;
  comparison?: CompareResult;
  verdict?: StrandsCompatibility;
  choice?: 'oneOf' | 'anyOf';
  file?: string;
  pattern?: string;
  resolved?: ResolvedContract[];
  resolutionError?: unknown;
  diagnosticError?: unknown;
  catalog?: Rules;
  ruleIds?: string[];
  descriptions?: { expected: string; actual?: string }[];
  severities?: string[];
  formats?: string[];
  reports?: LintIssue[][];
  findings?: LintIssue[];
  finding?: LintIssue;
  disabled?: Set<string>;
  report?: LintResult;
}

export function compare(state: BridgeState, proposal: Schema) {
  if (!state.schema) throw new Error('Missing published schema');
  state.comparison = compareSchemas(
    state.schema,
    proposal,
    state.version === undefined ? undefined : { currentVersion: state.version }
  );
}
