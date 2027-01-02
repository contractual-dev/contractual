import { execFileSync, spawn } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, symlinkSync, writeFileSync } from 'node:fs';
import { createServer, request, type IncomingMessage, type ServerResponse } from 'node:http';
import type { AddressInfo, Socket } from 'node:net';
import { join, dirname } from 'node:path';
import { Duplex } from 'node:stream';
import { buffer } from 'node:stream/consumers';
import { setTimeout as delay } from 'node:timers/promises';

// Official verdaccio/verdaccio:6.10.3, preloaded on the runner. No pulls or uplinks.
const image =
  'verdaccio/verdaccio@sha256:7b067a47ae51fb9dff3dcdce60ec0a2cbd7650c208cb4b9f6d37cb1b09b39d43';
const accounts = ['publisher', 'second', 'reader', 'denied'] as const;
export type Actor = (typeof accounts)[number];
export type Hit = {
  method: string;
  path: string;
  actor?: Actor;
  status?: number;
  forwarded: boolean;
  upload?: Buffer;
  version?: string;
  channel?: string;
  latest?: string;
  digest?: string;
  completed?: number;
  replyFinished?: boolean;
  disconnected?: boolean;
};
export const writes = (hits: Hit[]) => hits.filter((h) => !['GET', 'HEAD'].includes(h.method));
export const uploads = (hits: Hit[]) => hits.filter((h) => h.upload);
export const accepted = (h: Hit) => h.status !== undefined && h.status >= 200 && h.status < 300;
export const archiveRead = (h: Hit, name: string, version: string) =>
  h.method === 'GET' &&
  h.path === '/@acme/' + name + '/-/' + name + '-' + version + '.tgz' &&
  accepted(h);

export function isolated(root: string, tools = ['git', 'node', 'npm']): NodeJS.ProcessEnv {
  const home = mkdtempSync(join(root, 'home-'));
  const bin = join(home, 'bin');
  for (const dir of [
    bin,
    join(home, 'tmp'),
    join(home, 'cache'),
    join(home, 'prefix', 'lib', 'node_modules'),
  ])
    mkdirSync(dir, { recursive: true });
  for (const tool of tools) {
    const executable =
      tool === 'git'
        ? execFileSync('which', ['git'], { encoding: 'utf8' }).trim()
        : join(dirname(process.execPath), tool);
    symlinkSync(executable, join(bin, tool));
  }
  return {
    HOME: home,
    PATH: bin,
    TMPDIR: join(home, 'tmp'),
    LANG: 'C',
    TZ: 'UTC',
    CI: 'true',
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_CONFIG_GLOBAL: '/dev/null',
    GIT_ALLOW_PROTOCOL: 'file',
    GIT_TERMINAL_PROMPT: '0',
    GIT_OPTIONAL_LOCKS: '0',
    GIT_TRACE2_EVENT: join(home, 'git.trace'),
    npm_config_cache: join(home, 'cache'),
    npm_config_prefix: join(home, 'prefix'),
    npm_config_userconfig: join(home, '.npmrc'),
    npm_config_globalconfig: '/dev/null',
    npm_config_registry: 'http://127.0.0.1:1/',
    npm_config_audit: 'false',
    npm_config_fund: 'false',
    npm_config_update_notifier: 'false',
    npm_config_ignore_scripts: 'true',
    npm_config_fetch_retries: '0',
    npm_config_fetch_timeout: '5000',
    npm_config_provenance: 'false',
    HTTP_PROXY: 'http://127.0.0.1:1',
    HTTPS_PROXY: 'http://127.0.0.1:1',
    NO_PROXY: '127.0.0.1,localhost',
  };
}

export class Registry {
  readonly requests: Hit[] = [];
  // A closed forward proxy observes even failed npm fallback attempts. Only
  // localhost is exempt. Never relay a CONNECT or an absolute-form request.
  readonly external: string[] = [];
  readonly secrets: string[] = [];
  readonly latest: (string | undefined)[] = [];
  readonly server = createServer((req, res) => {
    // Only the private Docker connection can reach Verdaccio during setup.
    if (this.auth.size !== accounts.length) {
      res.writeHead(503).end();
      return;
    }
    if (req.url?.startsWith('http')) {
      this.external.push(new URL(req.url).hostname);
      res.writeHead(403).end();
      return;
    }
    this.proxy(req, res).catch((error) => {
      this.error = error;
      res.destroy();
    });
  });
  readonly auth = new Map<Actor, string>();
  private container?: string;
  private error?: Error;
  private constructor(readonly root: string) {}
  get url() {
    return 'http://127.0.0.1:' + (this.server.address() as AddressInfo).port + '/';
  }
  before?: (hit: Hit) => Promise<'drop' | void>;
  after?: (hit: Hit, body: Buffer) => Promise<'drop' | Buffer | void>;
  observer?: (hit: Hit) => void;

