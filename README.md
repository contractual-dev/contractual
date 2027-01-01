<p align="center"><img width="72" src="logo.png" alt="" /></p>

# Contractual

**Catch breaking changes in OpenAPI and JSON Schema before merge.**

Contractual is an open-source schema lifecycle manager. Keep API and event schemas in your repository, check changes against the last approval in Git, and give each contract its own version and changelog.

[Getting started](#getting-started) · [GitHub Actions](#github-actions) · [Coding agents](#verification-for-coding-agents) · [Registry](#compare-published-contracts) · [Documentation](https://contractual.dev/)

## Your tests pass. What about the client that already shipped?

A coding agent updates the Orders handler, its tests and the OpenAPI document in one PR. All tests pass. In the `201` response to `POST /orders`, one field becomes optional.

```diff
- required: [id, items]
+ required: [id]
```

The document passes lint. Contractual finds a response the proposed schema accepts and the previous one rejects.

```json
{"id":"example"}
```

Checkout reads `order.items.length`. With this response, it throws a `TypeError`.

```console
$ contractual contract diff orders-api
Compatible false Suggested bump major
```

The comparison shows what Orders can now omit. A consumer test tells you how a particular client handles the response.

[Reproduce this change locally](#create-an-orders-repository) · [How Contractual verifies the example](https://github.com/contractual-dev/contractual/pull/163)

## Getting started

These examples use the **0.3.0 workspace on `next`**. If you use `0.2.0-beta.0`, [read the snapshot migration notes](version/RELEASE_NOTES.md#upgrading-from-nodejs-or-snapshots) before upgrading. Existing contracts need manual re-registration.

### Install the CLI

**For this walkthrough**, build `next` below or use a matching 0.3.0 build. Check that `contractual project init --help` lists `--path` and `--dry-run`.

[Homebrew, the shell installer and direct downloads](version/README.md) provide released binaries for macOS, Linux and Windows. They run without Node.js or Go.

<details>
<summary>Build from source with Git and Go 1.26.12</summary>

Run in Bash or Zsh. This adds the temporary build to the current shell's `PATH`.

```sh
build=$(mktemp -d) &&
  git clone --single-branch --branch next https://github.com/contractual-dev/contractual.git "$build/source" &&
  (cd "$build/source" && go mod verify && go build -trimpath -o "$build/contractual" ./cmd/contractual) &&
  export PATH="$build:$PATH"
contractual --version
contractual project init --help
```

</details>

### Start with your own schemas

From the root of your Git repository, run the interactive setup.

```sh
contractual project init
```

Select the schemas to track and confirm their names and starting versions. Contractual keeps the sources in place, maps their paths in `contractual.yaml`, and stores version metadata and changesets in `.contractual/`.

Commit the registration alongside the schemas and their local references so a clean checkout can read them. The [first approval](version/RELEASE_NOTES.md#approve-only-the-contracts-that-changed) keeps each starting version. Use `contractual contract add` for another schema in the same repository.

### Create an Orders repository

Try the breaking change in a temporary repository. Use Git and the CLI in one Bash or Zsh session. You can run this without a GitHub account or a running API.

<details>
<summary>Reproduce the failure and fix it locally</summary>

**1. Register Orders 1.0.0.** Create a temporary repository.

```sh
demo=$(mktemp -d) && git init -b main "$demo/orders" && cd "$demo/orders"
```

In the new directory, create the OpenAPI document.

```sh
cat > orders.openapi.yaml <<'YAML'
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
YAML
```

Register the file without prompts and commit the starting point.

```sh
contractual project init --path orders.openapi.yaml \
  --name orders-api --initial-version 1.0.0 --yes
git add orders.openapi.yaml contractual.yaml .contractual
git -c user.name=Acme -c user.email=dev@example.org commit -m "Register Orders"
base=$(git rev-parse HEAD)
```

**2. Make `items` optional.** Leave the array definition in place. The project has no approved version yet, so use `--since` to compare with the commit you just made.

```sh
sed 's/required: \[id, items\]/required: [id]/' orders.openapi.yaml > orders.edit
mv orders.edit orders.openapi.yaml
contractual contract lint orders-api
contractual contract diff orders-api --since "$base"
```

Look for `0 errors, 0 warnings` and `Compatible false Suggested bump major`. Add `--format json` to the diff to see the example response under `findings[0].evidence.example`.

**3. Check compatibility and fix the change.** A completed `diff` exits 0 even when it finds a break. Use `breaking` in CI to fail the check.

```sh
contractual contract breaking orders-api --since "$base"
```

Expect exit code **1** for the missing guarantee. Exit code **2** means the comparison could not run. In the sample repository, undo the edit and run the check again.

```sh
git restore -- orders.openapi.yaml
contractual contract breaking orders-api --since "$base"
```

You should now see `Compatible true Suggested bump none` and exit code **0**.

</details>

## Verification for coding agents

Give the agent the schema your clients rely on before it edits the implementation. Set `$base` to the full SHA of the approved revision or use the commit from the Orders example.

```sh
contractual contract context orders-api --commit "$base" \
  --file orders.openapi.yaml --format json
```

The report includes the committed schema, operations, declared services and a content digest. Local edits leave that context unchanged. Pair the report with a concrete task.

> Add order tracking. Preserve the required `items` array in the `POST /orders` response. Show the contract diff and the compatibility check result before requesting review.

CI can repeat the comparison without a language model. After the first approval, omit `--since` to compare with the latest approved version.

```sh
contractual contract diff orders-api --since "$base" --format json
contractual contract breaking orders-api --since "$base"
```

[Onboarding skill](skills/contractual-onboarding/SKILL.md) · [How we build Contractual](DEVELOPMENT.md)

## Version each contract independently

Adding a tracking endpoint could move the Orders API from `1.0.0` to `1.1.0` while the `OrderCreated` JSON Schema in the same repository stays at `1.0.0`.

<details>
<summary>Continue the local example with a first approval and a new endpoint</summary>

After restoring `items`, set up a local Git remote. In a team, review the version proposal in a pull request. This exercise commits it directly to the sample repository's `main` branch. Both pushes stay on your machine.

```sh
git init --bare -b main "$demo/origin.git"
git remote add origin "$demo/origin.git"
git push -u origin main
contractual changeset plan
contractual changeset apply --yes
git add .contractual contractual.yaml orders.openapi.yaml
git -c user.name=Acme -c user.email=dev@example.org commit -m "Approve Orders 1.0.0"
git push origin main
```

The first approval records `1.0.0`. Append a new path to the sample document, then compare with that approval.

```sh
git switch -c tracking
cat >> orders.openapi.yaml <<'YAML'
  /orders/{orderId}/tracking:
    get:
      operationId: getOrderTracking
      summary: Track an order
      parameters:
        - name: orderId
          in: path
          required: true
          schema: {type: string}
      responses:
        '200':
          description: Current tracking information
          content:
            application/json:
              schema:
                type: object
                required: [status]
                properties:
                  status: {type: string}
        '404':
          description: Order not found
YAML
contractual contract diff orders-api
contractual contract breaking orders-api
```

Expect `Compatible true Suggested bump minor`.

</details>

Once you've added the endpoint to an approved API, record the change and preview the next version.

```sh
contractual changeset add --contract orders-api --bump minor \
  --message "Use GET /orders/{orderId}/tracking to check the status of an order."
contractual changeset plan
```

`contractual changeset plan` proposes `orders-api 1.0.0 -> 1.1.0`. The version stays at `1.0.0` until the team approves the proposal. A strict PR check flags changed contracts missing a changeset.

## GitHub Actions

The [workspace workflows](https://github.com/contractual-dev/action/blob/next/README.md#workspace-lifecycle-on-this-branch) are in preview on the Action’s `next` branch. Action `v0.2.0-beta.2` uses the earlier snapshot configuration.

| Step | What a reviewer sees |
| --- | --- |
| [Review](https://github.com/contractual-dev/action/blob/next/review/README.md) | Changes introduced by the PR, changes since approval, and declared consumers that may be affected. |
| [Version Contracts](https://github.com/contractual-dev/action/blob/next/proposal/README.md) | Proposed versions and changelogs for the contracts in the changesets. Merging the proposal records the approval in Git. |
| [Publish](https://github.com/contractual-dev/action/blob/next/publish/README.md) | Approved packages in GitHub Packages. A retry verifies each version independently and skips matching uploads. |
| [Finalize](https://github.com/contractual-dev/action/blob/next/finalize/README.md) | An optional GitHub Release from the verified tag and approved changesets. |

A major changeset can explain how clients should handle a missing `items` array. Recording it satisfies the versioning requirement while the compatibility check still fails.

<details>
<summary>See two public pull requests from the earlier Petstore workflow</summary>

<p align="center">
  <a href="https://github.com/contractual-dev/example-openapi/pull/2#issuecomment-4146911118"><img src="docs/images/petstore-check.jpg" width="680" alt="Petstore passes lint. The PR report flags the removed /pets/{petId} path as breaking and recommends a major version bump." /></a>
</p>

<p align="center">
  <a href="https://github.com/contractual-dev/example-openapi/pull/3"><img src="docs/images/petstore-version.jpg" width="680" alt="Version Contracts proposes a major bump from Petstore 1.1.0 to 2.0.0 for the removed path." /></a>
</p>

</details>

## Compare published contracts

Consumers can compare two published versions without installing either one or cloning the producer's repository. After [configuring registry access](internal/registry/README.md), substitute a package and versions you can read.

```sh
contractual registry inspect '@acme/orders-api@^1.0.0'
contractual registry diff @acme/orders-api --from 1.0.0 --to 2.0.0
```

On GitHub Packages, look up contracts by package name. For a direct npm dependency, `contractual registry inspect @acme/orders-api --locked` checks the version and integrity against `package-lock.json` v2 or v3. Use npm to install or update it.

## Roadmap

We want teams to manage contracts as dependencies. The workspace currently reports the consumers you declare. Our [roadmap](ROADMAP.md) explores linking those declarations across repositories and proposing upgrades automatically.

## Help and contributing

[Open an issue](https://github.com/contractual-dev/contractual/issues) with two small, anonymized schemas if a change looks misclassified. Include the result you expected.

[Contributing guide](CONTRIBUTING.md) · [Meet the contributors](https://github.com/contractual-dev/contractual/graphs/contributors)

## License

Contractual is released under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for attribution and third-party license notices.
