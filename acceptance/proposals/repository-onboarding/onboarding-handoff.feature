@acceptance @onboarding
Feature: Prove what a newly onboarded repository can do
  The handoff separates local evidence, GitHub checks and release authority.
  Hosted scenarios run only in separately authorized test repositories.

  Rule: Local verification can finish without remote access

    @OB44 @cli
    Scenario: Another developer can use the reviewed files
      Given the maintainer committed the reviewed setup and selected sources
      When I clone that commit without generated caches or untracked files
      Then project status lists the selected names, versions, providers and declared consumers
      When I run "contractual project verify --format json"
      Then the tracked sources and references pass local verification
      And lint can read every local reference before generation runs
      And context at that commit returns the same payload digest as the original checkout
      When I separately rerun the approved exporter in isolation
      Then the generated files match the tracked set without drift
      But the handoff does not claim GitHub checks passed or a version was approved

    @OB45 @agent
    Scenario: Report partial readiness without hiding the next decision
      Given Orders passed a local check
      And Payments still needs a safe exporter
      And the Action release lacks the selected reusable workflows
      When I ask what is ready
      Then the report separates the following results
        | scope    | evidence                      | next step                       |
        | Orders   | local command and result      | review the registration diff    |
        | Payments | exporter precondition unmet   | approve an offline export route |
        | GitHub   | workflow not available at ref | verify a compatible release     |
      And the report names the inspected revision and the exact paths changed
      But there is no success claim for a check that did not run

  Rule: Generated callers must prove their behavior on GitHub

    Background:
      Given an authorized private producer runs the generated callers from a compatible Action release
      And the producer and consumer start with recorded access settings

    @OB46 @hosted
    Scenario: Register the first contract and stop at the human decision
      Given the Orders registration PR contains the original document and an initial intent for "1.0.0"
      When the generated review runs
      Then the report shows an initial registration without a compatibility verdict
      When the maintainer merges the registration
      Then one Version Contracts PR proposes "1.0.0" and passes independent verification
      And rerunning the proposal workflow retains a single proposal
      But no approval, tag, package or release is created by verification

    @OB47 @hosted
    Scenario: Verify the first real change through the same caller
      Given the maintainer merged the approved Orders proposal with both parents intact
      And both the approval and PR base require "items" in the 201 response to POST /orders
      And the team enabled same-repository comments
      When a PR removes "items" from the required 201 response fields of POST /orders
      Then the check fails for compatibility and missing version intent
      When I add a major changeset
      Then the same comment shows covered intent and a still-failing compatibility check
      When I restore "items", add the tracking path and replace the intent with a minor changeset
      Then the check passes and the same bot comment refers to the repaired head
      And an older attempt cannot replace that result

    @OB48 @hosted
    Scenario Outline: Check <change> with <feedback>
      Given the approval and PR base both require "items" in the Orders response
      And the strict review encounters <change>
      When review runs with <feedback>
      Then the required check reports <verdict>
      And the pull request receives <comments>

      Examples:
        | change                       | feedback          | verdict               | comments   |
        | a covered breaking edit      | comments disabled | compatibility failure | no comment |
        | a covered breaking edit      | a fork head       | compatibility failure | no comment |
        | an uncovered compatible edit | comments disabled | missing intent        | no comment |
        | an incomplete comparison     | comments disabled | comparison failure    | no comment |

    @OB49 @hosted
    Scenario: Advisory mode keeps change intent enforceable
      Given the maintainer chose advisory handling of new breaks
      And the approval and PR base both require "items" in the Orders response
      When the PR makes "items" optional without a changeset
      Then the check fails for missing intent
      When the correct major changeset is added and the comparison is complete
      Then the PR break remains visible without failing the check solely for compatibility

    @OB50 @hosted
    Scenario: Do not deliver a stale proposal
      Given a proposal was verified and its trusted base has since changed
      When the proposal is checked again
      Then verification reports the stale base and requires a refreshed proposal
      But the earlier successful result cannot authorize delivery

    @OB51 @hosted
    Scenario: Finish review-only onboarding without a release
      Given the producer enabled only read-only review
      When its registration is merged
      Then the handoff describes the remaining manual approval step
      But no bot branch, proposal, package, tag or release exists
