import { mergeConfig } from 'vitest/config';
import legacy from '../../vitest.config.js';
import { nativeConfig } from './config.js';

export default mergeConfig(legacy, nativeConfig('unit'));
