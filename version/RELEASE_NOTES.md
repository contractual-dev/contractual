# Contractual 0.3.0

Keep your OpenAPI and JSON Schema files where they are. Contractual now tracks each contract’s version and changelog independently, compares edits with the last approval in Git, and lets consumers check an upgrade before installing it.

## Upgrading from Node.js or snapshots

**Coming from `@contractual/cli` on npm?** Contractual moved from TypeScript to a standalone Go binary in [0.2.0-beta.0](https://github.com/contractual-dev/contractual/releases/tag/v0.2.0-beta.0). Choose the macOS, Linux or Windows archive for AMD64 or ARM64, verify it against `checksums.txt`, then run `contractual --version`. The binary runs without Node.js or Go. You can still use npm to distribute contracts.

**Breaking setup change.** `contractual init` now uses the same in-place setup as `contractual project init`. The old snapshot initializer, its flags and list-based registration are gone. Existing snapshot projects need manual re-registration. There is no automatic conversion. [Upgrade details](https://github.com/contractual-dev/contractual/pull/144)

## Start with a schema you already have

With the released binary on your PATH, create a temporary directory and set `demo` to its absolute path. Start with the [Orders example](https://github.com/contractual-dev/contractual/blob/a174851e2a04825967c2668956761393da9757f5/README.md#create-an-orders-repository) or your own tracked schema. Preview discovery without writing files, then register Orders at its current version.

```sh
contractual project init --dry-run --format json
contractual project init --path orders.openapi.yaml --name orders-api --initial-version 1.0.0 --yes
contractual project status
```

Use `contractual contract add` for the next schema. Discovery includes tracked files even if a later ignore rule matches them. Registration flags ignored, untracked references that would leave a fresh clone incomplete.

Commit the registration and approve the initial changeset. The first approval keeps Orders at **1.0.0**. OpenAPI’s `info.version` stays independent unless you enable synchronization.

## See what could break a client

Suppose the `201` response to `POST /orders` changes by one line.

```diff
- required: [id, items]
+ required: [id]
```

Lint still passes, but a checkout client calling `order.items.length` can now fail. For the OpenAPI 3.1 example, `contractual contract diff orders-api` can show exactly how.

```json
{"id":"example"}
```

Contractual checks that the proposed schema accepts this object and the previous one rejects it solely because `items` is missing. If it cannot prove the omission, or HTTP forbids a response body, it reports the edit without an example. [How examples are verified](https://github.com/contractual-dev/contractual/pull/163)

- **Each media type gets its own comparison.** Replacing JSON with XML or breaking only a vendor JSON response now triggers a major recommendation. Adding a format while keeping the existing choices available is additive. Reordering them has no effect. [#156](https://github.com/contractual-dev/contractual/pull/156)
- **Findings point to the original source.** Follow local references to the file and revision that contain the change. Removed fields point to the earlier revision. [#162](https://github.com/contractual-dev/contractual/pull/162)
- **Use `contractual contract breaking orders-api` in CI.** A completed diff exits 0 even when it finds a break. The breaking check exits 1 for incompatibility and 2 if the comparison cannot complete.

## Approve only the contracts that changed

Record the impact on clients alongside the proposed version change.

```sh
contractual changeset add --contract orders-api --bump major --message "Orders may omit items. Check for the field before reading its length."
contractual changeset plan
```

The plan proposes **1.0.0 → 2.0.0** for Orders. If Payments also changed but has no changeset, the plan lists it as unchecked. Strict PR review catches the missing changeset and reports compatibility separately. Recording a major bump for Orders still leaves the change classified as breaking.

`contractual changeset apply` prepares the versions, changelogs and release record. The baseline advances when the proposal lands on the authorized branch. Reviewers can see both the change introduced by the PR and the cumulative change since approval.

## Give coding agents the reviewed schema

Pass the full approval SHA as `$approved` to retrieve the file even after the working copy changes.

```sh
contractual contract context orders-api --commit "$approved" --file orders.openapi.yaml --format json
```

Share the payload digest from the report with a teammate or coding agent. They can repeat the command with `--digest <sha256>` to reject a different payload.

## Share and consume contracts

Keep approvals entirely in Git or opt individual contracts into npm packaging. `contractual package export orders-api --output ./orders-preview` creates a self-contained preview with the original files, local references, a generated README and integrity hashes. A preview carries no approval.

**Producers** can run `contractual release plan <release-id>` and retry the same approval after an interruption. Contractual verifies existing packages, skips matches and flags conflicts. Use `contractual release verify <archive.tgz>` in a producer checkout to check an archive offline against its approval.

**Consumers** can compare published versions without installing either one. For a direct dependency, `--locked` checks the registry version, archive URL and integrity against `package-lock.json` v2 or v3. Keep using npm for installs and updates.

```sh
contractual registry diff @acme/orders-api --from 1.0.0 --to 2.0.0
contractual registry inspect @acme/orders-api --locked
```

**Registry support.** GitHub Packages supports direct reads by package name and version. Registry listing is unavailable there. Local publication requires npm, and first publication through the CLI is limited to a supported, authenticated loopback registry. Publishing to GitHub Packages and attaching archives to GitHub Releases depend on the separate [Contractual Action update](https://github.com/contractual-dev/action/pull/21).

[Try the Orders walkthrough](https://github.com/contractual-dev/contractual/blob/a174851e2a04825967c2668956761393da9757f5/README.md#create-an-orders-repository) · [Registry guide and limits](https://github.com/contractual-dev/contractual/blob/a174851e2a04825967c2668956761393da9757f5/internal/registry/README.md) · [Changes since 0.2.0-beta.0](https://github.com/contractual-dev/contractual/compare/v0.2.0-beta.0...a174851e2a04825967c2668956761393da9757f5)


## Changes

- ci: pull the pinned Verdaccio image before release acceptance (#166) (a174851)
- fix: bump golang.org/x/sys from 0.47.0 to 0.51.0 (#164) (e75c3a3)
- fix: bump github.com/bmatcuk/doublestar/v4 from 4.10.7 to 4.10.9 (#165) (aea86b8)
- feat(cli): explain OpenAPI response changes with verified examples (#163) (53de121)
- fix(cli): resolve diagnostics against the original source and revision (#162) (f283352)
- fix(*): bump @playwright/test from 1.61.1 to 1.66.1 in the development group across 1 directory (#159) (ef31a3c)
- fix(*): bump @cucumber/messages from 32.3.1 to 35.0.0 (#161) (64893e0)
- fix(*): bump @cucumber/gherkin from 39.1.0 to 43.1.2 (#160) (43c4b1e)
- test(cli): audit inherited assertions and restore workspace checks (#158) (29e509e)
- test: verify registry observations for lost upload responses (#157) (639f447)
- fix(cli): compare each OpenAPI representation and locate its evidence (#156) (fd77073)
- fix(cli): explain workspace commands and partial plan coverage (#155) (b8d1046)
- fix(cli): keep ignored sources out of in-place registration (#154) (e644602)
- docs: verify Orders from a clean clone through two approvals (#153) (3d56f28)
- test(cli): preserve source bytes across Git line ending settings (#151) (36c4c85)
- test(cli): restore human contract list filtering coverage (#150) (77e7758)
- fix: bind native packaging to the triggering commit (#149) (ee5173e)
- fix(cli): escape quoted values in contract diagnostics (#148) (853589a)
- feat(cli): complete workspace, approval and npm workflows and run all acceptance projects (#144) (73d5d01)
- docs: explain how maintainers and agents build contractual [skip ci] (#122) (e98cdd1)

[Full changelog](https://github.com/contractual-dev/contractual/compare/v0.2.0-beta.0...a174851e2a04825967c2668956761393da9757f5)
