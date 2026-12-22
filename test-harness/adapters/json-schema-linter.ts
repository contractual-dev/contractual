import type { LintOptions, LintResult } from './types.js';
import { callNative } from './transport.js';

export async function lintJsonSchema(specPath: string, options?: LintOptions): Promise<LintResult> {
  return callNative('jsonschema.lintFile', { specPath, options });
}

export async function lintJsonSchemaObject(
  schema: unknown,
  options?: LintOptions
): Promise<LintResult> {
  return callNative('jsonschema.lintObject', { schema, options });
}
