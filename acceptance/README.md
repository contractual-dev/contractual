# Reading the contract scenarios

Start with the rule you want to review. A scenario describes what a developer or a client can observe. Each row under `Examples` is a separate case.

| Tag | Question the case answers |
| --- | --- |
| `@regression` | What did the earlier suite check? The R IDs preserve the link to the original cases. |
| `@acceptance` | What behavior should a user be able to rely on? A requirement can precede its implementation. |
| `@corrected` | Which inherited expectations changed with a documented fix? These cases still run in the regression suite. |
| `@cli`, `@bridge`, `@integration`, `@policy` | Where is the evidence collected? A package check alone cannot verify the CLI exit status. |

For example, the old Petstore cases R11O-02 and R11O-03 classified response types like request types. A client that expects an integer ID can fail when the server begins returning strings. [OpenAPI compatibility](features/openapi-compatibility.feature) specifies all four directions. R11O-02 now expects exit 0 (previously 1) and R11O-03 expects exit 1 (previously 0). Both still exercise the original fixtures.

The [version command](features/review-version-history.feature) saves a local snapshot. The [changeset approval workflow](features/review-changesets.feature) has a separate rule. Applying a proposal leaves the last approved version in force until the proposal lands on the authorized branch.

A syntax check confirms that Gherkin parses. Playwright discovery checks scenario names, tags and skips against the features. During execution the [mapper](mapper/README.md) checks each step's keyword, text and position. Only a run against the implementation can demonstrate a passing example. Record failures and missing prerequisites separately. The current JSON Schema linter also runs the previously skipped R02-03 case.

## Checking source locations

For workspace findings, open the reported file at the revision the finding describes.
Resolve its JSON Pointer and check the value or object there. A filename or a
property name in the message alone cannot establish that the link works.

- For lint, follow local references to the file that owns the problem. If a
  required field is missing, point to its existing parent.
- For diff and breaking, check removals against the old document and additions
  against the new one. For Action feedback, verify each side separately, including
  the commit, filename and line. An ambiguous match must not produce a guessed link.
- The document root is `#`. Each slash starts a token. Preserve empty property
  names, and escape `~` as `~0` and `/` as `~1` within a token. For example,
  the schema of a property named `a/b~c` is at `#/properties/a~1b~0c`.

## Running the checks

Start with the [native harness prerequisites](../test-harness/README.md#next-beta-acceptance-tests).
Use `CONTRACTUAL_CHECK_FEATURES=1 node test-harness/run.mjs all` to run Vitest
and all five Playwright projects. Use `go test -tags beta_integration ./internal/...`
for the [domain decision tests](../internal/ACCEPTANCE.md).

| Evidence | Cases | What it establishes |
| --- | ---: | --- |
| Regression | 360 | CLI and bridge behavior traced to 362 inherited case IDs |
| Compatibility | 4 | Request and response type direction |
| Project status | 19 | Offline workspace discovery, setup and contract context |
| Review | 74 | Lint locations, Orders response formats, local changes, proposals, history and CLI reports |
| Registry | 42 | 41 product cases and one independent recorder qualification (`@observer`) |
| [Action W1–W8](https://github.com/contractual-dev/action/tree/next/tests/acceptance) | 55 | GitHub behavior under controlled observations in the Action repository |
| [Review evidence](features/review-evidence.feature) | 8 | Additional Orders checks for detection, demonstration, repair and changeset coverage |
| [Guided feedback](features/action-guided-review.feature) | 8 | GitHub comment behavior exercised in the Action repository |

These are inventory counts, independent of pass rates.

## Evidence for a response change

For a removed top-level response requirement, inspect the optional
`findings[].evidence` on `contract diff`, `contract breaking` or `action check`.
The CLI uses the resolved operation, status and media type for each comparison.
The level `detected` describes a required-list change. The level `demonstrated`
also supplies a synthetic `example`. The proposed schema accepted that object
and the previous schema rejected it solely for the missing field. The compatibility
decision is computed separately. Neither level demonstrates a runtime failure.

The initial generator covers bounded, flat JSON object responses in OpenAPI
3.1, including resolved references and vendor JSON. It uses fixed values.
Unsupported shapes, unknown dialects, complex constraints and failed validation
withhold the example. A missing example never establishes compatibility.

Hosted GitHub events,
permissions and package access require a separate run in a repository with
approved contracts. The registry tests measure the observed provider only.
The stable publication cases use the [Verdaccio guard](../adapters/verdaccio/README.md).
N5 also tests stock Verdaccio, where the CLI must refuse unsafe promotion.
The guard lives in the registry process. The independent recorder still
captures every intermediate default, including delayed writes.
