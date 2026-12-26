@regression @cli
Feature: Decide whether a contract is ready by reading the lint report

  @R02-01
  Scenario: The report still explains a failed Petstore check
    Given the project tracks the Petstore API as petstore at specs/petstore.yaml
    When I run "contractual lint --format json"
    Then the command exits with code 1
    And the JSON report has one result containing at least one error

  @R02-02
  Scenario: The Order schema lets the workflow continue
    Given the project tracks the Order JSON Schema as order-schema at schemas/order.json
    When I run "contractual lint"
    Then the command succeeds

  @R02-04
  Scenario: Automation can iterate through results after a successful check
    Given the project tracks the Order JSON Schema as order-schema at schemas/order.json
    When I run "contractual lint --format json"
    Then the command succeeds and prints JSON with a "results" array

  @R02-05
  Scenario: A team can opt its only schema out of linting
    Given order-schema at schemas/order.json has "lint: false" in contractual.yaml
    When I run "contractual lint --format json"
    Then the command succeeds and the JSON report has no results

  @R02-06
  Scenario: A developer checks just the API in a mixed project
    Given the project tracks Petstore as api and the Order schema as schema
    When I run "contractual lint --contract api --format json"
    Then the command exits with code 1
    And the only JSON result names "api" as its contract

  @R02-07
  Scenario: A misspelled selection cannot silently pass
    Given the only registered contract is the Petstore API named api
    When I run "contractual lint --contract nonexistent"
    Then the command exits with code 1 and reports "not found"

  @R02-08
  Scenario: A project needs at least one contract to lint
    Given the project has its .contractual directory but an empty contracts list
    When I run "contractual lint"
    Then the command exits with code 1 and mentions contracts, validation or invalid input

  # The original test was skipped because a JSON Schema linter was unavailable.
  @R02-03 @skip
  Scenario: A broken schema should stop the workflow
    Given bad-schema at schemas/bad.json declares type "objekt" and gives its id property the numeric type value 123
    When I run "contractual lint"
    Then the command exits with code 1 and reports an error
