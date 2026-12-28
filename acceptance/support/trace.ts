// Only the positive control starts a socket. The CLI may never attempt one.
export function deniedProbe(trace: string) {
  // With -f a thread starting up can split socket() across two lines. Pair
  // the return with its own thread's pending call, never another thread's.
  const pending = new Set<string>();
  for (const line of trace.split('\n')) {
    const [, pid, call] = /^(?:\[pid\s+(\d+)\]\s+)?(.*)$/.exec(line)!;
    const resumed = pid && pending.delete(pid) && call.startsWith('<... socket resumed>');
    const socket = call.startsWith('socket(AF_INET,');
    if (pid && socket && call.endsWith('<unfinished ...>')) pending.add(pid);
    if ((socket || resumed) && /\)\s+= -1 ENETUNREACH .*\(INJECTED\)$/.test(call)) return true;
  }
  return false;
}

export function unexpectedCalls(trace: string[]) {
  return trace.filter(
    (line) => !/^\s*\d*\s*(?:(?:execve|gettid)\(|<\.\.\. (?:execve|gettid) resumed>)/.test(line)
  );
}
