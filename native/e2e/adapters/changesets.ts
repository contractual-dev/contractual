import type { ContractType } from '../../../packages/types/config.js';
import { callNative } from './transport.js';

export function updateSpecVersion(
  specPath: string,
  newVersion: string,
  contractType: ContractType
): boolean {
  return callNative('changesets.updateSpecVersion', { specPath, newVersion, contractType });
}
