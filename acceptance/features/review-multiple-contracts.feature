@regression @cli
Feature: Review multiple contracts in one legacy workspace

  @R08-01
  Scenario: Keep lint findings for Petstore alongside two JSON Schemas
    Given petstore-api uses Petstore and order-schema and user-schema use the base order fixture
    When I run the legacy CLI with "lint --format json"
    Then lint exits with 1 and the JSON contains three results including errors for petstore-api

  @R08-02
  Scenario: Distinguish a breaking removal from an unchanged schema
    Given order-schema and user-schema share the base order snapshot at 1.0.0
    And only order-schema removes a field
    When I run the legacy CLI with "breaking --format json"
    Then the check exits with 1 and the JSON reports hasBreaking true and two results
    And order-schema has breaking changes while user-schema has zero breaking and zero non-breaking changes

  @R08-03
  Scenario: Omit an unchanged contract from generated intent
    Given order-schema and user-schema share the base order snapshot at 1.0.0
    And only order-schema adds an optional field
    When I run the legacy CLI with "changeset"
    Then generation succeeds and the first Markdown changeset mentions order-schema but omits user-schema

  @R08-04
  Scenario: Consume a shared major and patch
    Given one changeset requests a major for order-schema at 2.0.0 and a patch for user-schema at 1.0.5
    When I run the legacy CLI with "version"
    Then versioning succeeds and records order-schema at 3.0.0 and user-schema at 1.0.6
    And both contracts have JSON snapshots and the shared changeset is gone

  @R08-05
  Scenario: Display a malformed schema alongside a valid one
    Given valid-api skips lint and another-valid contains the base order schema
    And invalid-schema declares type "objekt" and gives id the numeric type 123
    When I run the legacy CLI with "lint --format json"
    Then lint exits with 1 and the JSON contains two results including errors for invalid-schema

  @R08-06
  Scenario: Filter two breaking contracts to the selected one
    Given petstore-api loses an endpoint and order-schema loses a field against their 1.0.0 snapshots
    When I run the legacy CLI with "breaking --contract order-schema --format json"
    Then the check exits with 1 and the only JSON result names order-schema with a positive breaking count

  @R08-07
  Scenario: Show three versions across two formats
    Given petstore-api is at 1.2.0, order-schema at 2.0.0 and user-schema at 1.0.5
    When I run the legacy CLI with "status"
    Then status succeeds and includes petstore-api, order-schema, user-schema, openapi and json-schema
    And stdout includes 1.2.0, 2.0.0 and 1.0.5
