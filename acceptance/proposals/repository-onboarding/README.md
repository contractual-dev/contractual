# Repository onboarding

**Proposed acceptance criteria.** Start with [the Orders interview, plan and diff](PLAN.md) or [the end-to-end stories](onboarding-journey.feature). A developer should be able to show a coding agent an existing repository, decide which interfaces matter, review a small setup diff and reproduce the first check from a clean checkout. The same choices should also work without an agent.

These stories define the experience before implementation. They add no CLI commands, skills, active workflows or executable tests.

## One guided entry point

Run **`contractual project init`** for the entire session, including in a repository that already has contracts. Keep `contractual init` as its alias. The skill supplies the same decisions without a terminal. Both paths use the [same preview and local application rules](onboarding-cli.feature). There is no separate `project setup` step.

| Intent | Interface | Scope |
| --- | --- | --- |
| Discover existing documents | `project init --dry-run --format json` | Preserve the current discovery report and read-only behavior. Pair with `project status` to see existing registrations. |
| Preview and apply the skill's choices | `project init --plan` | Proposed. Preview the choices with `--dry-run`. After confirmation, supply the resulting preview with `--yes`. See the [worked example](PLAN.md). |
| Register a specific source | `contract add` or explicit registration flags on `project init` | Keep registration independent of any workflow interview. |
| Configure automation alone | `workflow init` | Proposed. Reuse the workflow portion of guided init in an existing workspace. |
| Inspect declarations | `project status` | Preserve the existing offline inventory. |
| Check local readiness | `project verify` | Proposed. Identify failures and checks that still need an export or hosted run. Never start the application implicitly. |

## Walk through the first session

> Set up Contractual for Orders. We build OpenAPI from code. Keep our current build.

1. **Inspect.** Show the owning service, how it constructs the API document, any generated files and the CI job that builds it. Cite the evidence. A generated client can be a clue about consumption.
2. **Resolve the gaps.** Ask which API and events cross the service boundary. Reuse an existing exporter when possible. Ask before trying a new export or changing the build.
3. **Choose a starting point.** Confirm the contract name, version, provider and any known consumers. Offer Git-only registration, PR checks, proposals or package delivery. Ask about distribution only when selected.
4. **Preview.** Review any producer edit separately. Show the source paths, references, configuration, initial changesets, workflow calls and permissions together. Make it possible to adopt Orders while deferring a blocked event.
5. **Apply and prove.** Apply the confirmed diff locally. After the developer commits it, verify from a clean checkout. Identify what passed, what still needs a GitHub run and whose decision is next.

For the first PR after approval, let the developer remove `items` from the required `201` response fields of `POST /orders`. Forgetting to regenerate should fail freshness. Regenerating faithfully should pass freshness and expose a compatibility failure. A major changeset covers version intent while strict review remains red. Restoring the guarantee and adding a tracking route with a minor changeset should pass.

## What we can reuse

