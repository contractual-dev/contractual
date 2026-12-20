import type { LintIssue, LintSeverity } from '../../../packages/types/governance.js';
import { callNative } from './transport.js';

interface RuleMetadata {
  id: string;
  description: string;
  severity: LintSeverity;
}

export const LINT_RULES = callNative<RuleMetadata[]>('jsonschema.lintRules').map((rule) => ({
  ...rule,
  check(schema: unknown, path: string, root: unknown): LintIssue[] {
    return callNative('jsonschema.checkLintRule', {
      id: rule.id,
      schema,
      path,
      root,
      sameRoot: schema === root,
    });
  },
}));

export function getAvailableRules(): string[] {
  return callNative('jsonschema.availableLintRules');
}

export function getRuleDescription(id: string): string | undefined {
  return callNative<string | null>('jsonschema.lintRuleDescription', { id }) ?? undefined;
}

export function runLintRules(
  schema: unknown,
  enabledRules?: Set<string>,
  disabledRules?: Set<string>
): LintIssue[] {
  return callNative('jsonschema.runLintRules', { schema, enabledRules, disabledRules });
}
