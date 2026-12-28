import { test as base, expect, type Workspace } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { readFileSync } from 'node:fs';
import { parse } from 'yaml';
import type { PreviewStep } from '../steps/cli-state.js';

function packagingWorkflow() {
  return parse(
    readFileSync(new URL('../../.github/workflows/native-package.yml', import.meta.url), 'utf8')
  );
}

function loadPreview(workspace: Workspace) {
  workspace.state.workflowSource = readFileSync(
    new URL('../../.github/workflows/release-preview.yml', import.meta.url),
    'utf8'
  );
}

Feature(base, 'acceptance/features/release-preview-trust.feature', ({ test, Scenario }) => {
  test(
    ...Scenario('Only next supplies the source for a preview'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the release preview definition in .github/workflows/release-preview.yml', () =>
        loadPreview(workspace)
      );
      await When('I inspect the manual inputs and the preview job', () => {
        const workflow = parse(workspace.state.workflowSource!);
        workspace.state.inputs = workflow.on.workflow_dispatch.inputs;
        workspace.state.preview = workflow.jobs.preview;
      });
      await Then('the operator has no "target_branch" input', () => {
        const input = 'target_branch';

        expect(workspace.state.inputs).not.toHaveProperty(input);
      });
      await And('the job requires exactly "github.ref == \'refs/heads/next\'"', () => {
        const condition = "github.ref == 'refs/heads/next'";

        expect(workspace.state.preview!.if).toBe(condition);
      });
      await And('the first checkout selects "next" with persist-credentials set to false', () => {
        const ref = 'next';

        const checkout = workspace.state.preview!.steps.find((step) =>
          step.uses?.startsWith('actions/checkout@')
        );
        expect(checkout?.with?.ref).toBe(ref);
        expect(checkout?.with?.['persist-credentials']).toBe(false);
      });
      await And(
        'the reusable packaging job checks out the triggering commit without saving credentials',
        () => {
          const steps: PreviewStep[] = packagingWorkflow().jobs.package.steps;
          const checkouts = steps.filter((step) => step.uses?.startsWith('actions/checkout@'));
          expect(checkouts).toMatchObject([
            { with: { ref: '${{ github.sha }}', 'persist-credentials': false } },
          ]);
        }
      );
    }
  );

  test(
    ...Scenario('The preview reads repository contents without sharing a cache'),
    async ({ Given, When, Then, And, workspace }) => {
      await Given('the release preview definition in .github/workflows/release-preview.yml', () =>
        loadPreview(workspace)
      );
      await When('I inspect the workflow permissions and the preview steps', () => {
        const workflow = parse(workspace.state.workflowSource!);
        workspace.state.permissions = workflow.permissions;
        workspace.state.preview = workflow.jobs.preview;
      });
      await Then('the complete permission set is "contents: read"', () => {
        const permissions = 'contents: read';

        expect(workspace.state.permissions).toEqual(parse(permissions));
      });
      await And(
        'no preview step uses an action under "actions/cache/" or a version of "actions/cache@"',
        () => {
          const path = 'actions/cache/';
          const version = 'actions/cache@';

          for (const step of workspace.state.preview!.steps) {
            expect((step.uses ?? '').startsWith(path)).toBe(false);
            expect((step.uses ?? '').startsWith(version)).toBe(false);
          }
        }
      );
      await And('every preview step leaves the "cache" input unset', () => {
        const input = 'cache';

        for (const step of workspace.state.preview!.steps)
          expect(step.with?.[input]).toBeUndefined();
      });
      await And(
        'the reusable packaging job reads repository contents without writing or sharing a cache',
        () => {
          const workflow = packagingWorkflow();
          const job = workflow.jobs.package;
          expect(job.permissions ?? workflow.permissions).toEqual({ contents: 'read' });
          for (const step of job.steps) {
            expect(step.uses ?? '').not.toMatch(/^actions\/cache(?:@|\/)/);
            expect(step.with?.cache).toBeUndefined();
          }
        }
      );
    }
  );
});
