import { Given, When, Then, expect, type Workspace } from '../support/bdd.js';
import {
  fileExists,
  readFile,
  readJSON,
  readYAML,
  setupRepoWithConfig,
  writeFile,
} from '../support/helpers.js';
import { type Contract, fixture, propose, record, schema, versions } from '../support/review.js';
import {
  config,
  orderFile,
  petstore,
  petstoreFile,
  compareWithRelease,
} from './project-documents.js';

const api = { name: 'api', type: 'openapi', path: 'specs/api.yaml' };

function yaml(version: string, title = 'API') {
  return 'openapi: 3.0.3\ninfo:\n  title: ' + title + '\n  version: ' + version + '\npaths: {}\n';
}

function copies(dir: string, contract: Contract, contents: string) {
  writeFile(dir, contract.path, contents);
  const ext = contract.path.endsWith('.json') ? '.json' : '.yaml';
  writeFile(dir, '.contractual/snapshots/' + contract.name + ext, contents);
}

function openapi(dir: string, version: string, syncVersion?: boolean) {
  const contract = { ...api, syncVersion };
  setupRepoWithConfig(dir, [contract]);
  copies(dir, contract, yaml(version));
  record(dir, { api: version });
}

function info(dir: string, file: string) {
  const reader = file.endsWith('.json') ? readJSON : readYAML;
  return (reader(dir, file) as { info: { version: string } }).info;
}

Given('the project has no contracts or recorded versions', ({ workspace: { dir } }) => {
  writeFile(dir, 'contractual.yaml', 'contracts: []\n');
  writeFile(dir, '.contractual/versions.json', '{}');
});
Given(/^specs\/api\.yaml is an OpenAPI document declaring 0\.0\.0$/, ({ workspace }) => {
  writeFile(workspace.dir, api.path, yaml('0.0.0'));
});
When(
  'I add it as my-api with initial version 1.0.0, automatic confirmation and validation skipped',
  ({ workspace }) => {
    workspace.run(
      'contract add --name my-api --type openapi --path specs/api.yaml --initial-version 1.0.0 --yes --skip-validation'
    );
  }
);
Then(/^specs\/api\.yaml declares info\.version 1\.0\.0$/, ({ workspace }) => {
  expect(info(workspace.dir, api.path).version).toBe('1.0.0');
});
Then('the new snapshot my-api.yaml also declares info.version 1.0.0', ({ workspace }) => {
  const snapshot = '.contractual/snapshots/my-api.yaml';
  expect(fileExists(workspace.dir, snapshot)).toBe(true);
  expect(info(workspace.dir, snapshot).version).toBe('1.0.0');
});
Given('the OpenAPI document for api and its YAML snapshot both declare 0.0.0', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [api]);
  copies(workspace.dir, api, yaml('0.0.0', 'New API'));
});
Given('api has no recorded version and a major release is pending', ({ workspace }) => {
  propose(workspace.dir, 'initial.md', { api: 'major' }, '\n## api\n- Initial release');
});
Given(
  /^the OpenAPI (YAML|JSON) document (has info without a version|has no info section)$/,
  ({ workspace }, format, gap) => {
    const json = format === 'JSON';
    const contract = { ...api, path: json ? 'specs/api.json' : api.path };
    setupRepoWithConfig(workspace.dir, [contract]);
    const contents = json
      ? JSON.stringify({ openapi: '3.0.3', info: { title: 'Test' }, paths: {} }, null, 2) + '\n'
      : gap === 'has no info section'
        ? 'openapi: 3.0.3\npaths: {}\n'
        : 'openapi: 3.0.3\ninfo:\n  title: No Version API\npaths: {}\n';
    copies(workspace.dir, contract, contents);
  }
);
Given(
  'a {word} release is pending from the recorded version {word}',
  ({ workspace: { dir } }, bump, current) => {
    const [contract] = config(dir).contracts;
    record(dir, { [contract.name]: current });
    if (contract.name === 'petstore') {
      const sync = contract.syncVersion !== false;
      propose(
        dir,
        sync ? 'bump-petstore.md' : 'bump.md',
        { petstore: bump },
        sync ? '\n## petstore\n- Added new endpoint' : '\n## petstore\n- Added endpoint'
      );
    } else {
      const descriptions: Record<string, string> = {
        major: 'Initial release',
        minor: 'Initial feature',
        patch: 'Fix',
      };
      propose(
        dir,
        current === '0.0.0' ? 'initial.md' : 'bump.md',
        { api: bump },
        '\n## api\n- ' + descriptions[bump]
      );
    }
  }
);
Then('the document has an info section with version {word}', ({ workspace: { dir } }, version) => {
  const section = info(dir, config(dir).contracts[0].path);
  expect(section).toBeDefined();
  expect(section.version).toBe(version);
});

