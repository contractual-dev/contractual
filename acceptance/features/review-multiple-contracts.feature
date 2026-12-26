@regression @cli
Feature: Review contracts together without mixing their results

  @R08-07
  Scenario: Take stock of a project that uses two contract formats
    Given the project tracks these contracts
      | contract     | format      | version |
      | petstore-api | openapi     | 1.2.0   |
      | order-schema | json-schema | 2.0.0   |
      | user-schema  | json-schema | 1.0.5   |
    When I run "contractual status"
    Then the command succeeds
    And I see all three contracts with their formats and recorded versions

  @R08-01
  Scenario: A Petstore lint failure still leaves a report covering both schemas
    Given the project includes the Petstore OpenAPI document as petstore-api
    And order-schema and user-schema are valid JSON Schemas
    When I run "contractual lint --format json"
    Then the command exits with code 1
    And the JSON lint report covers three contracts
    And it lists errors for petstore-api

  @R08-05
  Scenario: Identify an invalid schema among contracts with different lint settings
    Given valid-api opts out of linting and another-valid is a valid JSON Schema
    And invalid-schema declares its type as "objekt" and the type of id as the number 123
    When I run "contractual lint --format json"
    Then the command exits with code 1
    And the JSON lint report covers two contracts
    And it lists errors for invalid-schema

  @R08-02
  Scenario: A field removal breaks orders but leaves users unaffected
    Given order-schema and user-schema each have a 1.0.0 snapshot
    And I have removed customer_email only from order-schema
    When I run "contractual breaking --format json"
    Then the command exits with code 1
    And the JSON report marks hasBreaking as true
    And the report covers both contracts
    And order-schema has at least one breaking change
    And user-schema has zero breaking and zero non-breaking changes

  @R08-06
  Scenario: Narrow a failing review to the contract I own
    Given petstore-api lost GET /pet/findByTags since its 1.0.0 snapshot
    And order-schema lost customer_email since its 1.0.0 snapshot
    When I run "contractual breaking --contract order-schema --format json"
    Then the command exits with code 1
    And the only JSON comparison is for order-schema
    And order-schema has at least one breaking change

  @R08-03
  Scenario: An unchanged user schema needs no release proposal
    Given order-schema and user-schema each have a 1.0.0 snapshot
    And I have added optional tracking_number only to order-schema
    When I run "contractual changeset"
    Then the command succeeds
    And the generated Markdown changeset names order-schema and omits user-schema

  @R08-04
  Scenario: Finish both parts of a shared proposal
    Given one changeset requests a major release of order-schema from 2.0.0 and a patch for user-schema from 1.0.5
    When I run "contractual version"
    Then the command succeeds
    And order-schema is recorded at 3.0.0 and user-schema at 1.0.6
    And both schemas have JSON snapshots
    And the shared changeset is no longer pending
