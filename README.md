<p align="center"><img width="72" src="logo.png" alt="" /></p>

# Contractual

**Catch breaking changes in OpenAPI and JSON Schema before merge. Version and release each contract independently.**

Contractual is an open-source schema lifecycle manager. Its CLI and GitHub Action compare OpenAPI and JSON Schema with approved Git revisions, suggest version bumps and generate changelogs.

[Getting started](#getting-started) · [GitHub Actions](#github-actions) · [Documentation](https://contractual.dev/) · [How we build Contractual](DEVELOPMENT.md) · [Roadmap](ROADMAP.md)

## Your tests pass. What about the client that already shipped?

A coding agent updates the Orders handler, its tests and the OpenAPI document together. All tests pass. In the `201` response to `POST /orders`, one field becomes optional.

```diff
- required: [id, items]
+ required: [id]
```

The schema still passes lint. It now allows `{"id":"o-123"}`. The deployed Checkout client throws when it reads `order.items.length`.

```console
$ contractual contract diff orders-api
Compatible false Suggested bump major
```

[Try the Checkout client](https://contractual.dev/#verification) · [Run the full Orders example](https://contractual.dev/getting-started/)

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

### Register your first contract

These steps target the **next beta**. Use the [preview installation instructions](https://contractual.dev/getting-started/installation/). Check that `contractual project init --help` includes `--path` and `--dry-run`.

From your Git repository root, run

```sh
contractual project init
```

Choose one or more existing OpenAPI or JSON Schema files. Confirm the contract names, starting versions and optional npm packages. Review the file changes before confirming. For the Orders example, choose `orders.openapi.yaml`, accept `orders-api` and `1.0.0`, and decline npm.

Contractual records each source path in `contractual.yaml`, saves its version under `.contractual/contracts/` and writes an initial changeset. Your application and Contractual keep using the same document. Run `contractual contract add` to register a second contract. The short command `contractual init` uses the same workspace setup.

For automation, preview discovery and supply the selected file explicitly. Run this **instead of** the interactive setup.

```sh
contractual project init --dry-run --format json
contractual project init --path orders.openapi.yaml --name orders-api --initial-version 1.0.0 --yes
contractual contract list
```

### Review your first change

Commit the source, `contractual.yaml` and `.contractual/` together. The first Version Contracts PR proposes the selected version without incrementing it. Its approval establishes the baseline. [Try the whole workflow locally](https://contractual.dev/getting-started/) with a local Git remote.

For an immediate comparison with your registration commit, change `required: [id, items]` to `required: [id]` in the original file. Keep the `items` property. Run

```sh
base=$(git rev-parse HEAD)
contractual contract lint orders-api
contractual contract diff orders-api --since "$base"
contractual contract breaking orders-api --since "$base"
```

The compatibility check exits with code `1`. After the first approval, omit `--since "$base"` to compare against that approval. Record an intentional change and explain how callers can adapt.

```sh
contractual changeset add --contract orders-api --bump major --message "Orders may omit items. Check for the field before reading its length."
contractual changeset plan
```

With `1.0.0` approved, the plan proposes `2.0.0`. [Manage multiple contracts](https://contractual.dev/recipes/multiple-contracts/).

## GitHub Actions

The [check and release workflows](https://contractual.dev/github-action/setup/) separate the schema change from the release decision. These screenshots show an earlier version of the Action in the public Petstore repository.

### 1. Review the schema change

[Petstore PR #2](https://github.com/contractual-dev/example-openapi/pull/2#issuecomment-4146911118) removed `GET /pets/{petId}`. The document passed lint. The Action flagged the removed path and suggested a major release.

<p align="center">
  <a href="https://github.com/contractual-dev/example-openapi/pull/2#issuecomment-4146911118"><img src="docs/images/petstore-check.jpg" width="680" alt="Petstore passes lint. The PR report flags the removed /pets/{petId} path as breaking and recommends a major version bump." /></a>
</p>

A changeset records the release decision and migration notes. A changeset alone won't turn a failed compatibility check green.

### 2. Review the release

After the change merged, Contractual opened [Version Contracts PR #3](https://github.com/contractual-dev/example-openapi/pull/3). It proposed `1.1.0 → 2.0.0` and updated the snapshot and changelog.

<p align="center">
  <a href="https://github.com/contractual-dev/example-openapi/pull/3"><img src="docs/images/petstore-version.jpg" width="680" alt="Version Contracts proposes a major bump from Petstore 1.1.0 to 2.0.0 for the removed path." /></a>
</p>

In the upcoming beta the approved commit identifies the group. Publication is a separate step. The optional finalizer uses an existing verified group tag to create a GitHub Release.

## Verification in the agentic era

**A versioned contract records what clients could rely on before an agent started editing.** Give the agent that schema and ask for a response the proposed version allows and the previous version rejects.

```sh
# Give the reviewer a machine-readable diff
contractual contract diff orders-api --format json

# Check compatibility independently in CI
contractual contract breaking orders-api
```

The check needs no language model. It tells you that Orders may omit `items`. To verify that Checkout fails, run its parser against `{"id":"o-123"}`.

[Review a change made by a coding agent](https://contractual.dev/concepts/coding-agents/)

## Roadmap

We want teams to manage contracts as dependencies. If Checkout uses Orders `1.4.2`, a developer, an agent and CI should all be able to retrieve that exact schema and check a proposed upgrade.

- **Available today** — compare local snapshots and attach schemas to GitHub Releases.
- **Native delivery** — prebuilt cross-platform binaries, with Homebrew and a shell installer available after release promotion.
- **Next beta** — in-place setup, Git approvals, GitHub Packages, contract retrieval for agents and reports on declared consumers.
- **Planned** — an installable GitHub App.
- **Exploring** — manifests and lockfiles, automated upgrade PRs, additional registry adapters, MCP and agent skills.

[Read the full roadmap](ROADMAP.md)

## Help and contributing

For help, [open an issue](https://github.com/contractual-dev/contractual/issues). If a change looks misclassified, include two small anonymized schemas and the result you expected.

[Meet the contributors](https://github.com/contractual-dev/contractual/graphs/contributors) · [Contributing guide](CONTRIBUTING.md)

## License

Contractual is released under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for attribution and third-party license notices.
