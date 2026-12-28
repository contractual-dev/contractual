import { expect, test } from 'vitest';
import { deniedProbe, unexpectedCalls } from './trace.js';

const split = `[pid  9439] gettid()                    = 9439
[pid  9445] gettid()                    = 9445
[pid  9439] socket(AF_INET, SOCK_DGRAM|SOCK_CLOEXEC|SOCK_NONBLOCK, IPPROTO_IP <unfinished ...>
[pid  9452] gettid()                    = 9452
[pid  9439] <... socket resumed>)       = -1 ENETUNREACH (Network is unreachable) (INJECTED)`;
const denied = 'socket(AF_INET, SOCK_DGRAM, IPPROTO_IP) = -1 ENETUNREACH (Network is unreachable) (INJECTED)';

test('the probe accepts an injected IPv4 socket denial on one line', () => {
  expect(deniedProbe(denied)).toBe(true);
});

test('the probe recognizes a socket interrupted by thread startup', () => {
  expect(deniedProbe(split)).toBe(true);
});

test('the probe cannot join calls across threads or across intervening calls on one thread', () => {
  expect(deniedProbe(split.replace('9439] <...', '1234] <...'))).toBe(false);
  expect(deniedProbe(split.replace('9452] gettid', '9439] gettid'))).toBe(false);
  expect(deniedProbe(split.split('\n').slice(0, -1).join('\n'))).toBe(false);
});

test('the probe requires injection, the right error and a socket, even when split', () => {
  for (const line of [denied, split]) {
    expect(deniedProbe(line.replace('(INJECTED)', ''))).toBe(false);
    expect(deniedProbe(line.replace('ENETUNREACH', 'EINVAL'))).toBe(false);
    expect(deniedProbe(line.replace('socket(', 'getsockname('))).toBe(false);
  }
});

test('the offline CLI rejects denied calls, partial traces and unknown lines', () => {
  const invalid = ['16560 ???( <detached ...>', '125 connect(1, ...)', denied, 'unknown'];
  expect(unexpectedCalls(['125 execve("git", ...) = 0', '125 gettid() = 125', ...invalid])).toEqual(
    invalid
  );
  expect(unexpectedCalls(['123 <... socket resumed>) = 0'])).toHaveLength(1);
});
