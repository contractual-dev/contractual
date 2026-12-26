# Reading the contract scenarios

Start with the rule you want to review. A scenario describes what a developer or a client can observe. Each row under `Examples` is a separate case.

| Tag | Question the case answers |
| --- | --- |
| `@regression` | What did the earlier suite check? The R IDs preserve the link to the original cases. |
| `@acceptance` | What behavior should a user be able to rely on? A requirement can precede its implementation. |
| `@known-defect` | Which inherited observations disagree with the requirement? This label never skips a test or changes its expected exit status. |
| `@cli`, `@bridge`, `@integration`, `@policy` | Where is the evidence collected? A package check alone cannot verify the CLI exit status. |

For example, the old Petstore cases R11O-02 and R11O-03 classified response types like request types. A client that expects an integer ID can fail when the server begins returning strings. [OpenAPI compatibility](features/openapi-compatibility.feature) specifies all four directions. When correcting a defect, preserve the original IDs, record the earlier result, and change the executable expectations with the fix.

The [version command](features/review-version-history.feature) saves a local snapshot. The [changeset approval workflow](features/review-changesets.feature) has a separate rule. Applying a proposal leaves the last approved version in force until the proposal lands on the authorized branch.

A syntax check confirms that Gherkin parses. Binding generation checks that steps have definitions. Only a run against the implementation can demonstrate a passing example. Record failures, missing prerequisites and the inherited R02-03 skip separately.
