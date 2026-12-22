@regression @cli
Feature: Initialize a legacy project with a shared version file and snapshots

  @R01-01
  Scenario: Discover a Petstore API and create the project files
    Given the Petstore OpenAPI fixture at specs/api.openapi.yaml
    When I run the legacy CLI with "init"
    Then initialization succeeds and announces discovery or initialization
    And contractual.yaml contains one OpenAPI contract whose path includes api.openapi.yaml
    And .contractual contains changesets, snapshots and versions.json
    And the first recorded contract has version 0.0.0

  @R01-02
  Scenario: Identify an order schema by its filename
    Given the base order schema at schemas/order.schema.json
    When I run the legacy CLI with "init"
    Then setup succeeds with exactly one JSON Schema contract in contractual.yaml

  @R01-03
  Scenario: Discover two different formats together
    Given the Petstore OpenAPI fixture at specs/api.openapi.yaml
    And the base order schema at schemas/order.schema.json
    When I run the legacy CLI with "init"
    Then setup succeeds with exactly one JSON Schema and one OpenAPI contract in contractual.yaml

  @R01-04
  Scenario: Initialize Petstore twice
    Given the Petstore OpenAPI fixture at specs/api.openapi.yaml
    When I successfully initialize it with "init" and repeat the command
    Then the second run succeeds and reports existing initialization or complete snapshots

  @R01-05
  Scenario: Initialize an empty directory
    Given an empty legacy workspace
    When I run the legacy CLI with "init"
    Then initialization succeeds
    And if contractual.yaml exists its contracts list is empty

  @R01-06
  Scenario: Name a generic OpenAPI file after its parent
    Given the Petstore OpenAPI fixture at orders/openapi.yaml
    When I run the legacy CLI with "init"
    Then setup succeeds with exactly one contract named orders in contractual.yaml

  @R19-01
  Scenario: Supply the initial version explicitly
    Given the base order schema at order.schema.json
    When I run the legacy CLI with "init --initial-version 1.5.0 -y"
    Then setup succeeds, prints v1.5.0 and records 1.5.0 in versions.json

  @R19-02
  Scenario: Accept the historical default without prompting
    Given the base order schema at order.schema.json
    When I run the legacy CLI with "init -y"
    Then setup succeeds, prints v0.0.0 and records 0.0.0 in versions.json

  @R19-03
  Scenario: Create a snapshot for the discovered name
    Given the base order schema at order.schema.json
    When I run the legacy CLI with "init --initial-version 2.0.0 -y"
    Then setup succeeds and .contractual/snapshots exists
    And it contains a JSON or YAML snapshot named for the first configured contract

  @R19-04
  Scenario: Independent versioning needs no explicit setting
    Given the base order schema at order.schema.json
    When I run the legacy CLI with "init --versioning independent -y"
    Then setup succeeds and contractual.yaml leaves versioning.mode undefined

  @R19-05
  Scenario: Record fixed mode during setup
    Given the base order schema at order.schema.json
    When I run the legacy CLI with "init --versioning fixed -y"
    Then setup succeeds and contractual.yaml sets versioning.mode to fixed

  @R19-06
  Scenario: Force a new starting version for the same contract
    Given the base order schema at order.schema.json
    When I run the legacy CLI with "init --initial-version 1.0.0 -y"
    Then setup succeeds and the first contract has version 1.0.0 in versions.json
    When I run the legacy CLI with "init --initial-version 2.0.0 --force -y"
    Then setup succeeds and that contract now has version 2.0.0 in versions.json

  @R19-07
  Scenario: Recognize configured schemas without versions
    Given order-schema and user-schema use the base order fixture with an empty versions.json
    When I run the legacy CLI with "init -y"
    Then setup succeeds and mentions initialization or missing versions

  @R19-08
  Scenario: Recognize an order schema that already has its snapshot
    Given order-schema at 1.0.0 and its snapshot both contain the base order fixture
    When I run the legacy CLI with "init -y"
    Then setup succeeds and stdout mentions existing initialization or complete snapshots
