@regression @cli
Feature: Select a contract and its snapshot for a legacy diff

  @R16-09
  Scenario: A first order schema has no snapshot
    Given the JSON Schema "order-schema" uses order-base.json at schemas/order.json
    And there is no snapshot
    When I run "contractual diff"
    Then the exit code is 0
    And stdout mentions "no changes", "first version" or "no snapshot" ignoring case

  @R16-10
  Scenario: A repository lacks project configuration
    Given an empty Git repository without contractual.yaml
    When I run "contractual diff"
    Then the exit code is greater than 0
    And the combined output mentions "init", "config" or "not found" ignoring case

  @R16-12
  Scenario: Select a contract outside the configured list
    Given the only contract is the JSON Schema "order-schema" using order-base.json at schemas/order.json
    When I run "contractual diff --contract nonexistent"
    Then the exit code is greater than 0
    And the combined output mentions "not found" or "nonexistent" ignoring case

  @R16-13
  Scenario: An OpenAPI endpoint was removed since the Petstore snapshot
    Given the OpenAPI contract "petstore-api" uses petstore-breaking-endpoint-removed.yaml at specs/petstore.yaml
    And lint is disabled for that contract
    And .contractual/snapshots/petstore-api.yaml contains petstore-base.yaml
    And .contractual/versions.json records "petstore-api" version 1.0.0 released at 2026-01-01T00:00:00Z
    When I run "contractual diff"
    Then the exit code is 0
    And stdout contains "petstore-api" and "breaking" ignoring case
