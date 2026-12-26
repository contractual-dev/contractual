import { stringify } from 'yaml';
import { Given, When, Then, expect } from '../support/bdd.js';
import { writeFile } from '../support/helpers.js';
import { config } from './project-documents.js';

Given(
  'a project with no recorded versions points {string} at {string} with type {string}',
  ({ workspace }, name: string, path: string, type: string) => {
    writeFile(workspace.dir, 'contractual.yaml', stringify({ contracts: [{ name, type, path }] }));
    writeFile(workspace.dir, '.contractual/versions.json', '{}');
  }
);

Given(
  'the referenced file describes Events API 1.0.0 using AsyncAPI 2.6.0 with no channels',
  ({ workspace }) => {
    const document = {
      asyncapi: '2.6.0',
      info: { title: 'Events API', version: '1.0.0' },
      channels: {},
    };
    writeFile(workspace.dir, config(workspace.dir).contracts[0].path, stringify(document));
  }
);

Given(
  'the referenced file describes Data Contract 1.0.0 using dataContractSpecification 1.0.0',
  ({ workspace }) => {
    const document = {
      dataContractSpecification: '1.0.0',
      info: { title: 'Data Contract', version: '1.0.0' },
    };
    writeFile(workspace.dir, config(workspace.dir).contracts[0].path, stringify(document));
  }
);

When('I read the contracts list from contractual.yaml', ({ workspace }) => {
  workspace.state.contracts = config(workspace.dir).contracts;
});

Then('the first entry declares type {string}', ({ workspace }, type: string) => {
  expect(workspace.state.contracts![0].type).toBe(type);
});