Given(
  'the OpenAPI YAML document is at {word} with a {word} release pending',
  ({ workspace }, current, change: string) => {
    openapi(workspace.dir, current);
    const proposals: Record<string, [string, string]> = {
      patch: ['fix.md', 'Bug fix'],
      minor: ['feature.md', 'New feature'],
      major: ['breaking.md', 'Breaking change'],
    };
    const [file, note] = proposals[change];
    propose(workspace.dir, file, { api: change }, '\n## api\n- ' + note);
  }
);
Given('the OpenAPI YAML document is at 1.0.0', ({ workspace }) => openapi(workspace.dir, '1.0.0'));
Given(
  'separate changesets request a patch, a minor release and a major release',
  ({ workspace }) => {
    propose(workspace.dir, 'fix.md', { api: 'patch' }, '\n## api\n- Fix');
    propose(workspace.dir, 'feature.md', { api: 'minor' }, '\n## api\n- Feature');
    propose(workspace.dir, 'breaking.md', { api: 'major' }, '\n## api\n- Breaking');
  }
);
Then(
  /^the (?:api )?document (?:still )?declares info\.version ([\d.]+)$/,
  ({ workspace }, version) => {
    expect(info(workspace.dir, api.path).version).toBe(version);
  }
);
Given('the OpenAPI YAML document for api is recorded at 1.0.0', ({ workspace }) =>
  openapi(workspace.dir, '1.0.0')
);
When('I request a minor release for api', ({ workspace }) => {
  propose(workspace.dir, 'feature.md', { api: 'minor' }, '\n## api\n- Beta feature');
});
Then("the document's info.version begins with 1.1.0-beta", ({ workspace }) => {
  expect(info(workspace.dir, api.path).version).toMatch(/^1\.1\.0-beta/);
});
Then('the recorded version of api matches that entire value', ({ workspace }) => {
  expect(versions(workspace.dir).api.version).toBe(info(workspace.dir, api.path).version);
});
Given(
  'the OpenAPI YAML includes the comments {string} and {string}',
  ({ workspace: { dir } }, title, note) => {
    setupRepoWithConfig(dir, [api]);
    writeFile(
      dir,
      api.path,
      title +
        '\nopenapi: 3.0.3\ninfo:\n  title: My API\n  ' +
        note +
        '\n  version: 1.0.0\npaths: {}\n'
    );
    fixture(dir, petstoreFile, '.contractual/snapshots/api.yaml');
  }
);
Given('a patch is pending for version 1.0.0', ({ workspace }) => {
  record(workspace.dir, { api: '1.0.0' });
  propose(workspace.dir, 'bump.md', { api: 'patch' }, '\n## api\n- Fixed bug');
});
Then('the YAML reads {string}', ({ workspace }, line) =>
  expect(readFile(workspace.dir, api.path)).toContain(line)
);
Then('both original comments are still in the file', ({ workspace }) => {
  const content = readFile(workspace.dir, api.path);
  expect(content).toContain('# My API spec');
  expect(content).toContain('# Current version');
});

