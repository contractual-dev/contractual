@regression @cli
Feature: Compare the working order schema with its saved snapshot
  The legacy commands use the snapshot and version files in .contractual.
  Text fragments in the console output are matched without regard to case.

  Background:
    Given the JSON Schema "order-schema" is configured at schemas/order.json
    And .contractual/snapshots/order-schema.json contains order-base.json
    And .contractual/versions.json records "order-schema" version 1.0.0 released at 2026-01-01T00:00:00Z

  @R16-01
  Scenario: An unchanged order matches the snapshot
    Given the working order schema is order-base.json
    When I run "contractual diff"
    Then the exit code is 0
    And stdout contains "no changes"

  @R16-02
  Scenario: Identify the affected contract and classify a field removal
    Given the working order schema is order-field-removed.json
    When I run "contractual diff"
    Then the exit code is 0
    And stdout contains "order-schema" and "breaking"

  @R16-03
  Scenario: Reporting a breaking change still counts as a successful comparison
    Given the working order schema is order-field-removed.json
    When I run "contractual diff"
    Then the exit code is 0
    And stdout contains "breaking"

  @R16-04
  Scenario: Select one of two changed schemas
    Given the working order schema is order-field-removed.json
    And the JSON Schema "user-schema" uses order-optional-field-added.json at schemas/user.json
    And .contractual/snapshots/user-schema.json contains order-base.json
    And .contractual/versions.json also records "user-schema" version 1.0.0 released at 2026-01-01T00:00:00Z
    When I run "contractual diff --contract order-schema"
    Then the exit code is 0
    And stdout contains "order-schema" and omits "user-schema"

  @R16-05
  Scenario: Read the contract details in the JSON report
    Given the working order schema is order-field-removed.json
    When I run "contractual diff --format json"
    Then the exit code is 0
    And stdout is JSON with an object-valued "contracts" field
    And if any contracts are listed, the first has "changes", "summary" and "suggestedBump"

  @R16-06
  Scenario: Filter a removal report to breaking changes
    Given the working order schema is order-field-removed.json
    When I run "contractual diff --severity breaking --format json"
    Then the exit code is 0
    And stdout is JSON where every returned change across all contracts has severity "breaking"

  @R16-07
  Scenario: Filter an addition report to non-breaking changes
    Given the working order schema is order-optional-field-added.json
    When I run "contractual diff --severity non-breaking --format json"
    Then the exit code is 0
    And stdout is JSON where every returned change across all contracts has severity "non-breaking"

  @R16-08
  Scenario: Verbose output labels the path
    Given the working order schema is order-field-removed.json
    When I run "contractual diff --verbose"
    Then the exit code is 0
    And stdout contains "path:"

  @R16-11
  Scenario: Breaking detection is disabled for the order
    Given the working order schema is order-field-removed.json
    And "order-schema" has breaking set to false
    When I run "contractual diff"
    Then the exit code is 0
    And stdout contains "disabled", "skipped" or "no changes"

  @R16-14
  Scenario: The breaking check rejects a field removal
    Given the working order schema is order-field-removed.json
    When I run "contractual breaking"
    Then the exit code is 1

  @R16-15
  Scenario: The breaking check accepts an optional field
    Given the working order schema is order-optional-field-added.json
    When I run "contractual breaking"
    Then the exit code is 0

  @R16-16
  Scenario: The changeset command reports creating a changeset for the removal
    Given the working order schema is order-field-removed.json
    When I run "contractual changeset"
    Then the exit code is 0
    And stdout contains "created changeset"

  @R16-17
  Scenario: The changeset command reports no change for the original order
    Given the working order schema is order-base.json
    When I run "contractual changeset"
    Then the exit code is 0
    And stdout contains "no change"
