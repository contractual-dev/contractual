# How We Build Contractual

AI coding agents help us move quickly by implementing features, writing tests and reviewing changes in parallel. Maintainers decide what to build, review the verification cases and authorize releases. **We’re responsible for the software we ship, including the bugs.**

## How we design a change

For the next beta, we worked through 126 product questions and 33 decisions about verification before starting the first acceptance PR. The most useful question came up repeatedly. **How could a test pass while Contractual still gave the wrong advice?**

Take [the recovery case](https://github.com/contractual-dev/contractual/issues/114). A package upload times out. Should Contractual try again?

- If the registry stored the package and the reply was lost, another upload is a mistake.
- If the request never arrived and we can confirm the version is absent, a retry should upload it once.
- If the caller lacks permission to tell which happened, the result is still unknown.

Checking the final package alone can miss a duplicate upload that the registry rejected. That’s why the [verification plan](https://github.com/contractual-dev/contractual/issues/109) calls for counting attempted writes separately from accepted writes.

## What we checked during the Go rewrite

Our goal was to preserve existing CLI behavior while moving from TypeScript to a standalone Go binary. One manual review concerned a test that imported the old npm packages. A maintainer checked what it exercised and asked us to retire it along with that distribution path. We kept the TypeScript tests for supported behavior. During the rewrite, the [test harness](test-harness/README.md) checked their inputs before and after each run against Go.

Removing a schema’s only type restriction allows more values. The Go checker initially classified that change as narrowing the type and could recommend a major version bump. [An agent flagged the error](https://github.com/contractual-dev/contractual/pull/99#discussion_r5005499012), and we fixed it before merge.

The [post-merge CI run](https://github.com/contractual-dev/contractual/actions/runs/51012161375) verified 69 unchanged test inputs. The retained suites recorded 99 unit passes, 361 end-to-end passes and one pre-existing skip. CI also exercised six platform archives and four Homebrew installation paths. [The rewrite PR](https://github.com/contractual-dev/contractual/pull/99) records automated review. It has no recorded approval from an independent human reviewer.

## How we review new work

For the next beta, we’re [starting with acceptance tests](https://github.com/contractual-dev/contractual/pull/120). One agent writes the case, another challenges the assumptions and a third audits the evidence. Our first local check gave `project status` a valid project and one with an unknown contract reference. Both failed because the CLI didn’t recognize `project`. That established a gap in the command set. Validation was still untested.

We ask [contributors](CONTRIBUTING.md) to distinguish manual checks, automated tests and agent reviews, and to flag gaps. Our [release process](version/RELEASING.md) separates version review, signing and publication.

## If you rely on Contractual in production

Pin the version you use. Before upgrading, try a known compatible change and a known breaking change from your own project. Where a client depends on a particular response, run that client against the example too.

If Contractual gets a result wrong, [open an issue](https://github.com/contractual-dev/contractual/issues/new) with the version, a minimal sanitized example and the expected and actual results. We’re responsible for investigating reports and adding regression coverage when we fix a bug. Please [report vulnerabilities privately](SECURITY.md).
