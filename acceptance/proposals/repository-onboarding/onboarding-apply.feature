@acceptance @onboarding @cli
Feature: Apply a reviewed repository setup without damaging existing work
  The developer owns the change. Repeating the same setup should be uneventful.

  Background:
    Given a Git checkout with an existing application build and test workflow
    And a staging area and working tree containing unrelated edits

  Rule: Consent applies to a particular plan

    @OB22
    Scenario: Cancel at the final preview
      Given I selected a new event with a tracked export and a review workflow
      When I decline the final preview in "contractual project init"
      Then file contents, modes, untracked files, staged changes and Git refs match the original checkout
      And no workflow, PR, tag, package grant or registry write has been requested

    @OB23
    Scenario Outline: Detect a stale plan when <input> changes
      Given I confirmed a plan for this checkout
      And <input> changed after the preview
      When I apply that plan
      Then the result identifies the changed input and requests a fresh preview
      But applying the plan makes no writes and the intervening edit survives

      Examples:
        | input                         |
        | the selected schema           |
        | a transitive schema reference |
        | the existing CI workflow      |
        | the exporter command          |
        | the checked out Git revision  |
        | the resolved workflow release |

    @OB24
    Scenario: Apply only the approved additions and edits
      Given the plan adds Orders, a generated event and one review caller
      And I have already reviewed and made a separate change to the export script
      When I apply the reviewed plan
      Then the changed paths and file contents match the preview
      And the original staging area, export script edits and application lockfile remain intact
      And each registered source has one starting version and one initial changeset
      But the result is an uncommitted diff with no remote writes

    @OB25
    Scenario: Recover from an interrupted setup
      Given a filesystem failure interrupts setup after the first planned file is written
      When I inspect the incomplete result
      Then the report identifies which outputs exist and which remain outstanding
      And the original application changes remain intact
      When I correct the failure, review the remaining diff and apply again
      Then the resulting files match a single successful application
      And no duplicate workflow or initial changeset exists

  Rule: Adopt incrementally

    @OB26
    Scenario: Extend a monorepo without resetting existing state
      Given Payments is approved at "2.4.0" with existing history
      And Orders has a pending registration at "1.0.0"
      When I apply a plan adding only the OrderCreated event
      Then the Payments files and history are byte-for-byte unchanged
      And the pending Orders source, version and initial intent are preserved
      And the new event appears once under its confirmed provider

    @OB27
    Scenario: Repeat setup with no change
      Given the last confirmed setup is still present and all inputs are unchanged
      When I request the same choices again
      Then the plan contains no file or permission changes
      And no new prompt repeats a settled decision
      And no commit, external write or duplicate registration is proposed

    @OB28
    Scenario: Preserve the user's edits to a previously generated workflow
      Given a maintainer customized the runner and added an unrelated test job
      When I request PR comments on the existing read-only setup
      Then I see a proposed delta for the comment input and its permission
      And both customizations remain present
      And no customized line is replaced without a separate decision
