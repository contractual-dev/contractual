@acceptance @integration
Feature: Hand an approved release from the Release workflow to Publish
  The Action consumes event, tag, Git approval and permission facts in memory.
  Actual ref operations belong to G4. Hosted triggers and permission enforcement require separate evidence.

  @W4
  Scenario: Open and refresh a single proposal before approval
    Given the authorized branch advances with pending contract changes
    When release prepares a Version Contracts PR and then receives an amended proposal
    Then the second proposal updates the existing PR and exposes its version-pr-url
    And no changeset is generated recursively for the version PR's release metadata
    And an open PR cannot supply a final release ID or authorize publication

  @W4
  Scenario: Organization policy denies automatic PR creation
    Given a release proposal is ready for review
    When the supplied GitHub response denies PR creation
    Then the Action reports the denial and preserves the review requirement
    And it requests no direct merge, tag or upload

  @W4
  Scenario: Carry only verified source associations into the review
    Given two verified landed PRs contributed to Payments including an amendment
    And an additional suggested association is uncertain and Orders has no PR
    When the Action supplies source information for the proposal
    Then Payments has both verified PR references with their full landed commit IDs
    And the uncertain association is omitted and Orders remains eligible for review

  @W4
  Scenario: The authorized merge fixes the identity
    Given the trusted approval commit starts with a83f912 and the reviewed words are brave-silver-ocean
    And the release policy enables a group tag
    When release recognizes the introduction of the approved record
    Then release-id is "a83f912-brave-silver-ocean"
    And release requests creation or verification of that group tag at the full approval SHA
    And release requests no package upload
    # The exact event that sets release-created remains open.

  @W4
  Scenario Outline: A report alone cannot establish Git approval
    Given the supplied report is "<condition>" and the requested approval is unverified
    When the Action considers a protected operation
    Then it refuses to authorize a tag or delivery from the report
    Examples:
      | condition                    |
      | forged by an untrusted PR    |
      | stale after a newer revision |

  @W5
  Scenario: A group tag selects one approved release
    Given several approvals are outstanding on the trusted branch
    When the supplied Publish workflow receives a valid group tag push
    Then it selects only the matching approval and verifies its full commit and tag policy

  @W5
  Scenario Outline: A targeted dispatch identifies exactly one approval
    Given a trusted workflow requests "<trigger>"
    When Publish receives a matching release-id and full approval-sha
    Then only that verified approval is selected
    Examples:
      | trigger                                      |
      | a manual retry of a tagless release           |
      | an explicit dispatch after a suppressed tag push |

  @W5
  Scenario Outline: Ambiguous or unrelated input cannot trigger a broad publish
    Given a Publish invocation with "<selection>"
    When the Action selects work
    Then it selects no approval and requests no upload
    Examples:
      | selection                                         |
      | an unrelated tag                                  |
      | no selection                                      |
      | only an approval SHA                              |
      | a tagless release ID without an approval SHA      |
      | a suppressed-push dispatch with a short SHA       |
      | a release ID paired with a different approval SHA |
      | an automatic request for all-pending              |

  @W5
  Scenario: Explicit manual recovery examines each pending approval
    Given an authorized maintainer manually chooses all-pending
    And the supplied branch history contains two unresolved approvals and a completed one
    When the Action reconciles the selected approvals
    Then each unresolved approval requires its own verification
    And the report separates their outcomes and requests no repeat of completed work