  static async start(root: string, provider: 'guarded' | 'stock' = 'guarded') {
    const registry = new Registry(root);
    try {
      await registry.start(provider === 'guarded');
      return registry;
    } catch (error) {
      await registry.close();
      throw error;
    }
  }

  private async start(guarded: boolean) {
    this.server.on('connect', (request, socket) => {
      this.external.push((request.url ?? '').split(':')[0]);
      socket.destroy();
    });
    await new Promise<void>((resolve, reject) =>
      this.server.once('error', reject).listen(0, '127.0.0.1', resolve)
    );
    const conf = mkdtempSync(join(this.root, 'conf-'));
    // Install the deployable provider guard in the registry process. It
    // cannot see the recorder, actor schedule or the held HTTP request.
    if (guarded) {
      const plugin = join(conf, 'plugins', 'verdaccio-contractual');
      mkdirSync(plugin, { recursive: true, mode: 0o755 });
      for (const file of ['package.json', 'index.js']) {
        copyFileSync(
          new URL('../../adapters/verdaccio/verdaccio-contractual/' + file, import.meta.url),
          join(plugin, file)
        );
      }
    }
    const config = {
      ...(guarded && {
        plugins: './plugins',
        middlewares: { contractual: { scope: '@acme', endpoint: this.url } },
      }),
      storage: '/verdaccio/storage',
      uplinks: {},
      web: { enabled: false },
      auth: {
        htpasswd: {
          file: '/verdaccio/storage/htpasswd',
          algorithm: 'bcrypt',
          rounds: 12,
          max_users: accounts.length,
        },
      },
      packages: {
        '**': {
          access: 'reader publisher second',
          publish: 'publisher second',
          unpublish: 'nobody',
        },
      },
      log: { type: 'stdout', format: 'pretty', level: 'error' },
      listen: '127.0.0.1:4873',
    };
    writeFileSync(join(conf, 'config.yaml'), JSON.stringify(config), { mode: 0o644 });
    // The bind mount is the only path the isolated registry can read on the host.
    chmodSync(conf, 0o755);
    this.container = execFileSync(
      'docker',
      [
        'run',
        '--pull=never',
        '--rm',
        '-d',
        '--network=none',
        '--mount',
        'type=bind,readonly,source=' + conf + ',target=/verdaccio/conf',
        '--tmpfs',
        '/verdaccio/storage:uid=10001,gid=65533',
        '-e',
        'VERDACCIO_PUBLIC_URL=' + this.url,
        image,
      ],
      { encoding: 'utf8' }
    ).trim();
    for (let i = 0; i < 40; i++) {
      await delay(250);
      const ping = await this.exchange('/-/ping', 'GET', {}, Buffer.alloc(0)).catch(
        () => undefined
      );
      if (ping?.status === 200) {
        await this.registerAccounts();
        const allowed = await this.direct('/@acme%2fpayments-api');
        const denied = await this.direct('/@acme%2fpayments-api', 'denied');
        if (allowed.status === 404 && [401, 403].includes(denied.status)) return;
        throw Error(
          'Invalid registry grants: reader=' + allowed.status + ', denied=' + denied.status
        );
      }
    }
    throw Error('Offline Verdaccio was not ready');
  }

  // Let Verdaccio salt and hash the four disposable passwords in tmpfs.
  // The isolated npm clients receive only the registry-issued bearer tokens.
  private async registerAccounts() {
    for (const name of accounts) {
      const password = randomUUID();
      const reply = await this.exchange(
        '/-/user/org.couchdb.user:' + name,
        'PUT',
        { 'content-type': 'application/json' },
        Buffer.from(JSON.stringify({ name, password }))
      );
      const { token } = JSON.parse(reply.body.toString());
      if (reply.status !== 201 || typeof token !== 'string' || !token)
        throw Error('Verdaccio could not provision ' + name + ' (HTTP ' + reply.status + ')');
      this.auth.set(name, 'Bearer ' + token);
      this.secrets.push(password, token);
    }
  }

