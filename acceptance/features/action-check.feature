@acceptance @integration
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
    And the checked head 6da20bc adds GET /refunds without a changeset describing the addition
    When the Action receives this structural change
    Then it verifies that the PR still points at the full checked commit
    And it requests one changeset commit for GET /refunds against that exact head
    When the requested commit succeeds and advances the PR to 9bc61de
    Then changeset-created is true and source-sha identifies the original full checked commit
    And the previous check cannot clear 9bc61de without a fresh check of that commit

  @W1
  Scenario: Packaging-only changes require developer intent
    Given a trusted feature PR permits automatic changeset commits
    And only the Payments package metadata changed with no changeset
    When the Action receives the packaging change
    Then the check fails and asks the developer for a patch changeset
    And it requests no automatic changeset or branch write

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
  Scenario Outline: Disabling the breaking gate preserves the cumulative minimum
    Given fail-on-breaking is disabled and the PR and cumulative comparisons both report a breaking change
    And the cumulative minimum is major and the PR supplies a "<bump>" changeset
    When the Action evaluates the changeset
    Then has-pr-breaking is true and has-breaking is true
    And the check "<outcome>"
    Examples:
      | bump  | outcome                                 |
      | major | passes                                  |
      | minor | fails for insufficient version coverage |

  @W3
  Scenario: Obtain missing comparison history when permitted
    Given the last approval commit is missing from the checkout and history retrieval is allowed
    And the PR supplies a major changeset
    When the Action receives the incomplete comparison
    Then it requests the missing approval history
    When retrieval succeeds and the repeated comparison finds a compatible PR and a cumulative break
    Then the check passes and has-breaking is true

  @W3
  Scenario: Fail explicitly when missing history cannot be retrieved
    Given the last approval commit is missing from the checkout and history retrieval is denied
    When the Action receives the incomplete comparison
    Then it requests no history fetch
    And the check fails with a history diagnostic and leaves has-breaking unset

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
