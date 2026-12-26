import { createBdd, test as base } from 'playwright-bdd';
import type { BridgeState } from '../steps/bridge-state.js';
import type { CliState } from '../steps/cli-state.js';
import { createTempGitRepo, createTempRepo, ensureCliBuilt, run } from './helpers.js';

export { expect } from '@playwright/test';

export class Workspace {
  private repo = createTempRepo();
  private lastResult?: ReturnType<typeof run>;
  readonly state: CliState = {};
  readonly review: { sharedFile?: string; originalOrder?: string } = {};

  get dir() {
    return this.repo.dir;
  }

  useGit() {
    this.cleanup();
    this.repo = createTempGitRepo();
  }

  run(command: string, options?: Parameters<typeof run>[2]) {
    ensureCliBuilt();
    this.lastResult = run(command.replace(/^contractual(?: |$)/, ''), this.dir, {
      expectFail: true,
      ...options,
    });
    return this.lastResult;
  }

  get result() {
    if (!this.lastResult) throw new Error('No CLI command has run in this scenario');
    return this.lastResult;
  }

  cleanup() {
    this.repo.cleanup();
  }
}

export const test = base.extend<{ workspace: Workspace; bridge: BridgeState }>({
  workspace: async ({}, use) => {
    const workspace = new Workspace();
    try {
      await use(workspace);
    } finally {
      workspace.cleanup();
    }
  },
  bridge: async ({}, use) => use({}),
});

export const { Given, When, Then } = createBdd(test, {
  tags: '@regression or @openapi-compatibility',
});
