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

[Try the Checkout client](https://contractual.dev/#verification) · [Run the Orders example locally](#getting-started)

## Getting started

### Build the preview CLI

The following walkthrough uses the in-place setup on `next`. The published CLI may predate those commands. Use a POSIX shell, Git with a commit identity and Go 1.26.12. Keep the same shell throughout. The build goes outside the source checkout.

```sh
set -e
demo=$(mktemp -d)
cd "$demo"
git clone --single-branch --branch next https://github.com/contractual-dev/contractual.git source
cd source
candidate=$(git rev-parse HEAD)
echo "Testing Contractual at $candidate"
go mod verify
go build -trimpath -buildvcs=true -o "$demo/contractual" ./cmd/contractual
go version -m "$demo/contractual" | grep -F "vcs.revision=$candidate"
go version -m "$demo/contractual" | grep -F 'vcs.modified=false'
export PATH="$demo:$PATH"
contractual project init --help | grep -F -- '--path'
contractual project init --help | grep -F -- '--dry-run'
cd "$demo"
```

Stop if either flag is missing. Check `command -v contractual` before continuing. For a repeatable build, check out the full printed commit in `source` before building. [Released binaries and verification](version/README.md) are available separately.

### Create an Orders repository

The bare remote below stays on your machine. Its absolute path works from the fresh clone used later. These commands create local Git history only.

```sh
git init --bare -b main "$demo/origin.git"
git init -b main orders
cd orders
git remote add origin "$demo/origin.git"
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
git add orders.openapi.yaml
git commit -m "docs: describe Orders"
```

### Register and approve 1.0.0

Discovery previews the available sources. Registration keeps the document in place and records its path, starting version and initial changeset. Omit the flags on `contractual project init` for interactive setup instead.

```sh
contractual project init --dry-run --format json
contractual project init --path orders.openapi.yaml --name orders-api --initial-version 1.0.0 --yes
contractual contract list
git add contractual.yaml .contractual orders.openapi.yaml
git commit -m "chore: register Orders"
git push -u origin main
contractual changeset plan
contractual changeset apply --yes
git add .contractual contractual.yaml orders.openapi.yaml
git commit -m "chore: approve Orders 1.0.0"
git push origin main
approved=$(git rev-parse HEAD)
contractual release list
```

In a team, review the proposal before it lands on the authorized branch. This local exercise puts it on `main` directly. The first approval establishes **1.0.0**. It does not increment the starting version.

### Reproduce the approval in a clean clone

Track the entrypoint and every local reference. If a generated schema is ignored, copy the public contract into a tracked directory and update its references, or add a narrow exception in `.gitignore` and stage the required files. Check `git check-ignore -v -- path/to/file` to find the rule. Never commit secrets. Verify the checkout without running a generator.

```sh
cd "$demo"
git clone "$demo/origin.git" checkout
cd checkout
contractual project status
contractual contract context orders-api --commit "$approved" --file orders.openapi.yaml --format json
contractual changeset plan
```

Give a coding agent the full approval SHA, contract name and payload digest from the JSON report. It can repeat the context command with `--digest <sha256>` to reject a different payload. The commit pins the original schema even after the working file changes.

### Make and verify a breaking change

Make `items` optional in the response. Leave the property definition in place. The OpenAPI document still lints. The compatibility gate must exit 1 because a client may depend on that field.

```sh
sed 's/required: \[id, items\]/required: [id]/' orders.openapi.yaml > orders.edit
mv orders.edit orders.openapi.yaml
contractual contract lint orders-api
contractual contract diff orders-api
code=0
contractual contract breaking orders-api || code=$?
test "$code" -eq 1
contractual changeset add --contract orders-api --bump major --message "Orders may omit items. Check for the field before reading its length."
git add orders.openapi.yaml .contractual/changesets
git commit -m "feat: allow Orders without items"
git push origin main
contractual changeset plan
```

Expect `orders-api 1.0.0 -> 2.0.0`. The plan covers recorded changesets. If two contracts change and only one has a changeset, the plan can succeed with one entry. Run `contractual contract list` and `contractual contract diff <name>` for each contract to inspect the changes locally. Use the strict PR check to verify that every changed contract has the required intent. A recorded major bump still leaves the compatibility gate red until approval.

```sh
contractual changeset apply --yes
git add .contractual contractual.yaml orders.openapi.yaml
git commit -m "chore: approve Orders 2.0.0"
git push origin main
contractual release list
contractual project status
contractual contract diff orders-api
contractual contract breaking orders-api
git status --short
```

The workspace now reports **2.0.0**, the comparison against the latest approval is clean, and the gate exits 0. OpenAPI `info.version` describes the source document and remains `1.0.0` in this example. Contractual keeps the approved contract version in `.contractual/contracts/orders-api/version.json`. Retrieve the original version again after the second approval.

```sh
contractual contract context orders-api --commit "$approved" --file orders.openapi.yaml --format json
```

### Read an approved file after later edits

Use a trusted full commit ID from the release branch and a full clone with
`origin` configured. To save the last approval of one contract as of that
commit, even when subsequent commits edited its source, run

```sh
contractual contract approved orders-api --commit "$approved" > orders-approved.yaml
```

The CLI searches first-parent history for this contract and verifies the
reviewed payload including its referenced files. Only the original entrypoint
bytes go to stdout. External files are separate. Missing approval, shallow
history or a digest mismatch produces a nonzero exit and diagnostics on stderr.
Check the exit status before consuming the file. Shell redirection truncates
an existing destination before the CLI starts.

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

Run these checks on the proposed edit before approval. To verify the effect on Checkout, run its parser against `{"id":"o-123"}`. After approval, compare with the first version using `contractual contract diff orders-api --since "$approved"`.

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
