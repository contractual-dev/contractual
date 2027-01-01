@acceptance @onboarding @cli
Feature: Onboard a repository through project init
  A developer can use one guided session. A skill can supply the same choices
  without a terminal. Both paths review the same changes before writing.

  Rule: Guide the maintainer through the decisions that remain

    @OB70
    Scenario Outline: Start a complete guided session with <entry>
      Given I am in a terminal at the root of a new Orders repository
      And it contains a tracked OpenAPI document, an event schema and an existing export script
      And a compatible Action release is available
      When I run "<entry>"
      Then I can confirm the selected sources, their origin, names, starting versions and service roles
      And I can choose local checks, PR review, proposals or delivery in that session
      When I choose strict PR review alone
      Then a single final preview shows the registrations, initial changesets, caller and permissions
      But I have not been asked about packages or required to run another setup command
      And the export script has not run
      When I accept the preview
      Then I get the reviewed local diff and the checks to run next

      Examples:
        | entry                    |
        | contractual project init |
        | contractual init         |

    @OB71
    Scenario: Revisit an existing workspace with no new documents
      Given every discovered source is already registered and Orders is approved at "2.4.0"
      And I have no review caller and a compatible release is available
      When I run "contractual project init" interactively
      Then I see the existing contracts and can add review without choosing a source again
      When I choose only a read-only PR check
      Then the preview adds only the missing caller
      But it does not reset a version, duplicate a changeset or ask me to confirm existing owners

    @OB72 @workflow
    Scenario: Configure workflows independently after local adoption
      Given two identical initialized checkouts with the same compatible workflow release
      When I choose strict PR review without comments in "contractual project init" in one
      And I choose the same policy in "contractual workflow init" in the other
      Then both previews show identical caller paths, contents, triggers, permissions and prerequisites
      And neither preview proposes changes to contract registrations or history

  Rule: Keep focused commands predictable

    @OB73
    Scenario Outline: Preserve discovery with <count> new candidates
      Given the checkout contains <count> discoverable unregistered documents
      When I run "contractual project init --dry-run --format json" with closed standard input
      Then standard output is a single version "1" discovery report with <count> candidates
      And the report lists no planned files and shows nothing applied
      But no workflow is selected, exporter is run or file is written

      Examples:
        | count |
        | 0     |
        | 2     |

    @OB74
    Scenario Outline: Register an explicit source with <command>
      Given a workspace with a tracked "orders.openapi.yaml" and no GitHub workflows
      When I run "contractual <command> --path orders.openapi.yaml --name orders-api --initial-version 1.0.0 --yes"
      Then Orders is registered once with its initial version intent
      But I see no workflow interview, caller file or new package configuration

      Examples:
        | command      |
        | project init |
        | contract add |

    @OB75
    Scenario: Add a contract from a service directory
      Given I am in an Orders subdirectory of an initialized monorepo
      When I run "contractual contract add" interactively and select the new event
      Then the preview registers it in the existing workspace
      But it offers no repository setup interview and leaves the existing CI policy alone

  Rule: An agent can preview and apply the same decisions without a terminal

    @OB76 @agent
    Scenario: Review the result before authorizing a write
      Given "choices.json" describes confirmed contracts and the requested automation
      And all decisions are settled and the selected workflow release is compatible
      And I keep both plan files in a temporary directory outside the checkout
      When I run "contractual project init --plan choices.json --dry-run --format json"
      Then I receive one machine-readable preview with the choices, revision and relevant input fingerprints
      And it shows the file diffs, permission changes, remaining decisions, blockers and verification steps
      But no application command runs and no checkout file changes
      When I save that preview as "reviewed.json" and separately approve the displayed changes
      And I run "contractual project init --plan reviewed.json --yes --format json"
      Then the CLI recomputes the changes from the choices and applies exactly the matching local diff
      And the report identifies each applied path and the outstanding checks
      But it does not commit, run an exporter or contact a remote writer

    @OB77
    Scenario Outline: Stop before writing when <condition>
      Given I am running without a terminal in CI
      When I request plan-based setup and <condition>
      Then one JSON report identifies <reason> and the next corrective action
      And the process exits unsuccessfully without a prompt, script execution or partial write

      Examples:
        | condition                                        | reason                          |
        | the plan version is unsupported                  | the supported version           |
        | a choice contains an unknown field               | the offending field             |
        | I also supply a registration flag such as --path | conflicting inputs              |
        | I supply a project plan to contract add          | the unsupported option          |
        | I request application of unreviewed choices      | a required preview              |
        | I request application without --yes              | missing confirmation            |
        | I edit a proposed file diff before applying      | a mismatch with computed output |
        | a requested workflow is blocked                  | the unmet prerequisite          |

    @OB78 @agent
    Scenario: Resolve a blocked preview explicitly
      Given I have chosen two valid contracts and PR review
      And the selected release lacks the requested reusable workflow
      When the skill previews those choices
      Then the command exits unsuccessfully with a single readable JSON preview
      And it identifies the unavailable caller and shows the proposed local changes
      But it cannot apply even the local portion of that plan
      When I explicitly defer GitHub integration and request another preview
      Then the new preview contains the same registrations and no caller or permission changes
      And it awaits my approval before applying

  Rule: Verification reports what was actually checked

    @OB79
    Scenario: Inspect and verify the same workspace offline
      Given an initialized workspace with a valid generated API and a configured PR caller
      And I have no GitHub connection and have not authorized running the exporter
      When I run "contractual project status --format json"
      Then I receive the existing offline inventory
      When I run "contractual project verify --format json"
      Then I see the local source, reference and caller checks that passed
      And generation freshness and hosted execution are explicitly unchecked
      But neither command runs application code, requests credentials or changes files

    @OB80
    Scenario: A failed reference check has a repair path
      Given Orders references a missing local "models/Item.yaml"
      When I run "contractual project verify --format json"
      Then verification exits unsuccessfully and names the referring document and missing path
      And it reports which checks could not run
      But it does not regenerate the document or repair the workspace
