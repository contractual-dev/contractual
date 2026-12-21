# Native OpenAPI bundle

`Bundle(specPath)` returns the ordered raw bundled OpenAPI object used as input
by Contractual's own reference resolver and differ. `BundleWithDiagnostics`
also returns recoverable bundle findings. A missing target remains as an
unresolved reference in the resulting object, matching Redocly's behavior at
this boundary.

The authored tree retains OAS 3.x explicit nulls, empty collections, extensions,
reference siblings, and JS object key order. External references use canonical
source and pointer identity, and copied components use the Redocly collision
name convention (`Thing-2`, `Thing-3`, etc.). No high-level OpenAPI model is
rendered back into the document. Ordinary internal references are retained.

`Open` and `OpenWithOptions` provide a reusable authored `Document` with `Root`
and canonical `Source` for other OpenAPI packages. `Resolve` returns a target's
final source, pointer, value and composition chain; `ResolveDirect` resolves
without following a target's own reference. `Target.Effective` returns the
first composition hop where a sibling-bearing ref must survive. Pass
`Target.Source` to resolve a subsequent reference from that target's source.
`ReferenceError.Kind` distinguishes missing pointers, read/parse failures,
invalid refs and alias cycles. `Parse` and `Read` also support non-OpenAPI root
values for config and external documents.

The resolver loads `redocly.yaml` from the working directory, recognizes the
pinned library's built-in preset names, and supports local and HTTP(S) config
`extends`, including relative nested URLs and URL-fragment pointers. `ConfigLayers` exposes inherited
layers in postorder with source identity, canonical pointer and depth so lint can preserve nested
merge semantics. It caches source requests, skips active cycle edges and
unresolved inherited documents (including HTTP non-success responses and malformed
inherited YAML), and reapplies repeated layers in their authored order. Root
config read/parse errors remain failures.

Only the root config's `resolve.http.headers` and `doNotResolveExamples` affect
resolution, as verified against Redocly 2.72.1. Headers match the requested URL
and may use environment values. `ConfigResolverOptions(layers)` supplies these
settings to `OpenWithOptions`, sharing the loaded config graph with lint. The
HTTP client uses a 30-second default timeout, configurable through
`ConfigLayersWithOptions` and `OpenWithOptions`; configured headers are matched
with the native glob matcher. Redirected config sources use the requested URL as
the base for relative links, matching the pinned resolver. On every redirect
the native client reapplies only headers matching the new destination. This
intentionally avoids the pinned Fetch behavior of forwarding arbitrary custom
headers to an unmatched cross-origin redirect destination. A remote document
cannot access a local `file:` reference.

Contractual is intentionally entirely native. Executable Redocly JavaScript
plugins (including automatically discovered `@theme` plugins and inherited
plugin declarations) and active unsupported preprocessors/decorators fail with
explicit errors. Projects requiring Node-based extensions can use the existing
custom lint/diff command mechanism. Disabled inherited transformations are
accepted after effective config merging. Alias-specific config inheritance is loaded and checked for executable extensions,
while alias rules remain inactive in the normal wrapper. Arbitrary
configuration-object `$ref` is unsupported by this native boundary. No
Node execution or silent plugin fallback is used. Full picomatch expression
coverage for header URL globs and all YAML parser diagnostic variants remain
additional parity coverage.

Known malformed YAML diagnostics use the pinned Redocly reason and source position
where covered, including deficient indentation, duplicate keys and bad mapping
indentation. Underlying parser errors remain available through error wrapping.

## Verification

`go test ./native/packages/openapi/bundle` checks 27 exact ordered JSON hashes
and ordered diagnostic arrays captured from the existing pinned Redocly
OpenAPI Core 2.72.1. The oracle reads all 18 existing OpenAPI fixtures in place,
plus five authored-shape cases and four external/collision/mixed reference
specimens in `testdata`. The supplemental tests exercise canonical reference
lookup, missing pointer vs missing document, YAML Core parsing, inherited config,
explicit plugin rejection, shared malformed YAML diagnostics, HTTP transport with circular refs and headers, and actual controlled HTTP/HTTPS config servers (nested relative refs, redirects, root headers, cache, cycles, timeout, repeated layers and error semantics).

Regenerate the oracle only when intentionally updating the compatibility
baseline, using an isolated checkout of the historical TypeScript implementation
at `9690dd2` with its frozen dependencies installed:

```sh
git worktree add --detach /tmp/contractual-legacy-oracle 9690dd2a5dd8680e692f1999afa134aae40756de
pnpm --dir /tmp/contractual-legacy-oracle install --frozen-lockfile
node native/packages/openapi/bundle/testdata/generate-oracle.mjs /tmp/contractual-legacy-oracle
```

The generator records ordered JSON SHA-256 and raw bundle problems from the
pinned dependency. It does not modify the original fixtures.
