<p align="center"><img width="72" src="logo.png" alt="" /></p>

# Contractual

**Catch breaking changes in OpenAPI and JSON Schema before merge. Version and release each contract independently.**

Contractual is an open-source schema lifecycle manager. Its CLI and GitHub Action compare schemas with reviewed snapshots, suggest version bumps and generate changelogs.

[Getting started](#getting-started) · [GitHub Actions](#github-actions) · [Documentation](https://contractual.dev/) · [How we build Contractual](DEVELOPMENT.md) · [Roadmap](ROADMAP.md)

## Your tests pass. What about the client that already shipped?

A coding agent updates the Orders handler, its tests and the OpenAPI document together. All tests pass. In the `201` response to `POST /orders`, one field becomes optional.

```diff
- required: [id, items]
+ required: [id]
```

The schema still passes lint. It now allows `{"id":"o-123"}`. The deployed Checkout client throws when it reads `order.items.length`.

```console
$ contractual diff
orders: 1 change(s) (1 breaking) — suggested bump: major
```

[Try the Checkout client](https://contractual.dev/#verification) · [Run the full Orders example](https://contractual.dev/getting-started/quickstart/)

## Getting started

The native CLI is a standalone executable. Check the [installation page](https://contractual.dev/getting-started/installation/) for the promoted release and platform availability. Once a native release is promoted, install it using Homebrew on macOS:

```sh
brew install contractual-dev/tap/contractual
```

On Linux, use the shell installer:

```sh
curl -fsSL https://contractual.dev/install.sh | sh
```

[Direct downloads and verification](version/README.md) cover macOS, Linux and Windows, including version pinning and upgrading. The same CLI commands work on every platform. No language runtime or package manager is required to run the binary.

```sh
contractual --version
contractual --help
```

<details>
<summary>Starting from scratch? Create the Orders example in a new directory.</summary>

Save this as `orders.openapi.yaml` in an empty directory.

```yaml
openapi: 3.1.0
info:
  title: Orders
  version: 1.0.0
  license: {name: Apache License 2.0, identifier: Apache-2.0}
servers:
  - url: https://orders.example.org
security: []
paths:
  /orders:
    post:
      operationId: createOrder
      summary: Place an order
      responses:
        '201':
          description: Order created
          content:
            application/json:
              schema:
                type: object
                required: [id, items]
                properties:
                  id: {type: string}
                  items: {type: array, items: {type: string}}
        '400':
          description: Invalid order
```

</details>

Run these commands in a directory containing your OpenAPI or JSON Schema files. Record the accepted version **before** editing. Replace `1.0.0` with your starting version.

```sh
contractual init --yes --initial-version 1.0.0
contractual contract list
contractual lint
```

Review the detected contracts. Commit `contractual.yaml` and `.contractual/` alongside the schemas. Each contract has its own snapshot and version, so an API and an event in the same monorepo can ship independently.

Edit the schema. For Orders, replace `required: [id, items]` with `required: [id]`. Keep the `items` property.

```sh
contractual lint
contractual diff
contractual breaking
```

For this edit, `contractual breaking` exits with code `1`. Restore the requirement to stay compatible. For an intentional change, create a changeset, add migration notes to the generated Markdown file and preview the release.

```sh
contractual changeset
contractual version --dry-run
```

For Orders, the proposed version is `2.0.0`. The dry run leaves the snapshot and version unchanged.

[Check an event payload with JSON Schema](https://contractual.dev/recipes/json-schema-events/) · [Manage multiple contracts](https://contractual.dev/recipes/monorepo/)

## GitHub Actions

The [check and release workflows](https://contractual.dev/github-action/setup/) separate the schema change from the release decision. These screenshots show an earlier version of the Action in the public Petstore repository.

### 1. Review the schema change

[Petstore PR #2](https://github.com/contractual-dev/example-openapi/pull/2#issuecomment-4146911118) removed `GET /pets/{petId}`. The document passed lint. The Action flagged the removed path and suggested a major release.

<p align="center">
  <a href="https://github.com/contractual-dev/example-openapi/pull/2#issuecomment-4146911118"><img src="docs/images/petstore-check.jpg" width="680" alt="Petstore passes lint. The PR report flags the removed /pets/{petId} path as breaking and recommends a major version bump." /></a>
</p>

A changeset records the release decision and migration notes. The Action can create a missing changeset on a writable branch in the same repository. A changeset alone won't turn a failed compatibility check green.

### 2. Review the release

After the change merged, Contractual opened [Version Contracts PR #3](https://github.com/contractual-dev/example-openapi/pull/3). It proposed `1.1.0 → 2.0.0` and updated the snapshot and changelog.

<p align="center">
  <a href="https://github.com/contractual-dev/example-openapi/pull/3"><img src="docs/images/petstore-version.jpg" width="680" alt="Version Contracts proposes a major bump from Petstore 1.1.0 to 2.0.0 for the removed path." /></a>
</p>

With releases enabled, merging the version PR creates a Git tag and a GitHub Release. [Download `petstore.yaml` from the 2.0.0 release](https://github.com/contractual-dev/example-openapi/releases/tag/petstore%402.0.0).

## Verification in the agentic era

**A versioned contract records what clients could rely on before an agent started editing.** Give the agent that schema and ask for a response the proposed version allows and the previous version rejects.

```sh
# Give the reviewer a machine-readable diff
contractual diff --format json

# Check compatibility independently in CI
contractual breaking
```

Keep the accepted snapshot unchanged until version review. The check needs no language model. It tells you that Orders may omit `items`. To verify that Checkout fails, run its parser against `{"id":"o-123"}`.

[Review a change made by a coding agent](https://contractual.dev/concepts/coding-agents/)

## Roadmap

We want teams to manage contracts as dependencies. If Checkout uses Orders `1.4.2`, a developer, an agent and CI should all be able to retrieve that exact schema and check a proposed upgrade.

- **Available today** — compare local snapshots and attach schemas to GitHub Releases.
- **Native delivery** — prebuilt cross-platform binaries, with Homebrew and a shell installer available after release promotion.
- **Planned** — GitHub Packages, version resolution, contract retrieval for agents and a GitHub App that reports potential impact on declared consumers.
- **Exploring** — manifests and lockfiles, automated upgrade PRs, additional registry adapters, MCP and agent skills.

[Read the full roadmap](ROADMAP.md)

## Help and contributing

For help, [open an issue](https://github.com/contractual-dev/contractual/issues). If a change looks misclassified, include two small anonymized schemas and the result you expected.

[Meet the contributors](https://github.com/contractual-dev/contractual/graphs/contributors) · [Contributing guide](CONTRIBUTING.md)

## License

Contractual is released under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for attribution and third-party license notices.
