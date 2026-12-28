# Protect the npm default on a dedicated Verdaccio registry

Use this optional middleware when stable contract versions can be published
concurrently. It prevents a delayed publisher from moving `latest` back to
an older stable version. An npm client reading a tag immediately before an
upload cannot stop an already queued request from arriving later.

## Supported deployment

The integration targets **Verdaccio 6.10.3 with the built-in local filesystem
store, a single server, no uplinks or metadata filters and one protected scope**. It depends on
the private `LocalStorage._updatePackage` hook of this exact version. Pin the
server version and requalify the delayed-write test before upgrades. Disable
unpublish, disallow direct storage edits and route every writer to the same
protected server. A privileged operator can bypass any registry policy by
removing it. Keep the guard active for every in-flight request.

Copy the entire `verdaccio-contractual/` directory beside your configuration
under `plugins/`. The plugin has no additional dependencies. Keep it
read-only. Merge the following with your existing authentication and storage
settings after replacing the scope, account names and registry address.

```yaml
plugins: ./plugins
uplinks: {}
middlewares:
  contractual:
    scope: '@acme'
    endpoint: https://registry.example.org/
packages:
  '@acme/*':
    access: reader publisher
    publish: publisher
    unpublish: nobody
```

Use the exact canonical HTTPS registry URL from the producer configuration
and npm user configuration, including its final slash. The CLI accepts
HTTP only for IP loopback fixtures. Existing packages must have an explicit
stable default and contain that version. Fix any pre-existing drift before
enabling writers. The plugin protects every package under the configured
scope, including uploads made with plain npm.

## What is guaranteed

During planning and again before submitting a stable promotion, the CLI
requests `GET /-/contractual/v1/latest/@acme%2fpayments-api` with the
configured identity. The response must match these three lines exactly,
including a final newline.

```text
contractual-monotonic-latest/v1
https://registry.example.org/
@acme/payments-api
```

This checks the provider's declared policy for this route and package.
Publication still needs the ordinary npm write grant. A missing, malformed,
redirected or mismatched response blocks promotion. There is no workspace
override. Read-only consumer commands, already verified versions, uploads
tagged solely by version and beta uploads on an existing stable package do
not promote the default. GitHub Packages has its own version-specific Action
protocol and does not require this plugin.

At write time the guard compares the stored default with the requested one
under Verdaccio's package lock. It rejects deletion, a decrease, a missing
target or a prerelease default. The first stable version establishes the
default in the same write as the version, preventing an implicit default.
An older immutable version can still be stored. Verdaccio writes versions
and tags separately, so a tag conflict may follow a successful archive
upload. Contractual checks the exact published version and its contents on
readback. For stable delivery it also requires a published stable default at
least as new as the requested version. A stale or missing default keeps the
delivery incomplete on retry without uploading the same version a second time.
The version-specific GitHub Packages workflow has a separate readback policy.

The guarantee applies to stable SemVer triples in the protected scope.
It does not coordinate multiple servers, shared stores, migrations, or
the ordering of beta tags. A first beta remains blocked.

## Verify

Run `pnpm test:e2e --project=registry --grep @N5` with the pinned image and
[the native harness prerequisites](../../test-harness/README.md). The delayed
case uses the real plugin in the registry container, an independent HTTP
recorder and two clean consumer installs. The stock Verdaccio control proves
that Contractual declines unsupported promotion without an upload.
