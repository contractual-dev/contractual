import { mergeConfig } from 'vitest/config';
import legacy from '../../vitest.config.e2e.js';
import { nativeConfig } from './config.js';

export default mergeConfig(legacy, nativeConfig('e2e'));
