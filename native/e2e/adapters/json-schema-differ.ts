import type {
  CompareOptions,
  CompareResult,
  StrandsCompatibility,
} from '../../../packages/differs.json-schema/src/types.js';
import { callNative } from './transport.js';

export function compareSchemas(
  sourceSchema: unknown,
  targetSchema: unknown,
  options?: CompareOptions
): CompareResult {
  return callNative('jsonschema.compareSchemas', { sourceSchema, targetSchema, options });
}

export function checkCompatibility(
  sourceSchema: unknown,
  targetSchema: unknown
): StrandsCompatibility {
  return callNative('jsonschema.checkCompatibility', { sourceSchema, targetSchema });
}
