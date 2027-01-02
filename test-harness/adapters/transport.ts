import { spawnSync } from 'node:child_process';
import { isAbsolute } from 'node:path';

const protocol = 1;

/** An error returned by a real native package call. Transport failures use Error. */
export class NativeEngineError extends Error {
  constructor(
    public readonly kind: string,
    message: string
  ) {
    super(message);
    this.name = kind;
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function callNative<T>(method: string, params: object = {}): T {
  const executable = process.env.CONTRACTUAL_NATIVE_TEST_BRIDGE;
  if (!executable || !isAbsolute(executable)) {
    throw new Error(
      'CONTRACTUAL_NATIVE_TEST_BRIDGE must identify the built native bridge by absolute path'
    );
  }

  // Named parameters preserve omitted optional values. Sets represent the two API rule filters.
  const input = JSON.stringify({ protocol, method, params }, (_key, value: unknown) =>
    value instanceof Set ? Array.from(value) : value
  );
  const child = spawnSync(executable, [], {
    input,
    encoding: 'utf8',
    timeout: 30_000,
    maxBuffer: 16 * 1024 * 1024,
    cwd: process.cwd(),
    env: process.env,
  });
  if (child.error || child.status !== 0 || child.signal) {
    throw new Error(
      `Native bridge ${method} failed (status=${child.status}, signal=${child.signal}): ${child.error?.message ?? child.stderr}`
    );
  }
  if (child.stderr) {
    throw new Error(`Native bridge ${method} wrote unexpected stderr: ${child.stderr}`);
  }

  let response: unknown;
  try {
    response = JSON.parse(child.stdout);
  } catch (error) {
    throw new Error(`Native bridge ${method} returned invalid JSON`, { cause: error });
  }
  if (
    !isRecord(response) ||
    response.protocol !== protocol ||
    typeof response.ok !== 'boolean' ||
    !Array.isArray(response.warnings) ||
    !response.warnings.every((warning) => typeof warning === 'string')
  ) {
    throw new Error(`Native bridge ${method} returned an invalid response envelope`);
  }
  for (const warning of response.warnings) {
    console.warn(warning);
  }
  if (!response.ok) {
    if (
      !isRecord(response.error) ||
      typeof response.error.kind !== 'string' ||
      typeof response.error.message !== 'string'
    ) {
      throw new Error(`Native bridge ${method} returned an invalid error envelope`);
    }
    throw new NativeEngineError(response.error.kind, response.error.message);
  }
  if (!Object.hasOwn(response, 'value') || Object.hasOwn(response, 'error')) {
    throw new Error(`Native bridge ${method} returned an incomplete success envelope`);
  }
  return response.value as T;
}
