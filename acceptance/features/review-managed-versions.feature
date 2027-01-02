@acceptance @cli @J2 @C12
Feature: Respect the OpenAPI synchronization setting when applying changesets

  Scenario Outline: A stale document with synchronization <setting>
    Given Payments is at 2.4.0, Orders is at 1.8.2 and Inventory is unchanged
    And Payments OpenAPI info.version is 1.0.0 with synchronization <setting>
    And Payments has a documentation patch and npm version 2.4.0
    When I run "contractual changeset apply"
    Then the command <outcome>
    And the Payments OpenAPI document remains byte-for-byte unchanged

    Examples:
      | setting  | outcome                                                                           |
      | enabled  | exits with a nonzero status, reports the OpenAPI mismatch and makes no edits      |
      | disabled | succeeds and updates both Payments version.json and the npm package.json to 2.4.1 |
