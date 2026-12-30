import { stringify } from 'yaml';
import { type Checkout, orders, success, expect } from './acme.js';

const source = 'orders.openapi.yaml';
const shared = 'shared/Order.yaml';
const repository = 'acme/orders';
const content = '/paths/~1orders/post/responses/201/content/';
const json = 'application/json';
const vendor = 'application/vnd.orders+json';
const xml = 'application/xml';
const schema = {
  type: 'object',
  required: ['id', 'items'],
  properties: { id: { type: 'string' }, items: { type: 'array', items: { type: 'string' } } },
};

function writeOrders(acme: Checkout, formats: string[], optional?: string, external = false) {
  const media = Object.fromEntries(
    formats.map((type) => {
      if (external) return [type, { schema: { $ref: './' + shared } }];
      return [type, { schema: type === optional ? { ...schema, required: ['id'] } : schema }];
    })
  );
  // README Orders. Keep the description even when the response no longer has a body.
  acme.write(
    source,
    stringify(
      {
        openapi: '3.1.0',
        info: {
          title: 'Orders',
          version: '1.0.0',
          license: { name: 'Apache License 2.0', identifier: 'Apache-2.0' },
        },
        servers: [{ url: 'https://orders.example.org' }],
        security: [],
        paths: {
          '/orders': {
            post: {
              operationId: 'createOrder',
              summary: 'Place an order',
              responses: {
                '201': { description: 'Order created', ...(formats.length && { content: media }) },
                '400': { description: 'Invalid order' },
              },
            },
          },
        },
      },
      { aliasDuplicateObjects: false }
    )
  );
}

async function action(acme: Checkout, operation: string, request: object) {
  acme.begin(['action', operation]);
  await acme.complete(JSON.stringify({ protocolVersion: 1, repository, ...request }));
  return JSON.parse(success(acme.result));
}

async function approve(acme: Checkout, formats: string, prepare?: () => void) {
  acme.git('remote', 'set-url', 'origin', 'https://github.com/' + repository + '.git');
  const external = formats === 'a referenced JSON schema';
  if (external) acme.write(shared, stringify(schema));
  writeOrders(
    acme,
    formats === 'JSON and vendor JSON' ? [json, vendor] : [json],
    undefined,
    external
  );
  prepare?.();
  acme.commit('Existing service');
  acme.git('switch', '-qc', 'register');
  success(
    acme.run([
      'project',
      'init',
      '--path',
      source,
      '--name',
      orders,
      '--initial-version',
      '1.0.0',
      '--yes',
    ])
  );
  const headSha = acme.commit('Register Orders');
  acme.git('switch', '-q', 'main');
  acme.git('merge', '--no-ff', '-qm', 'Register Orders', headSha);
  const baseSha = acme.git('rev-parse', 'HEAD');
  const plan = await action(acme, 'proposal', {
    baseSha,
    associations: [{ number: 1, mergeSha: baseSha, headSha }],
  });
  expect(plan.contracts).toEqual([{ name: orders, prior: '', next: '1.0.0' }]);
  acme.git('switch', '-qc', 'contractual/version-contracts');
  for (const file of plan.files) {
    if (file.content === null) acme.remove(file.path);
    else acme.write(file.path, file.content);
  }
  const proposal = acme.commit('Version Contracts');
  acme.git('switch', '-q', 'main');
  acme.git('merge', '--no-ff', '-qm', 'Approve Orders', proposal);
  return acme.git('rev-parse', 'HEAD');
}

async function check(acme: Checkout) {
  const baseSha = acme.git('rev-parse', 'main');
  const headSha = acme.commit('Change the 201 response');
  const proposedMergeSha = acme.git(
    'commit-tree',
    'HEAD^{tree}',
    '-p',
    baseSha,
    '-p',
    headSha,
    '-m',
    'Proposed merge'
  );
  const review = await action(acme, 'check', { baseSha, headSha, proposedMergeSha, strict: true });
  expect(review.errors).toEqual([]);
  expect(review.pr).toMatchObject({ from: baseSha, to: headSha });
  expect(review.cumulative.to).toBe(proposedMergeSha);
  return { review, baseSha, headSha, proposedMergeSha };
}

export { action, approve, check, content, json, vendor, xml, source, shared, schema, writeOrders };
