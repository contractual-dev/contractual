# Onboarding Orders with project init

**Proposal for review.** The guided extension, `--plan`, `workflow init` and `project verify` are proposed. The example describes a hypothetical Orders repository. The [CLI stories](onboarding-cli.feature) describe the behavior. The JSON field names below are a design sketch.

> Set up our public Orders API and the OrderCreated event. Keep the existing build. I want strict PR checks, with no comments or publication.

In a terminal, run **`contractual project init`**. A developer who prefers an agent can give it the request above. Both routes use the same discovery, decisions, preview, local writer and verification. In the terminal the choices stay in memory. The skill can exchange two temporary JSON documents with the CLI.

## 1. Establish what is already there

The skill starts with existing commands from the repository root.

```sh
git status --short
git rev-parse HEAD
contractual project status --format json
contractual project init --dry-run --format json
```

A `project-not-found` result on this first run means there is no workspace yet. An invalid or legacy configuration needs a separate decision. Zero new candidates in a configured workspace can mean all sources are already registered.

The skill reads the tracked sources, build and CI files. The discovery report supplies candidate documents and references. The skill explains what the other evidence suggests.

| Repository evidence | Interpretation |
| --- | --- |
| `services/orders/package.json` defines `pnpm run export:openapi` | The Orders application has an exporter. Its working directory is `services/orders`. |
| `services/orders/api/orders.openapi.yaml` refers to `models/Item.yaml` | One tracked API with a local reference. Its document suggests version `2.4.0`. |
| `services/orders/events/order-created.schema.json` | A separately maintained JSON Schema. Confirm its public boundary and starting version. |
| `services/checkout/src/orders.ts` calls `POST /orders` | Checkout is a possible API consumer. This says nothing about event subscriptions. |
| The `orders-freshness` job in `.github/workflows/test.yml` | A candidate for checking generated files. Inspect its triggers, permissions and output coverage before relying on it. |

## 2. Resolve only the open questions

**Skill** — I found an existing Orders export and a handwritten event. Does Orders own both? Should we start the API at 2.4.0? Which version should the event start at?

**Maintainer** — Yes. Start OrderCreated at 1.0.0. The draft validator is internal.

**Skill** — Checkout calls Orders. Should I record Checkout as an API consumer? I have no evidence it subscribes to OrderCreated.

**Maintainer** — Confirm the API only.

There is no package interview. The maintainer already chose review only. The skill shows the export command and expected files. It asks separately before executing repository code. A developer can review registration of the tracked files while freshness remains unchecked.

If a document is missing, pause that registration. Offer a small producer change and an isolated trial as described in [the generation stories](onboarding-generation.feature). Once accepted, track the validated output and references, then repeat discovery. The onboarding plan cannot run a script or patch the application.

## 3. Preview the choices

The following is the skill's proposed `choices.json`. Paths are relative to the workspace. The existing job is evidence to inspect. It grants no permission to run code.

```json
{
  "planVersion": "1",
  "kind": "choices",
  "contracts": [
    {
      "name": "orders-api",
      "path": "services/orders/api/orders.openapi.yaml",
      "initialVersion": "2.4.0",
      "provider": "orders",
      "consumers": ["checkout"],
      "origin": "generated",
      "freshness": {
        "workflow": ".github/workflows/test.yml",
        "job": "orders-freshness"
      }
    },
    {
      "name": "order-created",
      "path": "services/orders/events/order-created.schema.json",
      "initialVersion": "1.0.0",
      "provider": "orders",
      "consumers": [],
      "origin": "handwritten"
    }
  ],
  "github": {
    "review": { "failOnBreaking": true, "comment": false },
    "proposals": false,
    "publish": false
  }
}
```

These choices describe additions. An empty consumer list adds no declaration and makes no assertion about actual usage. It never erases existing declarations. The CLI derives the schema kind, follows references and checks workflow capabilities. Neither temporary document becomes workspace configuration or a lockfile.