Given("Petstore's OpenAPI YAML and snapshot declare 1.0.27", ({ workspace }) => {
  compareWithRelease(workspace.dir, petstore, petstoreFile, petstoreFile);
});
Given('the OpenAPI JSON document and snapshot match at 2.0.0', ({ workspace: { dir } }) => {
  const contract = { ...api, path: 'specs/api.json' };
  setupRepoWithConfig(dir, [contract]);
  copies(
    dir,
    contract,
    JSON.stringify(
      { openapi: '3.0.3', info: { title: 'My API', version: '2.0.0' }, paths: {} },
      null,
      2
    ) + '\n'
  );
  record(dir, { api: '2.0.0' });
});
Given('a major release is pending', ({ workspace }) =>
  propose(workspace.dir, 'bump.md', { api: 'major' }, '\n## api\n- Breaking change')
);
Given(
  'events is an AsyncAPI 2.6.0 document at 1.0.0 with a minor release pending',
  ({ workspace: { dir } }) => {
    const events = { name: 'events', type: 'asyncapi', path: 'specs/events.yaml' };
    setupRepoWithConfig(dir, [events]);
    copies(
      dir,
      events,
      'asyncapi: 2.6.0\ninfo:\n  title: Events API\n  version: 1.0.0\nchannels: {}\n'
    );
    record(dir, { events: '1.0.0' });
    propose(dir, 'event-change.md', { events: 'minor' }, '\n## events\n- Added new channel');
  }
);
Then(
  'the document and its snapshot both declare info.version {word}',
  ({ workspace: { dir } }, version) => {
    const [contract] = config(dir).contracts;
    const extension = contract.path.endsWith('.json') ? '.json' : '.yaml';
    expect(info(dir, contract.path).version).toBe(version);
    expect(info(dir, '.contractual/snapshots/' + contract.name + extension).version).toBe(version);
  }
);
Given(
  'data-contract is an ODCS 3.0.0 document at 1.0.0 with a minor release pending',
  ({ workspace: { dir } }) => {
    const data = { name: 'data-contract', type: 'odcs', path: 'specs/contract.yaml' };
    setupRepoWithConfig(dir, [data]);
    copies(
      dir,
      data,
      'dataContractSpecification: 3.0.0\nkind: DataContract\nversion: 1.0.0\ninfo:\n  title: Sales Data\n'
    );
    record(dir, { 'data-contract': '1.0.0' });
    propose(
      dir,
      'schema-update.md',
      { 'data-contract': 'minor' },
      '\n## data-contract\n- Added new column'
    );
  }
);
Then('the document and its snapshot both declare a top-level version of 1.1.0', ({ workspace }) => {
  for (const path of ['specs/contract.yaml', '.contractual/snapshots/data-contract.yaml']) {
    expect((readYAML(workspace.dir, path) as { version: string }).version).toBe('1.1.0');
  }
});

function saveOrder(workspace: Workspace) {
  fixture(workspace.dir, orderFile, 'schemas/order.json');
  fixture(workspace.dir, orderFile, '.contractual/snapshots/order.json');
  workspace.review.originalOrder = readFile(workspace.dir, 'schemas/order.json');
}
Given('order is a JSON Schema at 1.0.0 with a minor release pending', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [schema('order')]);
  saveOrder(workspace);
  record(workspace.dir, { order: '1.0.0' });
  propose(workspace.dir, 'bump.md', { order: 'minor' }, '\n## order\n- Added field');
});
Given(
  'one changeset requests minor releases for OpenAPI api and JSON Schema order, both at 1.0.0',
  ({ workspace }) => {
    setupRepoWithConfig(workspace.dir, [api, schema('order')]);
    copies(workspace.dir, api, yaml('1.0.0'));
    saveOrder(workspace);
    record(workspace.dir, { api: '1.0.0', order: '1.0.0' });
    propose(
      workspace.dir,
      'bump.md',
      { api: 'minor', order: 'minor' },
      '\n## api\n- Feature\n\n## order\n- Field added'
    );
  }
);
Then('the order schema is byte-for-byte unchanged', ({ workspace }) => {
  expect(readFile(workspace.dir, 'schemas/order.json')).toBe(workspace.review.originalOrder);
});
Then('both api and order are recorded at 1.1.0', ({ workspace }) => {
  const current = versions(workspace.dir);
  expect(current.api.version).toBe('1.1.0');
  expect(current.order.version).toBe('1.1.0');
});

