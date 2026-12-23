# Contributing to Contractual

All development targets `next`. Contractual has a single root Go module with library packages under `packages/` and the CLI entrypoint under `cmd/contractual/`.

```sh
git fetch origin
git switch -c fix/describe-the-change origin/next
go mod download
go build ./cmd/contractual
```

Use the Go toolchain declared in `go.mod`. Before opening a PR, run:

```sh
go fmt ./...
go mod verify
go vet ./...
go test ./...
go test -race ./...
```

CI runs the Vitest unit tests and Playwright-BDD regressions against the Go CLI and test bridge. Install Node 24 and pnpm 9.15.4 for this test environment.

```sh
pnpm install --frozen-lockfile
pnpm build
pnpm lint
pnpm test
pnpm test:e2e
```

Add or update tests and fixtures alongside the behavior they cover. The [native test harness](test-harness/README.md) compiles the CLI and test bridge and runs the suites in your checkout. The lockfile pins the test dependencies.

CI tests the six native distribution archives and performs Go and test-dependency security checks. Normal CI never publishes or tags. Use existing GitHub Actions and native workflow commands, without a separate scripts folder or custom package-verification action.

## Open a PR to next

In the PR description, explain the behavior you expect and give an example that would expose a regression. Distinguish checks you performed manually from automated tests and agent reviews. Link the relevant results and flag anything you could not verify. See [How We Build Contractual](DEVELOPMENT.md) for examples.

Use a Conventional Commit title: `fix(cli): handle missing snapshots`, `feat(differs.core): classify new constraints`, or `docs: clarify supported formats`. Supported types are `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, and `revert`. Use `!` before the colon for a breaking change.

One approving review, resolved conversations, an up-to-date branch, and passing `CI` and `PR title` checks are required. PRs are squash merged, with the PR title used as the commit subject. The ruleset is managed directly in the repository's GitHub settings; no ruleset JSON file is needed.

Scopes match the logical Go packages: `cli`, `changesets`, `types`, `governance`, `differs.core`, `differs.json-schema`, or `differs.openapi`. Use `*` for changes across packages or omit the scope for repository-wide changes. The semantic PR action enforces this allowlist; update both its workflow configuration and the repository ruleset when adding or renaming a package.

## Release approval

Normal development never publishes packages or creates version tags. Ask Omer before tagging, publishing, changing distribution tags, or dispatching a workflow that performs release operations. See [RELEASING.md](RELEASING.md) for the release procedure and scope.