Reviewed [CLI next at e443f89](https://github.com/contractual-dev/contractual/tree/e443f89feba7fa9c843ca4fe5d94a43dbf7055ac) and [Action next at 35fd0c6](https://github.com/contractual-dev/action/tree/35fd0c6d87626a7671a61e9a50fcf4c9ec8516c1).

| Area | Existing behavior | Gap these stories cover |
| --- | --- | --- |
| [Discovery](../../../packages/cli/commands/init.go) and [registration](../../../packages/cli/commands/setup.go) | Preview common filenames, validate explicit paths and local references, select sources interactively or with flags, record versions and opt into npm per contract. | Reconcile discovery with existing status, service boundaries, exporters and CI. An empty candidate list can mean every source is already registered. |
| [Onboarding skill](../../../skills/contractual-onboarding/SKILL.md) | Inspect before writing, preserve work, distinguish declared consumers from inferences, register in place and retrieve committed context. | Guide the interview, assess generation options, obtain approval for a specific trial, show the complete diff and hand off evidence. |
| [Git source checks](../../../packages/cli/setup_git_test.go) | Reject untracked sources and references ignored by Git that a fresh checkout would miss. | Route generated documents into a tracked set, validate the complete output and detect stale artifacts when only application code changed. |
| [Initial approval](../../features/first-approval.feature) and [committed context](../../features/contract-context.feature) | Registration records intent. Approval establishes the first version. Committed context can be retrieved by revision and digest. | Connect those separate steps to a reproducible first review. Distinguish an inspected revision from an approved one. |
| [Workspace Actions](https://github.com/contractual-dev/action/blob/35fd0c6d87626a7671a61e9a50fcf4c9ec8516c1/README.md#workspace-lifecycle-on-this-branch) | The branch preview has Setup, Review, Proposal, Publish and Finalize. | Render a caller for each selected workflow and report missing release capabilities or repository prerequisites before activation. |

## What the workspace should generate

Follow the [accepted Action architecture](https://github.com/contractual-dev/action/blob/35fd0c6d87626a7671a61e9a50fcf4c9ec8516c1/ARCHITECTURE.md) and the [proposed reusable interfaces](https://github.com/contractual-dev/action/blob/d65b4ba4757962f8eed12f2e0eb8fb94fe9a28d5/WORKFLOWS.md). The repository owns triggers and grants. The workspace renders calls to reusable workflows. The Action repository owns their jobs and runs Setup independently wherever the CLI is needed.

| Caller target | Operations in the reusable workflow | Maintainer decision |
| --- | --- | --- |
| `contract-check.yml` | Check and optional Comment | Strict or advisory handling of PR breaks, optional feedback. Keep coverage and execution failures visible. |
| `version-contracts.yml` | Plan, Propose, Verify | Allow a bot to open or refresh a proposal on the trusted branch. A person approves it. |
| `publish-contracts.yml` | Publish, optional Release and optional Notify | Select packages, trusted trigger, first-publication authority and audience. Each writer receives only its own grants. |

**Release dependency.** The three interfaces are proposed in [Action #28](https://github.com/contractual-dev/action/pull/28), alongside [check and comment](https://github.com/contractual-dev/action/pull/25), [proposals](https://github.com/contractual-dev/action/pull/26) and [release feedback](https://github.com/contractual-dev/action/pull/27). At review time the calls inside the draft used `@v0`. A numbered workflow ref alone cannot guarantee its nested actions exist. [Setup on next](https://github.com/contractual-dev/action/blob/35fd0c6d87626a7671a61e9a50fcf4c9ec8516c1/setup/action.yml) defaulted to `0.2.0-beta.0`, [the Setup proposal](https://github.com/contractual-dev/action/blob/abf0cb8554d0325bd55f221082aabbdab2b1738e/setup/action.yml) selected `0.3.0-beta.0` and [the CLI source](../../../version/VERSION) declared `0.3.0`. Resolve the effective release and CLI before installing active callers. Until then, preview the wiring and allow local adoption.

## Proposed decisions for review

- **Use the team's generator.** Framework names illustrate fixtures. Offer a minimal export adjustment when feasible. Surface unsupported serialization or lost constraints and let the owner defer. There is no promise of universal conversion.
- **Keep the reviewed artifact in Git.** For code-first services the application owns the definition. Track the exported entrypoint and its references. A producer-owned read-only job checks for drift. Run lint separately when requested. The reusable check reads a fresh Git checkout, so a file produced only in a different runner is insufficient.
- **Keep setup reversible.** Discovery is read-only. An isolated trial, a local edit and a remote operation are separate decisions. A fresh preview with the same choices preserves user work. The flow never silently changes GitHub settings or grants package access.
- **Keep scope local.** Confirm declarations from the inspected repository. Organization-wide discovery, runtime consumer verification, a new dependency manager and automatic upgrades are outside this proposal.

## Review the stories

| File | Review question | Expanded cases |
| --- | --- | ---: |
| [Journey](onboarding-journey.feature) | Can a team start locally and grow into a verified producer? | 5 |
| [CLI](onboarding-cli.feature) | Do guided init and the skill share one reviewable plan while focused commands keep working? | 21 |
| [Discovery](onboarding-discovery.feature) | Which service owns which schema, and how do we know? | 10 |
| [Decisions](onboarding-decisions.feature) | Which questions change the plan? | 8 |
| [Generation](onboarding-generation.feature) | Can the existing build emit a faithful, repeatable contract? | 20 |
| [Apply](onboarding-apply.feature) | What happens on cancellation, drift, interruption or a second run? | 12 |
| [Workflows](onboarding-workflows.feature) | Which callers, events and permissions are required? | 24 |
| [Freshness](onboarding-freshness.feature) | Will a code-only change be caught even if the schema was never updated? | 9 |
| [Handoff](onboarding-handoff.feature) | Is the first approval and subsequent review verifiable? | 11 |
| [Delivery](onboarding-delivery.feature) | Can we prove opt-in delivery, recovery and independent consumer access? | 13 |

## How to verify implementation later

The ten features contain **80 scenarios and outlines, expanding to 133 cases**. The 15 cases tagged `@hosted` require separate authorization and a real test repository. The remaining cases describe local or controlled fixture checks. These counts measure proposed coverage.

Start with OB70 to OB80 and prove that guided init and skill previews agree in OB12. Then follow OB59 through discovery, generation and application. Prove OB60 and OB61 with a monorepo and rendered callers. Qualify OB62 and OB63 only when compatible releases are available.

- For `@agent`, evaluate the questions, evidence, decisions and effects against a prepared repository. Allow different wording. Capture the paths inspected, executed commands and proposed diff.
- For `@cli` and `@workflow`, use real temporary Git checkouts, compare files and refs, run the export in isolation and check caller syntax, effective permissions and supported inputs. A rendered YAML file alone cannot prove a hosted result.
- For `@policy`, drop a registry response in a controlled fixture and observe upload attempts. Use a separate hosted interruption after the first verified package. Never infer attempted writes from the final package count.
- For `@hosted`, retain commit and run IDs, checks, PR links, package receipts and access restoration evidence. Count attempted writes as well as resulting objects. A green local suite cannot prove GitHub authorization.

The [acceptance mapper](../../mapper/README.md) requires a matching Playwright inventory. Keep proposals here until each feature can move to [active features](../../features) with its executable bindings. Keep hosted evidence separately identified. Do not use skips or integration tags to make an unimplemented scenario appear covered.
