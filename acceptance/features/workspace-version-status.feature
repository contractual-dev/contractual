@regression @cli
Feature: Read current and projected versions from legacy project status

  @R06-01
  Scenario: Display the versions stored for two contracts
    Given versions.json records order-schema at 1.2.3 and user-schema at 2.0.0
    When I run the legacy CLI with "status"
    Then status succeeds and lists order-schema, 1.2.3, user-schema and 2.0.0

  @R06-02
  Scenario: Identify a pending changeset by filename
    Given friendly-tiger.md requests a minor for order-schema at 1.0.0
    When I run the legacy CLI with "status"
    Then status succeeds and mentions pending, friendly-tiger.md, order-schema and minor

  @R06-03
  Scenario: Show both projected versions for one changeset
    Given breaking-change.md requests a major for order-schema at 1.0.0 and a patch for user-schema at 1.5.0
    When I run the legacy CLI with "status"
    Then status succeeds and shows 2.0.0, 1.5.1, major and patch

  @R06-04
  Scenario: Report a configured contract before its first version
    Given order-schema has an empty shared version map and no changesets
    When I run the legacy CLI with "status"
    Then status succeeds and shows 0.0.0 or unreleased with no pending changesets

  @R06-05
  Scenario: Display the highest of two requested bumps
    Given fix-typo.md requests a patch and add-field.md a minor for order-schema at 1.0.0
    When I run the legacy CLI with "status"
    Then status succeeds and shows two changesets and 1.1.0

  @R06-06
  Scenario: Request status in an empty directory
    Given an empty legacy workspace
    When I run the legacy CLI with "status"
    Then the exit code is 1 and the output mentions contractual.yaml or initialization
