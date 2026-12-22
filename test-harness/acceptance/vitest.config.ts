import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: { include: ['test-harness/acceptance/**/*.test.ts'] },
});
