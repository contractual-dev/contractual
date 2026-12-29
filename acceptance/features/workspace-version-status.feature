@regression @cli
Feature: See where each contract stands before versioning
  I want to know what has already been released and what the pending changesets would change.

  @R06-06
  Scenario: Find out why there is no project status
    Given I am in an empty directory
    When I run "contractual status"
    Then the command exits with code 1
    And the message points me to contractual.yaml or project initialization

  @R06-04
  Scenario: A new contract is waiting for its first changeset
    Given I have configured order-schema without recording a version or writing a changeset
    When I run "contractual status"
    Then the command succeeds
    And the version is shown as 0.0.0 or unreleased
    And the report says there are no pending changesets

  @R06-01
  Scenario: Orders and users have different release histories
    Given the recorded versions are 1.2.3 for order-schema and 2.0.0 for user-schema
    When I run "contractual status"
    Then the command succeeds
    And I see order-schema at 1.2.3 and user-schema at 2.0.0

  @R06-02
  Scenario: Find the changeset responsible for an upcoming minor release
    Given friendly-tiger.md requests a minor release of order-schema from 1.0.0
    When I run "contractual status"
    Then the command succeeds
    And I see friendly-tiger.md among the pending changesets
    And I see the minor request for order-schema

  @R06-05
  Scenario: Two proposals for orders contribute to one next version
    Given order-schema is at 1.0.0
    And fix-typo.md requests a patch while add-field.md requests a minor release
    When I run "contractual status"
    Then the command succeeds
    And the report counts two changesets
    And the projected version is 1.1.0

  @R06-03
  Scenario: One proposal affects orders and users differently
    Given breaking-change.md requests a major release of order-schema from 1.0.0
    And the same changeset requests a patch for user-schema from 1.5.0
    When I run "contractual status"
    Then the command succeeds
    And order-schema shows a major bump from 1.0.0 to 2.0.0
    And user-schema shows a patch bump from 1.5.0 to 1.5.1
