import type { ContractualConfig, ResolvedContract } from '../../../packages/types/config.js';
import { NativeEngineError, callNative } from './transport.js';

export class ConfigError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'ConfigError';
  }
}

export function resolveContractPaths(
  config: ContractualConfig,
  configDir: string
): ResolvedContract[] {
  try {
    return callNative('config.resolveContractPaths', { config, configDir });
  } catch (error) {
    if (error instanceof NativeEngineError && error.kind === 'ConfigError') {
      throw new ConfigError(error.message);
    }
    throw error;
  }
}
