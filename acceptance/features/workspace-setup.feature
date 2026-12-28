@acceptance @cli @J1
Feature: Start a workspace and add local contracts

  Background:
    Given the native CLI runs without Node or npm in a clean checkout

  @C01 @C03
  Scenario Outline: Select one existing source and add the other later
    Given a project containing Payments with nested references and an Orders JSON Schema
    When I run "contractual <command>" without arguments
    Then I can select Payments without registering Orders or moving a file
    When I accept the suggested name and version and choose Git-only with Payments as provider
    Then the preview lists only the configuration, version and initial changeset
    When I confirm the plan
    Then Payments references its original entrypoint and no source files or application metadata changed
    And the initial changeset requests approval at exactly 2.4.0
    When I add the original Orders schema at 1.8.2 with npm enabled
    Then both contracts are registered and the Payments version and intent are unchanged
    But no snapshots or second copies of the schemas exist

    Examples:
      | command      |
      | init         |
      | project init |

  @C01
  Scenario: Cancel registration before any metadata exists
    Given a project containing Payments with nested references and an Orders JSON Schema
    When I choose both documents and cancel the complete plan
    Then every file and directory is unchanged

  @C01
  Scenario: Inspect discovery and the plan from an unattended agent
    Given a project containing Payments with nested references and an Orders JSON Schema
    When I request discovery as JSON
    Then both original entrypoints appear as candidates
    When I preview a registration for only Payments with explicit inputs
    Then the machine-readable plan names the source and the initial intent without writing anything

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
