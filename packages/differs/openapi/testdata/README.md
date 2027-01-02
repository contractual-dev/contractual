# OpenAPI differ parity fixtures

`differ.json` and `optional-property-compatibility.json` are the Go table
cases for the two existing TypeScript unit suites under
`packages/differs.openapi/src/`. They contain all 91 named test scenarios
and all 168 library calls made by those tests, in execution order within
each scenario. They preserve the ordered JSON arguments and the complete
JSON results, including raw property-addition context and classification
metadata. Assembly cases consume the immediately preceding walker result,
as in the original tests.

The expected outputs were captured with the pinned TypeScript implementation
at baseline 9690dd2 while executing both original unit suites' assertions
in a temporary test directory. Both suites passed. The Go tests read these
fixtures without running Node or modifying the legacy tests.

`fixture-diffs.json` contains exact direct `diffOpenApi` results for all
16 distinct old/new fixture comparisons exercised by the existing OpenAPI
E2E differ tests (files 10–14). Go reads the original YAML fixture files
from `tests/fixtures/openapi` at test time. Two historical file names
reflect the original classifier's mistakes. The Petstore 3.1 response
cases now expect a major bump when `Pet.id` widens to allow strings and
a minor bump when `Pet.tag` stops returning null. The input files and
change categories are unchanged. See R11O-02 and R11O-03 and the
[request and response rules](../../../../acceptance/features/openapi-compatibility.feature).

`structural.json` covers additional structural behavior in the TypeScript
oracle, including metadata omission versus null, operation and status order,
media type matching, duplicate parameter indexing and boolean schemas.

`patterns.json` adds invalid-pattern, lookahead, backreference and Unicode
escape cases to exercise the property-addition pattern matching boundary.

`external-diffs.json` adds direct file comparison cases against the same
TypeScript oracle. It exercises a circular external schema, independent
schemas with colliding component names, reference siblings and an unresolved
external reference. Files are created in separate temporary directories for
each version to test relative resolution.

## Media type compatibility

The [Orders scenarios](../../../../acceptance/features/orders-media.feature)
exercise the same policy through the CLI and PR review. The expected paths
above now include the escaped media type, and the Petstore fixture checks
every use of Order across JSON, XML and form data.

- Match exact keys in each request body and each response status. Key order
  has no effect. Dropping a format breaks clients that send or request it.
  Renaming JSON to XML reports both the loss and the addition.
- A newly offered format is additive. This assumes clients can still
  negotiate each previous format and can ignore a previously absent response
  body. Adding an optional request body is additive. Requiring a body that
  clients could omit, or removing an accepted body, is breaking.
- For a shared format, clients must still be able to send previously valid
  requests and understand all possible responses. For example, making
  `items` optional widens a request safely but breaks a response guarantee.
- A format with no schema still exists. Missing schemas, `{}` and OpenAPI 3.1
  `true` place no restrictions on payloads. Switching between these explicit
  forms and omission is a patch. OpenAPI 3.1 `false` permits no payloads.

The logical pointer identifies the operation in the expanded document.
Source locations use each revision's original file and pointer, following
local references. A removed node has no location on the new side.
