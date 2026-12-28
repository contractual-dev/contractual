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
media type preference, duplicate parameter indexing and boolean schemas.

`patterns.json` adds invalid-pattern, lookahead, backreference and Unicode
escape cases to exercise the property-addition pattern matching boundary.

`external-diffs.json` adds direct file comparison cases against the same
TypeScript oracle. It exercises a circular external schema, independent
schemas with colliding component names, reference siblings and an unresolved
external reference. Files are created in separate temporary directories for
each version to test relative resolution.
