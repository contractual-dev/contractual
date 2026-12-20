# Native OpenAPI governance linter

`Lint(specPath, options)` implements the shared Contractual linter signature for OpenAPI 3.0 and 3.1. It reads authored ordered objects and resolves references through `native/packages/openapi/bundle`. It retains Redocly's typed-node traversal, authored order for map members, and root-leave rule phases. Diagnostics are split into error and warning arrays at the entry point.

The compatibility baseline is `@redocly/openapi-core@2.72.1`, as used by the TypeScript governance integration. The native implementation does not require Node.

## Configuration

- The default preset is `recommended`. `minimal`, `recommended-strict`, `spec` and `all` use the corresponding pinned preset settings.
- Configuration discovery looks for `redocly.yaml` in the current working directory. Local and HTTP(S) extends, string and object rule settings, version-specific overrides, rule messages, and supported rule options are applied. The root config's resolver options apply to remote config and specification references.
- The legacy wrapper includes diagnostics marked in `.redocly.lint-ignore.yaml`, and does not select API aliases. The native implementation preserves those results.
- The linter implements all 41 rules enabled by default across the two drafts and all 23 configurable rules from the pinned presets. The native executable supports declarative configuration and rejects JavaScript plugin declarations (including default project plugins), named plugin presets, and effective executable preprocessors and decorators. Alias-specific extends are resolved to detect unsupported executable plugins, while their rule settings remain unselected. Configuration-object `$ref` extensions are unsupported and fail explicitly. To invoke an external linter with custom JavaScript plugins, configure a custom command in `contractual.yaml` using `contracts[].lint` and the `{spec}` placeholder. Contractual remains independent of a Node runtime.
- Swagger 2.0 and OpenAPI 3.2 rules are outside this implementation.

## Verification

Run `go test ./native/packages/governance/linters/openapi`. Embedded snapshots were recorded directly from the pinned TypeScript Redocly API, before partitioning issues by severity (with `warn` normalized to Contractual's `warning`).

- `testdata/fixture-diagnostics.json` contains all 162 ordered diagnostics across the 18 unchanged repository fixtures.
- `testdata/rule-cases.json` contains 227 individual positive, negative and edge specimens across 62 rule IDs, including common rules exercised with both drafts. Another 22 optional-rule specimens cover component naming, external references, title strategy, per-category severity, and path segment inflection across both drafts.
- The 64 example and structural edge specimens cover contextual read-only and write-only validation, explicit additional properties, reference handling, and malformed structure. Four combined recommended and all-preset documents match 198 ordered findings.
- Configuration tests also cover nested precedence, remote inheritance and resolver headers, version-specific severity, default discovery, ignore and alias behavior, unsupported extensions, missing and circular refs, external parse failures, and example-ref resolution options.

The example validator uses the draft-aware JSON Schema v6 engine and translates common validation errors into the legacy AJV message format. The structural validator uses the embedded typed-node metadata. These specimens establish compatibility for the tested surface. The entire AJV error-ordering and message space, complex composition/ref traversal, arbitrary malformed YAML syntax, plugin-defined types and executable extensions are additional compatibility boundaries.

The upstream Redocly and pluralize MIT notices appear in `native/NOTICE`.
