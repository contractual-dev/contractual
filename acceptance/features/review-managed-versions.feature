@cli @J2 @C12
Feature: Respect the OpenAPI synchronization setting when applying changesets

  Scenario Outline: A stale document with synchronization <setting>
    Given Payments is at 2.4.0, Orders is at 1.8.2 and Inventory is unchanged
    And Payments has a documentation patch, a matching npm version and OpenAPI 1.0.0 with synchronization <setting>
    When I run "contractual changeset apply"
    Then application <outcome>
    And the Payments OpenAPI document remains byte-for-byte unchanged

    Examples:
      | setting  | outcome                                                    |
      | enabled  | reports the OpenAPI mismatch and preserves the whole state  |
      | disabled | applies the patch to Payments and its npm manifest          |
