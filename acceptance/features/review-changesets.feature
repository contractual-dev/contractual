@acceptance @cli @J2
Feature: Record and apply an independent version for each affected contract

  Background:
    Given Payments is at 2.4.0, Orders is at 1.8.2 and Inventory is unchanged
    And the current approval and all repository files have been recorded independently

  Rule: Only a known contract can receive a changeset

    @C10
    Example: Reject an unknown target before recording intent
      Given no local contract is named refunds-api
      When I request a changeset for refunds-api
      Then the CLI identifies the unknown contract and fails without editing any file or ref

  Rule: A proposal becomes the baseline only after approval on main

    @C10 @C11 @C12
    Scenario: Prepare a breaking change and a documentation fix together
      Given a Payments route was removed and only the distributed Orders guide changed
      And both have npm manifests and only Payments synchronizes its OpenAPI version
      When I use "contractual changeset add" to request a major for Payments and a patch for Orders
      Then both requests and their reasons are recorded in .contractual/changesets/
      And the approved history and versions are unchanged
      When I run "contractual changeset plan" twice without registry access
      Then both previews show Payments 3.0.0 and Orders 1.8.3
      And neither preview changes any file or Git ref
      When I run "contractual changeset apply"
      Then each affected version.json and npm manifest matches its own proposed version
      And Payments' OpenAPI version becomes 3.0.0 while the Orders document stays unchanged
      And each affected changelog records its own change and the applied changesets are consumed
      But Inventory is unchanged
      And one proposal replaces .contractual/release.json with both members and their versions
      * it records the consumed changesets, producer, reviewed paths, digests, package names and destinations
      * it carries the three review words without claiming a future approval commit
      * no credentials or live delivery results appear in the proposal
      And application creates no approval, release tag or registry write

    @C07 @C08 @C12
    Scenario: Approval on main advances the comparison baseline
      Given main has removed GET /legacy-payments with a major changeset for Payments
      And I start a version proposal branch from main
      When I run "contractual changeset apply"
      And I commit the Payments 3.0.0 proposal on that branch
      And I run "contractual contract diff" for Payments
      Then the report identifies the removed route as breaking without failing the gate
      And the comparison still uses the approval for Payments 2.4.0
      When I run "contractual contract breaking" for Payments
      Then the command fails the compatibility policy for the removed route
      When I land the unchanged proposal on main
      And I run "contractual contract diff" for Payments
      Then the comparison uses the new approval for Payments 3.0.0 and reports no changes

  Rule: Apply checks the current files and requests again

    @C11 @C12
    Scenario: An earlier preview cannot authorize an outdated bump
      Given Payments has a new endpoint and a minor request
      When I save its version preview
      And I revert that endpoint and withdraw the minor request
      And I retain only a packaged documentation fix with a patch request
      And I apply the current changesets
      Then the recorded Payments version and proposal use 2.4.1
      And the changelog includes the fix and omits the withdrawn endpoint

    @C11 @C12
    Scenario: A route removal after a valid preview blocks both version updates
      Given Payments has a new endpoint and a minor request
      And the distributed Orders guide has a patch request
      When I save the valid preview for Payments 2.5.0 and Orders 1.8.3
      And I remove GET /legacy-payments without changing either request
      And I run "contractual changeset apply"
      Then the command fails and stderr explains why Payments requires a major bump
      But all pending entries, versions, manifests, changelogs, approvals and the proposal are unchanged

  Rule: Invalid intent or metadata leaves the workspace untouched

    @C11
    Scenario: Explain insufficient intent without consuming it
      Given Payments has lost a route and has only a minor request
      When I run "contractual changeset plan --format json"
      Then the command fails and stderr explains why Payments requires a major bump
      And the whole stdout parses as one versioned plan reporting insufficient coverage
      And there is no prompt, spinner or repository change

    @C12
    Scenario: A managed mismatch blocks application before any edits
      Given Payments has a valid request but its npm manifest says 2.3.0
      When I run "contractual changeset apply"
      Then the command fails and explains how to repair the version mismatch
      But all pending entries, versions, manifests, changelogs, approvals and the proposal are unchanged
