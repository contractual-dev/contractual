import { readFileSync } from 'node:fs';
import { parse } from 'yaml';
import { Given, When, Then, expect } from '../support/bdd.js';

Given(
  'the release preview definition in .github\\/workflows\\/release-preview.yml',
  ({ workspace }) => {
    workspace.state.workflowSource = readFileSync(
      new URL('../../.github/workflows/release-preview.yml', import.meta.url),
      'utf8'
    );
  }
);

When('I inspect the manual inputs and the preview job', ({ workspace }) => {
  const workflow = parse(workspace.state.workflowSource!);
  workspace.state.inputs = workflow.on.workflow_dispatch.inputs;
  workspace.state.preview = workflow.jobs.preview;
});

Then('the operator has no {string} input', ({ workspace }, input: string) => {
  expect(workspace.state.inputs).not.toHaveProperty(input);
});

Then('the job requires exactly {string}', ({ workspace }, condition: string) => {
  expect(workspace.state.preview!.if).toBe(condition);
});

Then(
  'the first checkout selects {string} with persist-credentials set to false',
  ({ workspace }, ref: string) => {
    const checkout = workspace.state.preview!.steps.find((step) =>
      step.uses?.startsWith('actions/checkout@')
    );
    expect(checkout?.with?.ref).toBe(ref);
    expect(checkout?.with?.['persist-credentials']).toBe(false);
  }
);

When('I inspect the workflow permissions and the preview steps', ({ workspace }) => {
  const workflow = parse(workspace.state.workflowSource!);
  workspace.state.permissions = workflow.permissions;
  workspace.state.preview = workflow.jobs.preview;
});

Then('the complete permission set is {string}', ({ workspace }, permissions: string) => {
  expect(workspace.state.permissions).toEqual(parse(permissions));
});

Then(
  'no preview step uses an action under {string} or a version of {string}',
  ({ workspace }, path: string, version: string) => {
    for (const step of workspace.state.preview!.steps) {
      expect((step.uses ?? '').startsWith(path)).toBe(false);
      expect((step.uses ?? '').startsWith(version)).toBe(false);
    }
  }
);

Then('every preview step leaves the {string} input unset', ({ workspace }, input: string) => {
  for (const step of workspace.state.preview!.steps) expect(step.with?.[input]).toBeUndefined();
});
