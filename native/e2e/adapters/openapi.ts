import type { DiffResult, RawChange } from '../../../packages/types/governance.js';
import { callNative } from './transport.js';

export function diffOpenApiObjects(
  oldSpec: Record<string, unknown>,
  newSpec: Record<string, unknown>
): DiffResult {
  return callNative('openapi.diffObjects', { oldSpec, newSpec });
}

export function diffStructural(
  oldSpec: Record<string, unknown>,
  newSpec: Record<string, unknown>
): RawChange[] {
  return callNative('openapi.diffStructural', { oldSpec, newSpec });
}
