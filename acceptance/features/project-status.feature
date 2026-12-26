@acceptance @cli @C02 @J1
Feature: Inspect Acme projects offline

  Background:
    Given the native CLI runs without Node or npm in a clean checkout
    And it has a fresh home and cache, closed stdin, no credentials and no network access
    And I monitor all network attempts and capture stdout and stderr separately

  @A28
  Scenario: Checkout consumes an external package without installing it
    Given Checkout has no local contracts or installed packages
    And its only service "checkout" consumes "@acme/inventory-api" in contractual.yaml
    When I run "contractual project status --format json"
    Then the command succeeds without prompts or spinners
    And the entire stdout parses as one versioned JSON project status report showing success
    And the CLI attempts no network requests and installs nothing
    And all files including ignored and untracked files, the Git index and refs remain unchanged

  @A28
  Scenario: Checkout refers to a missing local contract
    Given Checkout has no local contracts or installed packages
    And its only service "checkout" consumes "orders-api" in contractual.yaml
    When I run "contractual project status --format json"
    Then the command fails without prompts or spinners
    And the entire stdout parses as one versioned JSON project status report showing failure
    And stderr identifies "orders-api" as an unresolved local contract for "checkout"
    And the CLI attempts no network requests and installs nothing
    And all files including ignored and untracked files, the Git index and refs remain unchanged

  Scenario: Payments can check its status without project configuration
    Given Payments has no contractual.yaml
    And .contractual/contracts/payments-api contains openapi.yaml and version.json declaring 2.4.0
    When I run "contractual project status"
    Then the human-readable status lists payments-api at 2.4.0
    When I remove only version.json and repeat the status check
    Then the command fails and identifies the missing version file
    And it neither invents a version nor changes the checkout
    And neither check attempts a network request
