import type { ChangeSeverity, DiffResult, RawChange } from '../../../packages/types/governance.js';
import { callNative } from './transport.js';

interface AssembleOptions {
  contract?: string;
  classifyFn?: (change: RawChange, newSchema: unknown) => ChangeSeverity;
}

export function walk(oldSchema: unknown, newSchema: unknown, basePath?: string): RawChange[] {
  return callNative('core.walk', { oldSchema, newSchema, basePath });
}

export function deepEqual(left: unknown, right: unknown): boolean {
  return callNative('core.deepEqual', { left, right });
}

export function assembleResult(
  changes: RawChange[],
  newSchema: unknown,
  options?: AssembleOptions
): DiffResult {
  if (options?.classifyFn !== undefined) {
    throw new Error('The native test bridge cannot transport a JavaScript classification callback');
  }
  return callNative('core.assembleResult', { changes, newSchema, contract: options?.contract });
}
