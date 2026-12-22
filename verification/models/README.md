# M4 pilot · Can a delayed publisher roll back latest?

[Issue #108](https://github.com/contractual-dev/contractual/issues/108) checks the stable-channel part of S4. [M4Stale.tla](M4Stale.tla) models one package with two approved, verified versions. Worker 1 targets the older version and worker 2 the newer. Both can read, submit and wait for the registry to commit. Initially `latest = 0` means no selection.

## Counterexample

1. Worker 1 reads 0 and submits a request to select 1. Its request stalls.
2. Worker 2 reads 0, submits and commits 2.
3. Worker 1's queued request commits 1. Consumers see **0 → 2 → 1**.

A client reread before submission still leaves the request in flight. The conditional experiment assumes the provider atomically checks the observed value at commit. If the value changed, the provider rejects the write. The worker reads again and skips a newer selection or retries its own newer version.

## Bounded results

TLC found the rollback before the conditional rule was introduced. The paired runs below use identical bounds and differ only in `Conditional`.

| Configuration | Outcome | Generated / distinct / queued | Elapsed | Peak RSS |
| --- | --- | --- | --- | --- |
| [unsafe.cfg](unsafe.cfg) | Exit 12, stopped at the S4Stable violation | 35 / 21 / 2 | 0.37 s | 129,941,504 bytes |
| [conditional.cfg](conditional.cfg) | Exit 0, exhaustive within bounds | 29 / 19 / 0 | 0.30 s | 129,335,296 bytes |

Both requests can be queued together. Either worker can win. With conditional writes, the older loser skips and the newer loser retries successfully. TLC checked completion at version 2 under weak fairness of `Next`. Elapsed time and peak process RSS come from macOS `/usr/bin/time -l` on ARM64.

**Provider support remains unverified.** The N5 replay against the real CLI and registry is pending. Prereleases, uploads, lost replies, crashes, unavailable reads and outside writers are out of scope.

## Reproduce

From the repository root in Bash or Zsh, set `JAVA_HOME` to JetBrains Runtime 21.0.9+10-1163.94-jcef and `TLA_JAR` to the absolute path of [tla2tools.jar v1.8.0](https://github.com/tlaplus/tlaplus/releases/tag/v1.8.0) (TLC 2026.12.16.022133, revision `7c00e6c`).

```sh
echo "b6cd3c359d6b9f5ee8af6699fb8e0e87606cbbff644954fbe79fd8f4b68da6f7  $TLA_JAR" | shasum -a 256 -c - || exit 1
work=$(mktemp -d) || exit 1
cp verification/models/{M4Stale.tla,unsafe.cfg,conditional.cfg} "$work/" || exit 1
cd "$work" || exit 1
"$JAVA_HOME/bin/java" -version
for mode in unsafe conditional
do
  result=0
  "$JAVA_HOME/bin/java" -Xmx256m -XX:+UseParallelGC -cp "$TLA_JAR" tlc2.TLC \
    -workers 1 -fp 0 -seed 108 -coverage 1 -noGenerateSpecTE \
    -dump dot "$mode.dot" -dumpTrace json "$mode.json" \
    -config "$mode.cfg" M4Stale > "$mode.log" 2>&1 || result=$?
  echo "$mode exited $result"
  grep -E 'S4Stable is violated|Model checking completed|states generated' "$mode.log"
done
echo "Evidence in $work"
```

Check the two outcomes against the table. The temporary directory holds both logs, state graphs and the counterexample in `unsafe.json`.