The skill creates a private temporary directory outside the checkout, sets `$tmp` to its path and writes the choices there. It keeps the exact preview for review.

```sh
contractual project init --plan "$tmp/choices.json" --dry-run --format json > "$tmp/reviewed.json"
```

A preview reports the normalized choices, Git revision, fingerprints of relevant inputs, exact file changes, permission changes, unresolved decisions, blockers and checks. For GitHub automation it includes the resolved workflow revision, nested actions and effective CLI version. Use verified release information or an authorized read-only lookup. An unknown capability blocks activation.

### What the developer reviews

Assume a verified compatible release for this example. The terminal and the skill show the same summary with the full diff available before confirmation.

| Change | Effect |
| --- | --- |
| Create `contractual.yaml` | Register the two sources in place. Orders provides both. Checkout consumes only the API. |
| Create `.contractual/contracts/orders-api/version.json` and `.contractual/changesets/initial-orders-api.md` | Request first approval at `2.4.0`. |
| Create `.contractual/contracts/order-created/version.json` and `.contractual/changesets/initial-order-created.md` | Request first approval at `1.0.0`. |
| Create `.github/workflows/contract-check.yml` | Call the verified reusable check for pull requests, with strict compatibility, `contents: read` and no writer. |
| Preserve producer files | Keep the tracked documents, referenced Item model, exporter, lockfile and existing freshness job intact. |

**Skill** — Six files would be added. Both versions would await approval. GitHub would only read repository contents. Freshness and the hosted check have yet to run. Apply these six files locally?

**If a workflow is unavailable**, the CLI exits unsuccessfully and still emits a readable preview with the blocker. For example, a proposal in [Action #28](https://github.com/contractual-dev/action/pull/28) alone cannot establish a compatible release. The skill offers to wait or defer GitHub. If the maintainer chooses local adoption, omit `github` from the choices, preview again and ask for approval of the five local files. No partial application of the blocked preview is allowed.

## 4. Apply the reviewed local change

Only after the developer approves the displayed diff does the skill run the proposed apply command.

```sh
contractual project init --plan "$tmp/reviewed.json" --yes --format json
git status --short --untracked-files=all
```

The preview is input to a fresh computation. The CLI rechecks the revision, relevant files including references, existing edits, workflow capabilities and planned outputs. A difference requires a new preview. The writer uses recomputed contents. It never executes instructions or applies arbitrary patches from the document. A filename, a preview and a CI environment grant no approval.

The skill checks the actual diff including new files, preserves the index and removes its temporary files. It stops before any commit, remote change or first approval. Cancellation leaves the checkout unchanged. After an interruption the next preview identifies remaining work.

## 5. Prove exactly what works

```sh
contractual project status --format json
contractual project verify --format json
```

Status lists the registrations and service declarations. The proposed verification reports local successes, failures and unchecked work separately. Check that the caller matches the selected policy. A missing reference should name its parent document and path. A passing local result cannot establish that the exporter reproduced anything or that GitHub ran a job.

With separate authorization, run the producer's export in a clean, isolated environment with empty output destinations. Compare every generated path and byte, including references. Missing, extra and changed files fail freshness. Keep application code out of privileged jobs.

After the maintainer commits, repeat verification from a clean clone. Use the existing context command for each contract.

```sh
contractual contract context orders-api --json
contractual contract context order-created --json
```

Record the revision, digests, operations, reference paths and declarations. For this example the API inventory should contain `POST /orders` and `models/Item.yaml`. Only the API should list Checkout.

**Skill** — Both sources resolve at the reviewed commit. The isolated export matched the tracked API and Item reference. The first PR check is still pending. Version approval is a separate step. No publication was requested.

That handoff assumes the export ran and matched. If it did not run, report freshness as unchecked. A hosted check needs a run link for the same commit. Later the maintainer can rerun `project init` to extend the setup or use `workflow init` for workflows alone. Repeating the same decisions should yield an empty diff.
