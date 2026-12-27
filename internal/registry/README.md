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

Generic npm has no complete inventory here. `contractual registry list` reports unsupported coverage against an explicitly configured default registry. The in-memory inventory tests cover supplied pages only.

Run `go test ./internal/registry ./internal/artifacts ./internal/adapters/npm... ./packages/cli` for classification, references, archive safety and a loopback registry with independently generated packages. The private Verdaccio and hosted acceptance journeys remain separate.
