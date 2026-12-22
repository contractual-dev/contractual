@regression @cli
Feature: Check compatibility against legacy JSON Schema snapshots

  @R03-01
  Scenario: Check the first version without a snapshot
    Given the base order-schema has no snapshot
    When I run the legacy CLI with "breaking"
    Then the check succeeds and reports no changes detected

  @R03-02
  Scenario: Removing a field fails the compatibility check
    Given order-schema removes a field from its 1.0.0 base snapshot
    When I run the legacy CLI with "breaking"
    Then the exit code is 1 and stdout mentions breaking

  @R03-03
  Scenario: An optional field is compatible
    Given order-schema adds an optional field to its 1.0.0 base snapshot
    When I run the legacy CLI with "breaking"
    Then the check succeeds and reports a minor or compatible change

  @R03-04
  Scenario: Compare identical order schemas
    Given order-schema at 1.0.0 and its snapshot both contain the base order fixture
    When I run the legacy CLI with "breaking"
    Then the check succeeds and reports no change or no breaking change

  @R03-05
  Scenario: Read a breaking comparison from JSON output
    Given order-schema removes a field from its 1.0.0 base snapshot
    When I request "breaking --format json" allowing a failing exit
    Then stdout is JSON with hasBreaking true and a results array
    And the first result includes changes and summary

  @R03-06
  Scenario: Changing a field type fails the compatibility check
    Given order-schema changes a field type from its 1.0.0 base snapshot
    When I run the legacy CLI with "breaking"
    Then the exit code is 1 and stdout mentions breaking or type

  @R03-07
  Scenario: Check only the unchanged contract
    Given order-schema and user-schema share the base order snapshot at 1.0.0
    And only order-schema removes a field
    When I run the legacy CLI with "breaking --contract user-schema"
    Then the legacy command succeeds

  @R03-08
  Scenario: Skip a field removal when breaking checks are disabled
    Given order-schema removes a field from its 1.0.0 base snapshot
    And breaking checks are disabled for order-schema
    When I run the legacy CLI with "breaking"
    Then the check succeeds and reports no changes detected
