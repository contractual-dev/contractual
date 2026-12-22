# Contractual roadmap

**We believe contracts should be managed as first-class dependencies.** A service should be able to declare the interfaces it consumes, retrieve the exact schemas it relies on and review an upgrade before adopting it.

Suppose an agent working on Orders makes `items` optional in the `201` response to `POST /orders`. The new handler, tests and OpenAPI document agree. Checkout still reads `order.items.length`. Which guarantee changed, which version did Checkout use, and what can we verify before releasing the change?

[Available today](#available-today) · [Planned](#planned) · [Exploring](#exploring)

## Available today

The [beta CLI and GitHub Action](README.md#getting-started) manage the lifecycle of contracts in a single repository or monorepo.

- **Define and check contracts.** Lint OpenAPI 3.0 and 3.1 documents and JSON Schema files for events, messages and other data. Compare each named contract with its own accepted snapshot in `.contractual/snapshots/`.
- **Verify changes.** Give a developer or coding agent the accepted schema before implementation. Review the proposed change with `contractual diff --format json` and run `contractual breaking` independently in CI. The compatibility check runs without a language model.
- **Version each contract independently.** Record release intent and migration advice in changesets. Preview semantic version bumps and generate changelogs.
- **Automate releases.** The GitHub Action can comment on a change PR, create missing changesets on writable same-repository branches and prepare a separate Version Contracts PR. Merging the version PR can create tags and GitHub Releases with schema files attached.

In the [Orders example](README.md#your-tests-pass-what-about-the-client-that-already-shipped), Contractual can show that a response may now omit `items`. To find out whether Checkout reads that field, inspect its code or tests. To verify what Orders actually returns, test the running service.

## Planned

These capabilities describe what we intend to build. The beta uses local snapshots and GitHub Release attachments.

### Publish and retrieve versioned schemas

Start with **GitHub Packages** as the first registry adapter for OpenAPI and JSON Schema. Teams should be able to review a release plan for several contracts, version each independently and publish the approved artifacts together. Support first publication, safe retries after partial failures and detection of different contents for an existing version.

Provide CLI commands and programmatic APIs to discover, inspect, compare and retrieve contracts. Resolve version ranges and support explicit prerelease selection. Keep contract identity and comparison rules consistent while each adapter handles its registry's package format, credentials and transport.

### Track producer and consumer dependencies

Let services declare which contracts they provide and consume, within a monorepo or across repositories. Record which versions a consumer accepts and which artifact it selected. A developer, a coding agent and CI should be able to retrieve identical schema content. The [file format](#dependency-manifests-and-lockfiles) is still open for discussion.

### Report potential impact in producer pull requests

An installable **Contractual GitHub App** would use access to selected repositories to connect producers with declared consumers. Where a resolved version is available, compare a proposed change against that version as well as the producer's own baseline.

**Illustrative future comment on an Orders PR**

> Checkout depends on Orders `1.4.2`. That version guarantees `items` in the `201` response to `POST /orders`. The proposed change would allow the field to be omitted. Check how Checkout handles a missing list before rolling out the change.
>
> This finding comes from the dependency declaration, the resolved schema and the diff. Checkout's tests have not run.

Report inaccessible repositories and missing dependency information. Distinguish a declared dependency from verified field usage or a failing test. Make the findings available in machine-readable reports, notify consumers of releases and document the workflow in an example organization.

### Retrieve versioned context for coding agents

Before implementation, let an agent retrieve a consumer's selected contract and the relevant operations. During review, supply the proposed diff, the source versions and the evidence linking each consumer. An agent can explain risks, suggest a migration and propose tests. CI should be able to repeat the same comparison independently.

## Exploring

These are design options. The names, interfaces and release dates are undecided.

### Dependency manifests and lockfiles

One proposal would use two files to make a consumer's choice reproducible.

| Proposed file | Question it answers | Example |
| --- | --- | --- |
| A manifest, possibly `contractual.json` | What does this service provide or depend on? | Checkout accepts Orders `^1.4.0`. |
| A lockfile | Which artifact did the consumer resolve? | Orders `1.4.2` from a specific registry, with a content digest. |

A lockfile would pin the schema used for verification. A remote service can still change independently. The beta uses `contractual.yaml` and `.contractual/`. No configuration migration is required.

### Dependabot-style contract upgrade PRs

After publication, an automated PR in Checkout could include the proposed contract update, schema diff, migration guidance and results from Checkout's own checks.

- For an allowed update from `1.4.2` to `1.5.0`, propose the new resolved version and digest.
- For `2.0.0` outside `^1.4.0`, flag the need for a migration. Any change to the accepted range should be explicit and reviewed.

A producer would still need a rollout plan for clients using the old API.

### Additional registry adapters

Adapters for ecosystems such as Python and Go could let a Go producer, a Python consumer and a TypeScript client retrieve the same schema using their own build tools. The standalone CLI already runs without a language runtime; native distribution becomes available after a release is promoted.

### MCP, agent skills and service discovery

An MCP interface could expose versioned contract context. Onboarding skills could help agents identify services and suggest dependencies from repositories they can access. Reviewers should be able to distinguish inferred relationships from dependencies a team has confirmed.

## Contributing

[Share a use case](https://github.com/contractual-dev/contractual/issues) or read the [contributing guidelines](CONTRIBUTING.md). An anonymized pair of schemas and a small example of how a client uses the changed field are especially useful.