  env(actor: Actor, tools?: string[]) {
    const env = isolated(this.root, tools);
    env.npm_config_registry = this.url;
    env.HTTPS_PROXY = env.HTTP_PROXY = env.npm_config_https_proxy = env.npm_config_proxy = this.url;
    env.npm_config_noproxy = env.NO_PROXY;
    writeFileSync(
      env.npm_config_userconfig!,
      'registry=' +
        this.url +
        '\n@acme:registry=' +
        this.url +
        '\n' +
        this.url.slice(5) +
        ':_authToken=' +
        this.auth.get(actor)!.slice('Bearer '.length) +
        '\n',
      { mode: 0o600 }
    );
    return env;
  }

  // The container has only lo. Stream HTTP over docker exec directly to its own loopback.
  // For independent reads, bypass the interruptible publisher route entirely.
  private async exchange(
    path: string,
    method: string,
    headers: Record<string, string>,
    body: Buffer
  ) {
    const proc = spawn('docker', ['exec', '-i', this.container!, 'nc', '127.0.0.1', '4873']);
    const socket = Duplex.from({ readable: proc.stdout, writable: proc.stdin });
    const response = await new Promise<IncomingMessage>((resolve, reject) => {
      proc.once('error', reject);
      const upstream = request(
        {
          path,
          method,
          headers: {
            ...headers,
            host: new URL(this.url).host,
            connection: 'close',
            'content-length': String(body.length),
          },
          createConnection: () => socket as Socket,
        },
        resolve
      );
      upstream.on('error', reject);
      upstream.end(body);
    });
    return {
      status: response.statusCode!,
      type: response.headers['content-type'],
      body: await buffer(response),
    };
  }

  direct(path: string, actor: Actor = 'reader') {
    return this.exchange(path, 'GET', { authorization: this.auth.get(actor)! }, Buffer.alloc(0));
  }

  private async proxy(req: IncomingMessage, res: ServerResponse) {
    const path = req.url!;
    if (!path.startsWith('/') || req.headers.host !== new URL(this.url).host)
      throw Error('Unexpected registry destination');
    const body = await buffer(req);
    const actor = accounts.find((name) => this.auth.get(name) === req.headers.authorization);
    if (req.headers.authorization && !actor) throw Error('Unexpected credential at registry');
    const hit: Hit = {
      method: req.method!,
      actor,
      path: decodeURIComponent(path),
      forwarded: false,
    };
    if (hit.method === 'PUT' && body.length) {
      const value = JSON.parse(body.toString());
      if (value._attachments) {
        hit.upload = Buffer.from(
          (Object.values(value._attachments)[0] as { data: string }).data,
          'base64'
        );
        hit.version = Object.keys(value.versions)[0];
        hit.channel = Object.keys(value['dist-tags'])[0];
      } else if (typeof value === 'string') hit.version = value;
    }
    res.once('finish', () => {
      hit.replyFinished = true;
    });
    res.once('close', () => {
      if (!res.writableFinished) hit.disconnected = true;
    });
    this.requests.push(hit);
    this.observer?.(hit);
    if ((await this.before?.(hit)) === 'drop') {
      res.destroy();
      return;
    }
    const headers: Record<string, string> = {};
    for (const key of ['authorization', 'accept', 'content-type', 'user-agent']) {
      const value = req.headers[key];
      if (typeof value === 'string') headers[key] = value;
    }
    hit.forwarded = true;
    const reply = await this.exchange(path, hit.method, headers, body);
    hit.status = reply.status;
    if (hit.path.endsWith('.tgz') && accepted(hit))
      hit.digest = createHash('sha512').update(reply.body).digest('base64');
    if (writes([hit]).length && hit.path.includes('payments-api')) {
      const meta = await this.direct('/@acme%2fpayments-api');
      if (![200, 404].includes(meta.status)) throw Error('Missing independent channel observation');
      hit.latest = JSON.parse(meta.body.toString())['dist-tags']?.latest;
      this.latest.push(hit.latest);
    }
    hit.completed = this.requests.length;
    const intercepted = await this.after?.(hit, reply.body);
    if (intercepted === 'drop') {
      res.destroy();
      return;
    }
    res.writeHead(reply.status, { 'content-type': reply.type ?? 'application/json' });
    res.end(intercepted ?? reply.body);
  }

  async close() {
    this.server.closeAllConnections();
    this.server.close();
    if (this.container) execFileSync('docker', ['rm', '-f', this.container]);
    if (this.error) throw this.error;
    if (this.external.length) throw Error('Unexpected request to an external host');
  }
}
