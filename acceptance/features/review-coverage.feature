@acceptance @integration @I2
Feature: Review the proposed versions using supplied changes and intent

  @G6 @C07 @C08 @C11
  Scenario: A compatible PR follows an earlier breaking change
    Given Payments lost an approved route before this PR
    And this PR adds an optional request field and records its intent
    And a major request for the lost route is pending
    When I evaluate both comparisons with the breaking gate enabled
    Then the merge base to PR head comparison passes the gate
    And the last approval to proposed merge comparison requires a major bump
    And the pending major request covers that minimum

  @G6 @C08 @C11
  Scenario: Removing an unreleased route can still break the PR gate
    Given the target branch added a route since the last approval
    And this PR removes it, restoring the approved schema
    And a major bump was requested
    When I evaluate both comparisons with the breaking gate enabled
    Then the PR comparison fails the gate despite the major request
    And the cumulative schema comparison requires no structural bump

  @G6 @C11
  Scenario: An earlier request cannot explain a new change
    Given Payments already has a pending minor request
    And this PR adds a second endpoint without adding or amending a changeset
    When I check the proposed release
    Then the requested bump is sufficient but this PR lacks intent for Payments
    When the PR amends the earlier entry to cover the second endpoint
    Then coverage passes without a second changeset file

  @G6 @C07 @C11 @DM1 @DM2
  Scenario: A renamed directory starts a new local identity
    Given full history contains an approval for payments-api but none for billing-api
    And the directory changes from payments-api to billing-api with explicit initial version 2.4.0
    When I evaluate the old and proposed contract sets
    Then payments-api is removed and its historical approval keeps its name
    And billing-api is new and keeps 2.4.0 without a computed bump
    And no npm package name is inferred from billing-api

  @C11
  Scenario Outline: The highest request must cover the cumulative minimum
    Given Payments is approved at 2.4.0 with a cumulative minimum of <minimum>
    And its pending requests are <requests>
    When I calculate the version plan
    Then the Payments outcome is <outcome>

    Examples:
      | minimum | requests         | outcome               |
      | minor   | patch and minor  | 2.5.0                 |
      | minor   | minor and major  | 3.0.0                 |
      | major   | patch and minor  | insufficient coverage |
      | patch   | none             | missing intent        |

  @C11
  Scenario: An unrelated change cannot alter the minimum for Payments
    Given Payments was approved at 2.4.0 and has since gained an endpoint
    And the standalone plan uses that approval and requires a minor bump
    When I add an Orders route removal with major intent to the same plan
    Then Payments still uses its own 2.4.0 approval and requires a minor bump
    And the plan now also includes a major bump for Orders

  @C11
  Scenario Outline: Identify changes that need packaging intent
    Given the schema is unchanged and there is no pending intent
    When the only change is <change>
    Then the plan <result>

    Examples:
      | change                            | result                            |
      | distributed Markdown              | requires developer patch intent    |
      | a distributed license             | requires developer patch intent    |
      | supported published metadata      | requires developer patch intent    |
      | a file excluded from the package  | requires no bump                   |
      | initial npm opt-in                | requires no bump                   |
      | routine managed version repair    | requires no bump                   |

  @G6 @C11
  Scenario: Revoke an unreleased feature while keeping a documentation fix
    Given Payments 2.4.0 has a minor request for a new endpoint and a patch for packaged documentation
    When the endpoint is reverted and the minor request is deleted
    Then the remaining documentation patch plans Payments 2.4.1
    And the withdrawn request has no effect on earlier approvals

  @G5 @C16
  Scenario Outline: First publication of an existing Git-only version
    Given the existing Payments 2.4.0 has no previous npm publication
    And the working tree is clean with <pending>
    And the proposed inputs <match> the reviewed Payments payload
    When I check whether Payments 2.4.0 is eligible for first publication
    Then the decision is <decision>

    Examples:
      | pending                     | match        | decision                     |
      | pending Payments intent     | match        | block until intent resolves  |
      | only pending Orders intent  | match        | allow review without a bump  |
      | no pending intent           | differ from  | block the changed payload    |

  @C13 @C12
  Scenario: Carry all pending contracts into the first beta
    Given Payments and Orders both have pending changes when the branch enters beta
    And Inventory has no changes
    When I select the first prerelease proposal
    Then Payments and Orders are both included as prereleases
    And Inventory keeps its existing version
