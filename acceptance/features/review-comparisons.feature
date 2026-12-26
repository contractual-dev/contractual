@acceptance @cli @J2
Feature: Compare Payments against the intended Git history

  @C07 @G1
  Scenario Outline: Compare the actual files at a selected revision
    Given R1 approved Payments 2.4.0
    And a later commit added "currency" in a nested Payments document
    And R2 then approved only Orders with that field still present
    And the working copy alone adds "tax" to Payments without changing version 2.4.0
    When I run "contractual contract diff" for Payments <selection>
    Then the comparison uses the entrypoint and references from <baseline>
    And the report shows the addition of "tax" and <result> the addition of "currency"
    And the comparison uses local Git history without fetching or writing snapshots

    Examples:
      | selection                           | baseline | result    |
      | without --since                     | R1       | shows     |
      | with --since naming the R2 branch   | R2       | omits     |
      | with --since naming the R2 commit   | R2       | omits     |
      | with --since naming the R2 tag      | R2       | omits     |
      | with --since naming the R2 ID       | R2       | omits     |
      | with --since naming a tagless R2 ID | R2       | omits     |

  @C07 @G2
  Scenario: Shallow history hides an earlier approval
    Given a shallow clone lacks the ancestor that approved Payments
    When I request the default Payments diff
    Then the command fails with instructions to obtain the missing history
    And it neither fetches history nor reports Payments as new or compatible
    When I fetch the missing history and repeat the comparison
    Then the findings agree with an independent full clone

  @C07 @DM2
  Scenario: The first local diff has no predecessor
    Given full history proves Inventory is new with initial version 1.0.0
    When I request the default Inventory diff
    Then the report identifies Inventory as new and contains no synthetic schema comparison

  @C07 @C08
  Scenario: A finding and a failing gate have different outcomes
    Given the approved Payments contract includes GET /legacy-payments
    And the working copy removes that route
    When I run "contractual contract diff" for Payments
    Then the report identifies the removed route as breaking without failing the gate
    When I run "contractual contract breaking" for Payments
    Then the command fails the compatibility policy for the removed route

  @C08
  Scenario Outline: Distinguish a completed comparison from an operational failure
    Given the working copy of an approved Payments contract <change>
    When I run "contractual contract breaking" for Payments
    Then the process reports <outcome>

    Examples:
      | change                                   | outcome                                |
      | adds an optional request field           | a successful compatibility check       |
      | makes an optional request field required | a policy failure                       |
      | has a missing local reference            | an operational error with no verdict   |
