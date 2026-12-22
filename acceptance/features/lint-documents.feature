@regression @cli
Feature: Lint selected documents in a contracts array

  @R02-01
  Scenario: The Petstore fixture produces lint errors
    Given the OpenAPI contract "petstore" uses petstore-base.yaml at specs/petstore.yaml
    When I run "contractual lint --format json"
    Then the exit code is 1
    And the JSON on stdout contains one result with at least one error

  @R02-02
  Scenario: The order schema passes lint
    Given the JSON Schema "order-schema" uses order-base.json at schemas/order.json
    When I run "contractual lint"
    Then the exit code is 0

  # The original test recorded a missing JSON Schema linter as its reason for skipping.
  @R02-03 @skip
  Scenario: An invalid JSON Schema produces an error
    Given the JSON Schema "bad-schema" at schemas/bad.json declares type "objekt"
    And its id property uses the number 123 as its type
    When I run "contractual lint"
    Then the exit code is 1
    And the combined output contains "error" ignoring case

  @R02-04
  Scenario: A JSON lint report has a results array
    Given the JSON Schema "order-schema" uses order-base.json at schemas/order.json
    When I run "contractual lint --format json"
    Then the command succeeds and stdout is JSON with a "results" field
    And "results" is an array

  @R02-05
  Scenario: Disabling lint excludes the order schema from the report
    Given the JSON Schema "order-schema" uses order-base.json at schemas/order.json
    And its lint option is false
    When I run "contractual lint --format json"
    Then the exit code is 0
    And the JSON on stdout contains zero results

  @R02-06
  Scenario: Select the API from two contracts
    Given the OpenAPI contract "api" uses petstore-base.yaml at specs/api.yaml
    And the JSON Schema "schema" uses order-base.json at schemas/order.json
    When I run "contractual lint --contract api --format json"
    Then the exit code is 1
    And the JSON on stdout contains exactly one result for contract "api"

  @R02-07
  Scenario: Select an unknown contract
    Given the only contract is "api" using the OpenAPI fixture petstore-base.yaml at specs/api.yaml
    When I run "contractual lint --contract nonexistent"
    Then the exit code is 1
    And the combined output contains "not found" ignoring case

  @R02-08
  Scenario: An empty contracts array fails validation
    Given contractual.yaml has an empty contracts array
    When I run "contractual lint"
    Then the exit code is 1
    And the combined output mentions "contracts", "validation" or "invalid" ignoring case
