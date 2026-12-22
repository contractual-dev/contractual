@integration
Feature: Give reviewers an accurate check for the current PR head
  All event, permission and CLI results are supplied in memory.
  Observe proposed GitHub operations and rendered evidence without making API calls.

  @W1
  Scenario: Repair missing intent without losing the cumulative breaking finding
    Given Acme uses the new pr-check template with auto-changeset explicitly false
    And the checker may update comments on PR #482
    And an earlier major changeset covers the legacy route deletion but omits the new GET /refunds
    When the result for head 6da20bc reports missing intent for refunds
    Then the check fails and proposes one comment explaining how to add or amend a changeset
    And it requests no branch write and sets changeset-created to false
    When the author adds the missing intent at head 9bc61de and all gates pass
    Then the same comment is updated with the passing result and the earlier cumulative break
    And a delayed failure for 6da20bc cannot overwrite the newer result

  @W1
  Scenario: Automatic changeset creation preserves compatibility
    Given a trusted same-repository feature PR is eligible for automatic changesets
    And its workflow omits auto-changeset and permits branch writes
    When an automatic changeset commit succeeds
    Then changeset-created is true
    And the result for the previous head cannot clear the new head
    And a fresh check is required for the actual commit

  @W1
  Scenario: A newer PR head invalidates a proposed automatic commit
    Given the automatic changeset was prepared for head 6da20bc
    When the trusted PR now points at 9bc61de
    Then no branch write is requested against the newer head from the stale result
    And that result cannot be reported as a new changeset

  @W1
  Scenario: A PR no longer touches a contract
    Given an authorized PR check receives a result with no relevant changes
    When the Action prepares feedback
    Then has-changes is false
    And an existing comment is refreshed to clear stale findings
    But no comment is created for an unrelated PR that has never received one

  @W1
  Scenario Outline: Project loading failures also block the Action
    Given the CLI project check reports "<failure>"
    When the Action evaluates the result for the current revision
    Then it fails the check and preserves the diagnostic and "<remedy>" in the report
    And it requests no automatic repair or publication
    Examples:
      | failure                                      | remedy                              |
      | Checkout consumes the unknown local orders-api | resolve the local declaration       |
      | Payments package version differs from its authority | explicitly synchronize Payments |

  @W2
  Scenario: A fork can fail a check without protected writes
    Given an untrusted fork proposes a breaking change and requests automatic changesets
    And the event grants no write permissions
    When the Action receives a blocking result
    Then the check fails and prepares the permitted summary and report
    And it requests no branch, comment or package writes
    And no untrusted project code is scheduled with publishing authority

  @W2
  Scenario: Group shared locations and link the exact old and new revisions
    Given a new blocking change to amount at one changed line affects GET /payments and GET /refunds
    And another finding deletes an operation and an earlier change predates the PR
    When the Action renders the check with all four comparison revisions
    Then one annotation groups the shared line and the report lists both affected operations
    And only new blocking findings on changed lines receive annotations
    And the comment distinguishes merge base to head from last approval to proposed merge
    And displayed short revisions link to exact lines using full commit IDs
    And the deleted operation links to its previous revision

  @W3
  Scenario Outline: Keep the PR breaking gate separate from cumulative coverage
    Given fail-on-breaking is enabled and the G6 result has changes and sufficient intent
    And the PR verdict is "<pr>" and the cumulative verdict is "<total>"
    When the Action translates the CLI result
    Then has-changes is true and has-pr-breaking is "<pr>"
    And has-breaking is "<total>" and the check "<outcome>"
    Examples:
      | pr    | total | outcome |
      | false | true  | passes  |
      | true  | false | fails   |

  @W3
  Scenario Outline: An unresolved schema reference cannot yield a clean comparison
    Given the CLI cannot complete the "<scope>" comparison because Currency is missing
    And the other comparison has a known verdict
    When the Action prepares its outputs
    Then the check fails and leaves "<output>" unset
    And the other verdict remains visible with the failing file, location and reference chain
    Examples:
      | scope      | output          |
      | PR         | has-pr-breaking |
      | cumulative | has-breaking    |
