# Inherited regression audit · #107

[The assertion ledger](assertions.csv) compares [the original native suite at d1f5ae1](https://github.com/contractual-dev/contractual/tree/d1f5ae165a6a505984f0994821e2e775a26a3a72/tests/e2e) with [the Playwright suite at fd77073](https://github.com/contractual-dev/contractual/tree/fd7707355447e9a72ac2ae27a957f578d81088a6/acceptance). **Nine assertion rows had a gap at fd77073.** The repairs below came later. All CSV locations and counts refer to those two fixed revisions.

## Start with status

Keep all six legacy [status scenarios](https://github.com/contractual-dev/contractual/blob/fd7707355447e9a72ac2ae27a957f578d81088a6/acceptance/features/workspace-version-status.feature). They invoke the native `contractual status` command against legacy configuration and version history. All 23 observations survive in [workspace-version-status.spec.ts](https://github.com/contractual-dev/contractual/blob/fd7707355447e9a72ac2ae27a957f578d81088a6/acceptance/regression/workspace-version-status.spec.ts) and its exit helpers. Each row below includes the exit code.

| ID | Checks | Other observations | Spec lines |
| --- | ---: | --- | --- |
| R06-01 | 5 | Both names and both recorded versions | 48–64 |
| R06-02 | 5 | Pending status, filename, affected contract and minor intent | 66–89 |
| R06-03 | 5 | Both projected versions and major and patch labels | 120–147 |
| R06-04 | 3 | Unreleased fallback and no pending changesets | 27–46 |
| R06-05 | 3 | Two proposals and the highest resulting bump | 91–118 |
| R06-06 | 2 | Configuration or initialization hint | 13–25 |

In an isolated run, changing one status observation per scenario at a time produced 6, 6, 5, 3 and 3 failures over five passes. Each of the 23 changes was detected. Swapping the two recorded versions **survived R06-01**. The assertions checked token presence. At the audited revision R06-03 also checked both projections and bump labels without tying them to a contract.

[C02](https://github.com/contractual-dev/contractual/blob/fd7707355447e9a72ac2ae27a957f578d81088a6/acceptance/features/project-status.feature) checks `contractual project status` offline. It covers an uninstalled external dependency, an unresolved local name and a configuration-free workspace with and without per-contract `version.json`. It verifies network and checkout effects. It replaces none of the history and projection checks. The Linux project-status run passed all 19 examples across the project, including the three C02 scenarios.

## Reconcile the counts

- The [baseline job](https://github.com/contractual-dev/contractual/actions/runs/51012161375/job/157490913787) and a replay of the 69 preserved inputs establish 27 inherited files and 362 cases. 361 passed. R02-03 was skipped. The 99 Vitest units ran separately and are outside this ledger.
- The original TypeScript contains 880 `expect` sites. Expanding the four `test.each` tables adds 49 rows in R13C and 13 in R22A, yielding **942 rows**. Use the original file and line plus the example line as the key. Two rows belong to the skipped case. The guard column identifies 25 loop or conditional rows and two more behind a possible early return. A passing case does not prove that every row ran.
- At fd77073, 358 regression examples passed. They carry 391 inherited tag occurrences covering 362 distinct IDs. R01 and R19 share ten setup examples for fourteen IDs. Outlines also repeat tags across inputs. R02-03 now runs. Four additional compatibility examples passed separately and contribute no inherited IDs.
- We compared original expressions and inputs with the current checks. An isolated run traced Playwright assertions to their actual helper, scenario and example, then a second extraction checked all 942 original case and line pairs. The CSV's inherited tag points to the feature. The owner points to the assertion, which can live in a different scenario or an in-process Go test. Bracketed lines in titles identify current example rows.

| Original boundary | Cases | Rows | Evidence |
| --- | ---: | ---: | --- |
| Native CLI | 225 | 714 | Real processes and filesystem effects. The baseline recorded 246 invocations across the executed suite. |
| Input reread after CLI | Included above | 29 | The input survived. This alone cannot prove the product interpreted an option. |
| Native test bridge | 133 | 190 | Nine Go operations accessed through adapters. Includes path and file checks. |
| Workflow YAML | 2 | 7 | Static policy checks in R22A-15 and R22A-16. No hosted workflow execution. |
| Fixture YAML | 2 | 2 | R13C-29 and R13C-30 only parse authored examples. |

R12E-21 checks three successful sequential commands. Its original synchronous calls were evaluated before their promises settled. Neither version demonstrates concurrent execution.

## Review changed expectations

The ledger classifies 816 retained observations, 44 combined into shared matchers, nine strengthened, four moved to workspace or Go checks, two reactivated and two limited to fixtures. Three corrected observations in R11O-02 and R11O-03 allow narrower responses and flag wider ones. The 53 revised rows include explicit selection, initial versions, retired flags, source preservation and per-contract metadata. These replace former behavior such as creating a snapshot or changing a source on registration.

Filter **Disposition** for **Gap** to see nine rows across seven cases. The nearest check documents where coverage stopped. A proposed control is an unrun challenge. Detected controls failed the challenged test. Surviving controls exposed missing checks in the subprocess suite.

| Case | What fd77073 missed |
| --- | --- |
| R01-04 | Re-registration failed and preserved bytes, but the test accepted an unrelated reason. |
| R18-01 | Erasing successful registration output still passed. |
| R18-03 | Malformed input exercised a different path from forcing a type with `--type`. |
| R18-05 | Both old assertions concerned a fresh directory. The tagged example already had a workspace. |
| R18-06 | Another source with the same name failed. Exit 19 and an unrelated reason still passed. The Go duplicate-source test exercises an earlier guard. |
| R18-10 | The error matcher could accept the filename `contractual.yaml` by itself. |
| R19-01 | Setup stored the supplied version without checking its display. |

R18-09 also lost process-level evidence. Returning 19 with valid unfiltered JSON survived Playwright. [The Go report test](https://github.com/contractual-dev/contractual/blob/fd7707355447e9a72ac2ae27a957f578d81088a6/packages/cli/report_test.go#L42) checks exit zero in process, so the ledger marks this assertion moved. R18-07 now checks contract type in JSON. Terminal rows display the version and delivery mode.

For R18-05, run these in order in a fresh disposable directory with the fd77073 binary.

```sh
contractual contract add --name test --type json-schema --path test.json -y
contractual contract add --name test --path test.json --initial-version 1.0.0 -y
printf '%s\n' '{"type":"object"}' > test.json
contractual contract add --name test --path test.json --initial-version 1.0.0 -y
```

The original invocation exits 1 at option parsing. With supported flags the missing source causes exit 1. After creating that file the same command succeeds without a separate initialization step. Restoring the old initialization error would encode the wrong requirement.

## Corrective coverage after fd77073

The R06-03 control uses the real `contractual status` output. In a disposable checkout, swap only the projected versions in the two contract rows. In a separate run, swap only the parenthesized bump labels. Keep the pending changeset text intact. At `deeb124d` both substitutions passed all 28 focused examples. The revised assertions check the current version, next version and bump under each contract name. All six unmodified status examples passed. Each substitution now fails R06-03 alone. Swapping recorded versions still fails R06-01 alone.

The accompanying [initialization](../features/workspace-initialization.feature), [status](../features/workspace-version-status.feature) and [registration](../features/workspace-contracts.feature) scenarios check version announcements, paired status values, specific failure reasons and exits, first registration after a missing source, and filtered and unfiltered JSON exits. These scenarios retain the current command syntax and explicitly test rejection of retired options.

The targeted run passed 28 examples. An independent launcher then passed 17 unmodified controls and challenged outputs from the same native binary one change at a time. Swapping recorded versions failed one example, replacing the registration confirmation failed four, and returning 19 with valid list JSON failed three. Replacing errors with only a configuration filename failed ten, changing failure code 1 to 19 failed ten, and forcing successful first registration to fail caught one. The counts overlap across challenges.