Given(
  'one changeset requests a minor release for orders-api from 1.0.0 and a patch for users-api from 2.0.0',
  ({ workspace }) => {
    record(workspace.dir, { 'orders-api': '1.0.0', 'users-api': '2.0.0' });
    propose(
      workspace.dir,
      'update.md',
      { 'orders-api': 'minor', 'users-api': 'patch' },
      '\n## orders-api\n- New endpoint\n\n## users-api\n- Fix typo'
    );
  }
);
Given('both are OpenAPI YAML documents', ({ workspace: { dir } }) => {
  const orders = { ...api, name: 'orders-api', path: 'specs/orders.yaml' };
  const users = { ...api, name: 'users-api', path: 'specs/users.yaml' };
  setupRepoWithConfig(dir, [orders, users]);
  copies(dir, orders, yaml('1.0.0', 'Orders'));
  copies(dir, users, yaml('2.0.0', 'Users'));
});
Then(
  'the orders-api document declares 1.1.0 and the users-api document declares 2.0.1',
  ({ workspace: { dir } }) => {
    expect(info(dir, 'specs/orders.yaml').version).toBe('1.1.0');
    expect(info(dir, 'specs/users.yaml').version).toBe('2.0.1');
  }
);
Then(
  'their snapshots declare 1.1.0 for orders-api and 2.0.1 for users-api',
  ({ workspace: { dir } }) => {
    expect(info(dir, '.contractual/snapshots/orders-api.yaml').version).toBe('1.1.0');
    expect(info(dir, '.contractual/snapshots/users-api.yaml').version).toBe('2.0.1');
  }
);

Given('Petstore declares 1.0.27 and has syncVersion disabled', ({ workspace }) => {
  compareWithRelease(
    workspace.dir,
    { ...petstore, syncVersion: false },
    petstoreFile,
    petstoreFile
  );
});
Then('Petstore still declares info.version 1.0.27', ({ workspace }) => {
  expect(info(workspace.dir, petstore.path).version).toBe('1.0.27');
});
const synced = { ...api, name: 'synced-api', path: 'specs/synced.yaml' };
const unsynced = { ...api, name: 'unsynced-api', path: 'specs/unsynced.yaml' };
Given(
  'synced-api and unsynced-api are OpenAPI documents at 1.0.0 sharing a minor release request',
  ({ workspace: { dir } }) => {
    for (const contract of [synced, unsynced]) copies(dir, contract, yaml('1.0.0', 'Test'));
    record(dir, { 'synced-api': '1.0.0', 'unsynced-api': '1.0.0' });
    propose(
      dir,
      'bump-both.md',
      { 'synced-api': 'minor', 'unsynced-api': 'minor' },
      '\n## synced-api\n- Change\n\n## unsynced-api\n- Change'
    );
  }
);
Given('only unsynced-api has syncVersion disabled', ({ workspace }) => {
  setupRepoWithConfig(workspace.dir, [synced, { ...unsynced, syncVersion: false }]);
});
Then(
  'synced-api declares 1.1.0 while unsynced-api still declares 1.0.0',
  ({ workspace: { dir } }) => {
    expect(info(dir, synced.path).version).toBe('1.1.0');
    expect(info(dir, unsynced.path).version).toBe('1.0.0');
  }
);
Then('the recorded versions of both APIs are 1.1.0', ({ workspace }) => {
  const current = versions(workspace.dir);
  expect(current['synced-api'].version).toBe('1.1.0');
  expect(current['unsynced-api'].version).toBe('1.1.0');
});
Given('api uses the default synchronization settings for its OpenAPI YAML', ({ workspace }) =>
  openapi(workspace.dir, '1.0.0')
);
Given('api has syncVersion enabled for its OpenAPI YAML', ({ workspace }) =>
  openapi(workspace.dir, '1.0.0', true)
);
Given('a minor release is pending from version 1.0.0', ({ workspace }) => {
  propose(workspace.dir, 'bump.md', { api: 'minor' }, '\n## api\n- Feature');
});
