@regression @cli
Feature: Maintain the list of contracts a project tracks

  @R18-01
  Scenario: Start tracking users alongside orders
    Given the project tracks order-schema and I have written a schema in schemas/user.json
    When I run "contractual contract add --name user-schema --type json-schema --path schemas/user.json --initial-version 0.0.0 -y"
    Then the command succeeds and announces that it added user-schema
    And contractual.yaml contains two contracts including user-schema

  @R18-02
  Scenario: A new API joins a project that has already released orders
    Given the project tracks order-schema at 1.0.0 and schemas/new-api.json contains a JSON Schema
    When I run "contractual contract add --name new-api --type json-schema --path schemas/new-api.json --initial-version 0.5.0 -y"
    Then the command succeeds and writes .contractual/snapshots/new-api.json
    And .contractual/versions.json records new-api at 0.5.0 and keeps order-schema at 1.0.0

  @R18-06
  Scenario: A different file cannot claim the name already used by orders
    Given the project tracks order-schema at schemas/order.json and I have a second schema at schemas/other.json
    When I run "contractual contract add --name order-schema --type json-schema --path schemas/other.json -y"
    Then the command exits with code 1 and reports that the name is taken

  @R18-03
  Scenario: Contractual catches the wrong format before registration
    Given the project tracks order-schema and schemas/fake-api.json contains a JSON Schema
    When I run "contractual contract add --name fake-api --type openapi --path schemas/fake-api.json -y"
    Then the command exits with code 1 and prints a type mismatch, validation or detection message

  @R18-04
  Scenario: A maintainer chooses to trust the declared format
    Given the project tracks order-schema and schemas/custom.json contains a JSON Schema
    When I run "contractual contract add --name custom-api --type openapi --path schemas/custom.json --skip-validation -y"
    Then the command succeeds and announces that it added custom-api

  @R18-05
  Scenario: Registration requires a project
    Given I am in an empty directory
    When I run "contractual contract add --name test --type json-schema --path test.json -y"
    Then the command exits with code 1 and mentions initialization

  @R18-07
  Scenario: A developer checks what the repository already tracks
    Given the project tracks the Order JSON Schema as order-schema and an OpenAPI document as user-api
    When I run "contractual contract list"
    Then the command succeeds and lists "order-schema" and "user-api"
    And the list includes both "json-schema" and "openapi"

  @R18-08
  Scenario: Look up orders without listing the rest of the catalog
    Given the project tracks the schemas order-schema and user-schema and the OpenAPI contract product-api
    When I run "contractual contract list order-schema"
    Then the command succeeds and lists "order-schema"
    And neither "user-schema" nor "product-api" appears

  @R18-09
  Scenario: A script reads the name and format from the catalog
    Given the only registered contract is the Order JSON Schema named order-schema
    When I run "contractual contract list --json"
    Then the command succeeds and prints a JSON array
    And its first entry has name "order-schema" and type "json-schema"

  @R18-10
  Scenario: An empty catalog in contractual.yaml needs correcting
    Given contractual.yaml declares "contracts: []"
    When I run "contractual contract list"
    Then the exit code is positive and the output mentions contracts, invalid input or the minimum list size
