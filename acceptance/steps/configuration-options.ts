import path from 'node:path';
import { stringify } from 'yaml';
import { Given, Then, expect } from '../support/bdd.js';
import { copyFixture, fileExists, writeFile } from '../support/helpers.js';
import { config, orderFile, petstoreFile } from './project-documents.js';

function apiSettings(dir: string, options: object = {}) {
  const api = { name: 'api', type: 'openapi', path: 'specs/api.yaml', lint: false };
  copyFixture(petstoreFile, path.join(dir, api.path));
  writeFile(dir, 'contractual.yaml', stringify({ contracts: [api], ...options }));
}

function addSettings(dir: string, options: object) {
  writeFile(dir, 'contractual.yaml', stringify({ ...config(dir), ...options }));
}

Given('the project has an empty .contractual\\/versions.json object', ({ workspace }) => {
  writeFile(workspace.dir, '.contractual/versions.json', '{}');
});

Given(
  'contractual.yaml only lists the OpenAPI contract api at specs\\/api.yaml with lint disabled',
  ({ workspace }) => {
    apiSettings(workspace.dir);
  }
);

Given(
  'the API has lint disabled and changesets use automatic detection with no pull request requirement',
  ({ workspace }) => {
    apiSettings(workspace.dir, { changeset: { autoDetect: true, requireOnPR: false } });
  }
);

Given('the API has lint disabled and no AI settings', ({ workspace }) => {
  apiSettings(workspace.dir);
});

Given(
  'changesets are required on pull requests with automatic detection {word}',
  ({ workspace }, detection: string) => {
    addSettings(workspace.dir, {
      changeset: { autoDetect: detection === 'on', requireOnPR: true },
    });
  }
);

Given(
  'the API has lint disabled and Anthropic explanations enabled with no changeset settings',
  ({ workspace }) => {
    apiSettings(workspace.dir, { ai: { provider: 'anthropic', features: { explain: true } } });
  }
);

Given(
  'the API has lint disabled and the team selected Anthropic claude-3-sonnet with every AI feature off',
  ({ workspace }) => {
    apiSettings(workspace.dir, {
      ai: {
        provider: 'anthropic',
        model: 'claude-3-sonnet',
        features: { explain: false, changelog: false, enhance: false },
      },
    });
  }
);

Given(
  'all-schemas uses "schemas\\/*.json" with lint disabled and the Order schema is in schemas\\/order.json',
  ({ workspace }) => {
    writeFile(
      workspace.dir,
      'contractual.yaml',
      stringify({
        contracts: [
          { name: 'all-schemas', type: 'json-schema', path: 'schemas/*.json', lint: false },
        ],
      })
    );
    copyFixture(orderFile, path.join(workspace.dir, 'schemas/order.json'));
  }
);

Given('nested-api uses {string} with lint disabled', ({ workspace }, file: string) => {
  writeFile(
    workspace.dir,
    'contractual.yaml',
    stringify({ contracts: [{ name: 'nested-api', type: 'openapi', path: file, lint: false }] })
  );
  copyFixture(petstoreFile, path.join(workspace.dir, file));
});

Given(
  'full-contract uses Spectral, oasdiff and a TypeScript Axios client generator for specs\\/api.yaml',
  ({ workspace }) => {
    const contract = {
      name: 'full-contract',
      type: 'openapi',
      path: 'specs/api.yaml',
      lint: 'spectral',
      breaking: 'oasdiff',
      generate: ['openapi-generator generate -i specs/api.yaml -g typescript-axios -o ./client'],
    };
    apiSettings(workspace.dir, { contracts: [contract] });
  }
);

Given(
  'the API uses Spectral while the events JSON Schema opts out of lint and compatibility checks',
  ({ workspace }) => {
    const contracts = [
      { name: 'api', type: 'openapi', path: 'specs/api.yaml', lint: 'spectral' },
      {
        name: 'events',
        type: 'json-schema',
        path: 'schemas/events.json',
        lint: false,
        breaking: false,
      },
    ];
    apiSettings(workspace.dir, { contracts });
    copyFixture(orderFile, path.join(workspace.dir, 'schemas/events.json'));
  }
);

Given('Anthropic explanations are enabled with changelogs off', ({ workspace }) => {
  addSettings(workspace.dir, {
    ai: { provider: 'anthropic', features: { explain: true, changelog: false } },
  });
});

Then(
  'the only contract in contractual.yaml is still named {string} with type {string}',
  ({ workspace }, name: string, type: string) => {
    const { contracts } = config(workspace.dir);
    expect(contracts).toHaveLength(1);
    expect(contracts[0]).toMatchObject({ name, type });
  }
);

Then(
  /^contractual\.yaml keeps changeset\.autoDetect (true|false) and changeset\.requireOnPR (true|false)$/,
  ({ workspace }, automatic: string, required: string) => {
    expect(config(workspace.dir).changeset).toMatchObject({
      autoDetect: automatic === 'true',
      requireOnPR: required === 'true',
    });
  }
);

Then('contractual.yaml still has no ai section', ({ workspace }) => {
  expect(config(workspace.dir).ai).toBeUndefined();
});

Then('contractual.yaml still has no changeset section', ({ workspace }) => {
  expect(config(workspace.dir).changeset).toBeUndefined();
});

Then(
  'contractual.yaml keeps {string} as the provider with explanations enabled',
  ({ workspace }, provider: string) => {
    expect(config(workspace.dir).ai).toMatchObject({ provider, features: { explain: true } });
  }
);

Then(
  'contractual.yaml keeps provider {string} and model {string}',
  ({ workspace }, provider: string, model: string) => {
    expect(config(workspace.dir).ai).toMatchObject({ provider, model });
  }
);

Then('explain, changelog and enhance all remain false', ({ workspace }) => {
  expect(config(workspace.dir).ai?.features).toMatchObject({
    explain: false,
    changelog: false,
    enhance: false,
  });
});

Then('{string} still exists', ({ workspace }, file: string) => {
  expect(fileExists(workspace.dir, file)).toBe(true);
});

Then(
  'the first contract still sets lint to {string} and breaking to {string}',
  ({ workspace }, lint: string, breaking: string) => {
    expect(config(workspace.dir).contracts[0]).toMatchObject({ lint, breaking });
  }
);

Then('its only generation command is {string}', ({ workspace }, command: string) => {
  expect(config(workspace.dir).contracts[0].generate).toEqual([command]);
});

Then(
  'contractual.yaml still lists two contracts with Spectral on the first and both checks disabled on the second',
  ({ workspace }) => {
    const { contracts } = config(workspace.dir);
    expect(contracts).toHaveLength(2);
    expect(contracts[0].lint).toBe('spectral');
    expect(contracts[1]).toMatchObject({ lint: false, breaking: false });
  }
);

Then('automatic detection and AI explanations both remain enabled', ({ workspace }) => {
  const { ai, changeset } = config(workspace.dir);
  expect(changeset?.autoDetect).toBe(true);
  expect(ai?.features.explain).toBe(true);
});
