@acceptance @cli @J1
Feature: Start a workspace and add local contracts

  Background:
    Given the native CLI runs without Node or npm in a clean checkout

  @C01
  Scenario: Initialize Payments without opting into publication
    Given the application already has a root package.json
    And the Payments OpenAPI document declares version 2.4.0
    When I run "contractual project init" interactively for Payments
    Then I can choose 2.4.0, 0.1.0 or a custom version
    When I confirm 2.4.0 and decline npm setup
    Then .contractual/contracts/payments-api/version.json records 2.4.0
    And Payments has no package.json and the application manifest is unchanged

  @C01
  Scenario: An unattended setup uses the supplied version
    Given the Payments OpenAPI document declares version 2.4.0
    When I initialize Payments unattended with "--initial-version 1.0.0"
    Then setup records 1.0.0 without prompting
    And the OpenAPI document still declares 2.4.0

  @C01 @C03
  Scenario Outline: Automation cannot omit the initial version
    Given an OpenAPI document with a valid version
    When I run "<command>" unattended with every required input except --initial-version
    Then setup fails without prompting and identifies the missing option
    And no initial version is inferred

    Examples:
      | command                 |
      | contractual project init |
      | contractual contract add |

  @C03
  Scenario Outline: Add a contract in its original format
    Given an initialized workspace and the original <name> files
    When I use "contractual contract add" to <choice> and decline npm setup
    Then .contractual/contracts/<name> contains the original <entrypoint> and its supporting files
    And its own version.json records <version>
    And the contract stays Git-only without a second schema snapshot

    Examples:
      | name          | entrypoint   | choice                             | version |
      | payments-api  | openapi.yaml | confirm the document version 2.4.0 | 2.4.0   |
      | orders-api    | openapi.json | enter the custom version 1.8.2     | 1.8.2   |
      | inventory-api | schema.json  | confirm the suggested 0.1.0        | 0.1.0   |

  @C04
  Scenario: Removing only the manifest leaves the contract in Git
    Given Payments has an npm manifest at 2.4.0 and Orders is Git-only
    And Checkout consumes "@acme/inventory-api" with no local Inventory contract
    When I run "contractual contract list"
    Then only Payments and Orders appear, with npm enabled only for Payments
    When I remove the Payments manifest and list the contracts again
    Then Payments remains at 2.4.0 and both contracts are Git-only
    And no changeset or release proposal has been created
