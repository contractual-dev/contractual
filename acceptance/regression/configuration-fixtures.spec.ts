import { test as base, expect } from '../support/bdd.js';
import { Feature } from '../mapper/mapper.js';
import { stringify } from 'yaml';
import { writeFile } from '../support/helpers.js';
import { config } from '../steps/project-documents.js';

Feature(base, 'acceptance/features/configuration-fixtures.feature', ({ test, Examples }) => {
  for (const example of Examples('The project declares the format of <contract>')) {
    test(...example, async ({ Given, And, When, Then, row, workspace }) => {
      await Given(
        `a project with no recorded versions points "${row.contract}" at "${row.path}" with type "${row.type}"`,
        () => {
          const name = row.contract;
          const path = row.path;
          const type = row.type;

          writeFile(
            workspace.dir,
            'contractual.yaml',
            stringify({ contracts: [{ name, type, path }] })
          );
          writeFile(workspace.dir, '.contractual/versions.json', '{}');
        }
      );
      await And(`the referenced file describes ${row.document}`, () => {
        switch (row.document) {
          case 'Events API 1.0.0 using AsyncAPI 2.6.0 with no channels': {
            const document = {
              asyncapi: '2.6.0',
              info: { title: 'Events API', version: '1.0.0' },
              channels: {},
            };
            writeFile(workspace.dir, config(workspace.dir).contracts[0].path, stringify(document));

            break;
          }
          case 'Data Contract 1.0.0 using dataContractSpecification 1.0.0': {
            const document = {
              dataContractSpecification: '1.0.0',
              info: { title: 'Data Contract', version: '1.0.0' },
            };
            writeFile(workspace.dir, config(workspace.dir).contracts[0].path, stringify(document));

            break;
          }
          default:
            throw new Error('Unknown document: ' + row.document);
        }
      });
      await When('I read the contracts list from contractual.yaml', () => {
        workspace.state.contracts = config(workspace.dir).contracts;
      });
      await Then(`the first entry declares type "${row.type}"`, () => {
        const type = row.type;

        expect(workspace.state.contracts![0].type).toBe(type);
      });
    });
  }
});
