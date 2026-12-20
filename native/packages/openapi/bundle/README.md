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
pinned library's built-in preset names, inherits local/absolute config files,
and applies configured HTTP header matching and environment lookups. Ordinary
lint settings have no effect on bundling. Remote HTTP references are resolved
through the HTTP client, with source caching. A remote document cannot access a
local `file:` reference. The native bundler explicitly rejects configured JS
plugins and active preprocessors/decorators; compatible execution of arbitrary
Redocly plugins and the remaining decorator rules is a separate product scope.

## Verification

`go test ./native/packages/openapi/bundle` checks 27 exact ordered JSON hashes
and ordered diagnostic arrays captured from the existing pinned Redocly
OpenAPI Core 2.72.1. The oracle reads all 18 existing OpenAPI fixtures in place,
plus five authored-shape cases and four external/collision/mixed reference
specimens in `testdata`. The supplemental tests exercise canonical reference
lookup, missing pointer vs missing document, YAML Core parsing, inherited config,
explicit plugin rejection, and HTTP transport with circular refs and headers.

Regenerate the oracle only when intentionally updating the compatibility
baseline, after installing the existing locked TS workspace dependencies:

```sh
node native/packages/openapi/bundle/testdata/generate-oracle.mjs
```

The generator records ordered JSON SHA-256 and raw bundle problems from the
pinned dependency. It does not modify the original fixtures.
