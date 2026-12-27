# Inspect npm contracts without installing them

This candidate reads npm package metadata and downloads a selected archive into memory. The caller needs package read access. No producer checkout, GitHub inventory token, npm executable or Contractual project is required.

Set `npm_config_registry` to an HTTPS registry or configure `registry` or a scoped registry in the user npmrc. For example, a user npmrc for GitHub Packages can contain

```ini
@acme:registry=https://npm.pkg.github.com/
//npm.pkg.github.com/:_authToken=${NODE_AUTH_TOKEN}
```

The reader accepts a literal token or the `NODE_AUTH_TOKEN` and `NPM_TOKEN` placeholders for the exact registry host and path. An absolute `npm_config_userconfig` overrides the user npmrc path. A repository npmrc is ignored. The archive must belong to the configured registry. Only IP loopback test registries may use HTTP. GitHub Packages may return one signed HTTPS redirect from its exact package download route to `pkg-npm.githubusercontent.com`. Contractual requests that URL without registry credentials and rejects further redirects. It verifies the archive against the registry SHA-512 before reading the packaged manifest. If GitHub omits the custom marker in registry metadata, the reader uses the packaged marker after checking both package identities. A conflicting marker fails verification.

```sh
contractual registry inspect '@acme/payments-api@2.4.0' --format json
contractual registry inspect '@acme/payments-api@^2.4.0'
contractual registry inspect '@acme/payments-api@>=3.0.0-beta.1 <3.0.0'
contractual registry inspect @acme/payments-api --locked
contractual registry diff @acme/payments-api --from 2.4.0 --to 3.0.0 --format json
```

An exact selector reads that version only. Ranges select the highest matching SemVer. Use full versions with `^`, `~`, `=`, `<`, `>`, `<=` or `>=`, whitespace between comparisons, `||` between alternatives or `*` for stable versions. Prereleases need an explicit prerelease on the same major, minor and patch within that alternative. Mutable tags, partial versions and aliases are unsupported.

With `--locked`, the working directory must have a matching direct dependency in package.json and package-lock.json v2 or v3. The registry's exact version, archive URL and SHA-512 must match the native lock. Use npm for installs, links and updates. Neither inspection mode writes files.

Verification covers archive integrity, package identity, data files, the reference closure and reviewed payload digest. Git provenance stays declared and unverified. Successful comparisons apply Contractual's structural differ to both resolved documents in the supplied order. Incomplete analysis gives no compatibility verdict. Recursive or ambiguous references currently stop comparison.

## Discover visible packages

`contractual registry list --format json` checks a bounded page of up to 20 search results when the user npmrc explicitly sets the active default `registry`. The CLI checks each scoped candidate against its archive. Search can filter private packages and omit older versions. A successful result has `coverage: partial` and `complete: false`. A search that returns no visible candidates requires an access check. An unsupported search endpoint, scope-only configuration or GitHub Packages route produces `coverage: unsupported`. Use `registry inspect` with a known name and selector in those cases.

## Reconcile an approved release

```sh
contractual release list
contractual release inspect <release-id>
contractual release plan <release-id> --format json
contractual release publish <release-id> --format json
```

Fetch the release branch and tags from the trusted origin first. The CLI reads approvals from first-parent history and rebuilds packages from committed blobs. The ID is optional for plan and publish. Omitting it selects all recorded approvals, including missed versions. A required Git tag must already point to the approval. Use the GitHub Action for publishing to GitHub Packages or creating GitHub Releases.

The local publisher requires native npm and a token for the reviewed registry. An absent package at an unfamiliar registry may be a hidden permission denial. First publication through this CLI is limited to an authenticated IP loopback registry with an identity endpoint. A first beta is blocked. A beta can use the beta channel once a stable default exists.

On retry, use the same approval and registry. The CLI checks each package independently. It verifies existing archives, attempts missing uploads and checks registry state again after each attempt. A lost response can leave a package unresolved until a new run verifies its contents. Conflicting content or producer identity stops that package from completing. Avoid generating a replacement version solely to retry.

The local lock coordinates Contractual writers for an exact version on the same host and account. It cannot serialize separate runners, other clients or different versions. Stable promotion, including the first stable version, requires a registry that enforces monotonic `latest` updates at write time. The CLI checks the provider capability for the approved registry and package and declines promotion on plain Verdaccio. See [the Verdaccio guard](../../adapters/verdaccio/README.md) for the supported configuration and limits. GitHub Packages uses its separate version-specific Action protocol.

Set `CONTRACTUAL_ARCHIVE_DIR` to an absolute path to keep verified archives. In a fresh checkout of the producer, run `contractual release verify <archive.tgz> --format json` to compare its files against the approval without npm or registry access. Compare the reported SHA-256 with an independently retained receipt when exact compressed bytes matter. Workspace previews from `contractual package export <contract> --output <new-directory>` carry no approval.

Run `go test ./internal/registry ./internal/artifacts ./internal/adapters/npm... ./packages/cli` for classification, references, archive safety and a loopback registry with independently generated packages. The private Verdaccio and hosted acceptance journeys remain separate.
