import { readdirSync } from 'node:fs';
import { expect, type Workspace } from '../support/bdd.js';
import { order as originalOrder, register } from '../steps/project-documents.js';
import { fileExists, setupRepoWithConfig, listFiles } from '../support/helpers.js';
import { order, editOrder, schemas, versions } from '../support/review.js';
import { type StepArgument } from '../mapper/mapper.js';
import { type BridgeState } from '../steps/bridge-state.js';

export function expectEmptyDirectory(workspace: Workspace) {
  expect(readdirSync(workspace.dir)).toEqual([]);
}

export function expectSuccess(workspace: Workspace) {
  expect(workspace.result.exitCode, workspace.result.stderr).toBe(0);
}

export function expectExitCode(workspace: Workspace, status: number) {
  expect(workspace.result.exitCode, workspace.result.stderr).toBe(status);
}

export function expectFailure(workspace: Workspace) {
  expect(workspace.result.exitCode).not.toBe(0);
}

export function expectMessage(workspace: Workspace, term: string) {
  expect(workspace.result.stdout.toLowerCase()).toContain(term.toLowerCase());
}

export function expectChangesetCreated(workspace: Workspace) {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout).toMatch(/created changeset/i);
}

export function runWithTimeout(workspace: Workspace, command: string, seconds: number) {
  workspace.run(command, { timeout: seconds * 1000 });
}

export function expectNoConfig(workspace: Workspace) {
  expect(fileExists(workspace.dir, 'contractual.yaml')).toBe(false);
}

export function trackOrderWithoutSnapshot(workspace: Workspace) {
  register(workspace.dir, originalOrder);
}

export function expectNamedOutput(workspace: Workspace, name: string, word: string) {
  expect(workspace.result.exitCode).toBe(0);
  expect(workspace.result.stdout.toLowerCase()).toContain(name.toLowerCase());
  expect(workspace.result.stdout.toLowerCase()).toContain(word.toLowerCase());
}

export function configureNoContracts(workspace: Workspace) {
  setupRepoWithConfig(workspace.dir, []);
}

export function expectAnnouncement(workspace: Workspace) {
  return expect(workspace.result.stdout).toMatch(/created changeset/i);
}

export function expectNoChanges(workspace: Workspace) {
  return expect(workspace.result.stdout).toMatch(/no changes/i);
}

export function expectNoChangesets(workspace: Workspace) {
  return expect(listFiles(workspace.dir, '.contractual/changesets')).toHaveLength(0);
}

export function setupUnchangedOrder(workspace: Workspace) {
  return order(workspace.dir);
}

export function setupBreakingOrder(workspace: Workspace) {
  order(workspace.dir, 'field-removed');
}

export function setupStringAmount(workspace: Workspace) {
  return order(workspace.dir);
}

export function changeAmountType(workspace: Workspace) {
  return editOrder(workspace.dir, 'type-changed');
}

export function setupBothSnapshots(workspace: Workspace) {
  schemas(workspace.dir, { 'order-schema': '1.0.0', 'user-schema': '1.0.0' }, true);
}

export function removeOrderEmail(workspace: Workspace) {
  return editOrder(workspace.dir, 'field-removed');
}

export function expectNoChangesDetected(workspace: Workspace) {
  expect(workspace.result.stdout).toMatch(/no changes detected/i);
}

export function expectNoBreaks(workspace: Workspace) {
  expect(workspace.result.stdout).toMatch(/no.*change|no breaking/i);
}

export function expectBreakingReport(workspace: Workspace) {
  const report = JSON.parse(workspace.result.stdout);
  expect(report).toHaveProperty('hasBreaking');
  expect(report.hasBreaking).toBe(true);
}

export function setupOrderWithoutChangesets(workspace: Workspace) {
  schemas(workspace.dir, { 'order-schema': '1.0.0' });
}

export function setupOrder(workspace: Workspace) {
  schemas(workspace.dir, { 'order-schema': '1.0.0' });
}

export function expectVersion(workspace: Workspace, name: string, expected: string) {
  expect(versions(workspace.dir)[name].version).toBe(expected);
}

export function expectVersionBump(bridge: BridgeState, impact: string) {
  expect(bridge.comparison!.version).toBe(impact);
}

export function expectVersionComponents(bridge: BridgeState, table: StepArgument) {
  const [{ major, minor, patch, version }] = table.hashes();
  expect(bridge.comparison!.newVersion).toEqual({
    major: Number(major),
    minor: Number(minor),
    patch: Number(patch),
    version,
  });
}

export function expectProposedVersion(bridge: BridgeState, expected: string) {
  expect(bridge.comparison!.newVersion?.version).toBe(expected);
}

export function expectNoWarning(bridge: BridgeState, rule: string) {
  expect(bridge.report!.warnings.some((issue) => issue.rule === rule)).toBe(false);
}

export function expectSuccessfulOutput(workspace: Workspace, value: string) {
  expect(workspace.result.exitCode).toBe(0);
  if (/^v\d+\.\d+\.\d+$/.test(value)) expect(workspace.result.stdout).toContain(value);
  else expect(workspace.result.stdout.toLowerCase()).toContain(value.toLowerCase());
}
