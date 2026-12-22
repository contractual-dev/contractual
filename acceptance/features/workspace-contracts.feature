@regression @cli
Feature: Add and list contracts in legacy contractual.yaml projects

  @R18-01
  Scenario: Register a second schema
    Given a configured order-schema and a copy of its base schema at schemas/user.json
    When I run the legacy CLI with "contract add --name user-schema --type json-schema --path schemas/user.json --initial-version 0.0.0 -y"
    Then the CLI succeeds and announces the addition of user-schema
    And contractual.yaml lists two contracts including user-schema

  @R18-02
  Scenario: Start a second contract at a different version
    Given order-schema at 1.0.0 and a copy of its base schema at schemas/new-api.json
    When I run the legacy CLI with "contract add --name new-api --type json-schema --path schemas/new-api.json --initial-version 0.5.0 -y"
    Then addition succeeds and .contractual/snapshots/new-api.json exists
    And versions.json records new-api at 0.5.0 and order-schema at 1.0.0

  @R18-03
  Scenario: Reject a JSON Schema presented as OpenAPI
    Given a configured order-schema and a copy of its base schema at schemas/fake-api.json
    When I run the legacy CLI with "contract add --name fake-api --type openapi --path schemas/fake-api.json -y"
    Then the exit code is 1 and stdout mentions a type mismatch, invalid input or type detection

  @R18-04
  Scenario: Bypass the type check explicitly
    Given a configured order-schema and a copy of its base schema at schemas/custom.json
    When I run the legacy CLI with "contract add --name custom-api --type openapi --path schemas/custom.json --skip-validation -y"
    Then the CLI succeeds and announces the addition of custom-api

  @R18-05
  Scenario: Add a contract before initialization
    Given an empty legacy workspace
    When I run the legacy CLI with "contract add --name test --type json-schema --path test.json -y"
    Then the exit code is 1 and the output mentions initialization

  @R18-06
  Scenario: Reject a second contract with the same name
    Given a configured order-schema and a copy of its base schema at schemas/other.json
    When I run the legacy CLI with "contract add --name order-schema --type json-schema --path schemas/other.json -y"
    Then the exit code is 1 and the output identifies a duplicate contract

  @R18-07
  Scenario: List both configured formats
    Given order-schema uses the base order fixture and user-api uses Petstore
    When I run the legacy CLI with "contract list"
    Then the command succeeds and lists order-schema, user-api, json-schema and openapi

  @R18-08
  Scenario: Filter the list by exact name
    Given order-schema and user-schema use the order fixture and product-api uses Petstore
    When I run the legacy CLI with "contract list order-schema"
    Then the command succeeds and lists order-schema without user-schema or product-api

  @R18-09
  Scenario: Read the contract list as a JSON array
    Given order-schema is the only configured contract
    When I run the legacy CLI with "contract list --json"
    Then the command succeeds and stdout is a JSON array
    And the first member has name order-schema and type json-schema

  @R18-10
  Scenario: Reject a configuration with an empty contracts list
    Given contractual.yaml contains only an empty contracts list
    When I run the legacy CLI with "contract list"
    Then the exit code is positive and the output mentions validation or contracts
