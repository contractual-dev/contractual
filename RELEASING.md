# Releasing Contractual

Contractual's application releases are native Go binaries. Follow the [native release workflow](native/version/RELEASING.md) for version planning, reviewed version PRs, signed tags, approved binary publication, and published-asset verification.

After successful publication and verification, follow the [native distribution promotion](native/version/RELEASING.md#promote-native-distribution) to prepare separate reviewed Homebrew and website updates.

Release preparation, signing and publication require Omer's explicit approval. Review and merge version PRs into `next` under the existing branch ruleset.

## Supported release scope

Built-in engines support OpenAPI 3.0/3.1 and JSON Schema linting and diffing, changesets, independent contract versioning, and GitHub Action integration. AsyncAPI and ODCS can be tracked and versioned with explicitly configured custom lint/diff commands or disabled checks. Fixed contract versioning, AI features, and generation hooks remain outside the released feature set.

## Historical npm releases

Existing npm releases and their Git tags retain their historical contents. Their publication workflows have been retired. The historical npm release-install test inputs in `e2e/` are preserved byte-for-byte; native distribution is verified by building and exercising the release archives on all six supported platform targets.
