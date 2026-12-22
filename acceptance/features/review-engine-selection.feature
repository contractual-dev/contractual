@regression @cli
Feature: Select built-in, custom or disabled checks for legacy contracts

  @R11C-01
  Scenario: Run a custom lint command with the spec placeholder
    Given Petstore uses the custom lint script with the spec placeholder
    When I run the legacy CLI with "lint"
    Then lint succeeds and lint-marker.txt exists

  @R11C-02
  Scenario: Report a lint error when the override lacks a placeholder
    Given Petstore is configured to run "exit 1" without a spec placeholder
    When I run the legacy CLI with "lint"
    Then lint exits with 1 and stdout mentions an error

  @R11C-03
  Scenario: Skip linting Petstore in both output modes
    Given Petstore has lint disabled
    When I run the legacy CLI with "lint"
    Then the legacy command succeeds
    When I run the legacy CLI with "lint --format json"
    Then lint succeeds with no results and zero errors in JSON

  @R11C-04
  Scenario: Skip even a malformed OpenAPI document when lint is disabled
    Given bad-spec contains invalid OpenAPI with lint disabled
    When I run the legacy CLI with "lint"
    Then the legacy command succeeds
    When I run the legacy CLI with "lint --format json"
    Then lint succeeds with an empty JSON results list

  @R11C-05
  Scenario: Run a custom comparison configured with both file placeholders
    Given Petstore adds an endpoint to its 1.0.0 snapshot
    And the custom breaking script is configured with old and new placeholders
    When I run the legacy CLI with "breaking"
    Then the check succeeds and breaking-marker.txt exists

  @R11C-06
  Scenario: Ignore a failing comparison override without file placeholders
    Given Petstore matches its 1.0.0 snapshot
    And a custom breaking command would print "Breaking change detected" and exit 1 without placeholders
    When I run the legacy CLI with "breaking"
    Then the legacy command succeeds

  @R11C-07
  Scenario: Skip an endpoint removal when breaking checks are disabled
    Given Petstore loses an endpoint from its 1.0.0 snapshot with breaking checks disabled
    When I run the legacy CLI with "breaking"
    Then the check succeeds and reports no changes detected

  @R11C-08
  Scenario: Use a successful custom lint command with default comparison
    Given Petstore uses a successful custom lint command with the spec placeholder and default breaking checks
    When I run the legacy CLI with "lint"
    Then the legacy command succeeds
    When I run the legacy CLI with "breaking"
    Then the legacy command succeeds

  @R11C-09
  Scenario: Disable checks only for the first of two Petstore contracts
    Given api-v1 disables lint and breaking checks while api-v2 uses the defaults
    And both contracts contain the same Petstore fixture
    When I run the legacy CLI with "lint --format json"
    Then lint exits with 1 and the only JSON result names api-v2
    And the JSON error count is positive

  @R22R-02
  Scenario: Neither lint nor diff can claim success for an unavailable engine
    Given events is an AsyncAPI 3.0.0 contract at 1.0.0 with an AsyncAPI snapshot
    When I run the legacy CLI with "lint --format json"
    Then the legacy command exits with a nonzero status
    When I run the legacy CLI with "diff"
    Then the legacy command exits with a nonzero status
