@acceptance @cli @J2
Feature: Review the formats returned by POST /orders
  Checkout requests application/json. A second client uses application/vnd.orders+json.
  Adding a choice preserves existing clients. Removing a choice breaks its callers
  even when another format offers the same fields.

  Scenario Outline: Check a proposal to <edit>
    Given the first approval of Orders 1.0.0 offers <formats> for the 201 response
    When a developer opens a PR to <edit> without a changeset
    Then Orders passes lint
    And the diff against the approval suggests <bump> and the breaking check exits <exit>
    And strict review reports <bump> for both the PR and the proposed merge against 1.0.0
    And the findings identify the affected format in the committed files
    And the review reports <intent> independently of the compatibility gate

    Examples:
      | formats                  | edit                                     | bump  | exit | intent         |
      | JSON                     | replace JSON with XML                    | major | 1    | missing-intent |
      | JSON                     | remove all response content              | major | 1    | missing-intent |
      | JSON and vendor JSON     | allow missing items in vendor JSON       | major | 1    | missing-intent |
      | JSON and vendor JSON     | reorder the two formats                  | none  | 0    | unchanged      |
      | JSON                     | offer vendor JSON alongside JSON         | minor | 0    | missing-intent |
      | JSON                     | allow missing items in JSON              | major | 1    | missing-intent |
      | a referenced JSON schema | allow missing items in the shared schema | major | 1    | missing-intent |

  Scenario: Do not blame an additive PR for an earlier removal
    Given the first approval of Orders 1.0.0 offers JSON for the 201 response
    And the target branch has already replaced JSON with XML
    When a developer adds vendor JSON alongside XML in a new PR
    Then strict review finds only an additive change in this PR
    But the proposed merge still loses JSON compared with the approval
    And the missing major changeset does not turn this PR into a breaking change
