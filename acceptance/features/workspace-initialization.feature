@regression @cli
Feature: Start tracking the contracts already in a repository

  @R01-01
  Scenario: A team sets up Contractual around its existing Petstore API
    Given the Petstore definition is in specs/api.openapi.yaml
    When I run "contractual init"
    Then contractual.yaml lists one OpenAPI contract whose path includes "api.openapi.yaml"
    And .contractual contains versions.json, changesets and snapshots
    And the first entry in versions.json starts at 0.0.0
    And the terminal reports discovery or initialization

  @R01-02
  Scenario: A schema file is enough to start tracking orders
    Given the Order schema is in schemas/order.schema.json
    When I run "contractual init"
    Then contractual.yaml lists a single contract of type "json-schema"

  @R01-03
  Scenario: An API definition and a message schema share a repository
    Given the Petstore definition is in specs/api.openapi.yaml
    And the Order schema is in schemas/order.schema.json
    When I run "contractual init"
    Then contractual.yaml lists exactly two contracts, one "openapi" and one "json-schema"

  @R01-06
  Scenario: The service directory supplies the name when every API file is called openapi.yaml
    Given the Petstore definition is in orders/openapi.yaml
    When I run "contractual init"
    Then the only contract in contractual.yaml is named "orders"

  @R01-05
  Scenario: Setup can run before the team writes its first contract
    Given a new repository with no documents
    When I run "contractual init"
    Then setup succeeds with an empty contracts list if contractual.yaml was written

  Scenario Outline: Setup announces and saves version <version> for orders
    Given the Order schema is in order.schema.json at the repository root
    When I run "contractual <command>"
    Then the command succeeds and prints "v<version>"
    And the first entry in .contractual/versions.json records <version>

    @R19-01
    Examples: The team chooses a starting version
      | command                         | version |
      | init --initial-version 1.5.0 -y | 1.5.0   |

    @R19-02
    Examples: Orders has no previous releases
      | command | version |
      | init -y | 0.0.0   |

  @R19-03
  Scenario: Future comparisons can locate the first copy by contract name
    Given the Order schema is in order.schema.json at the repository root
    When I run "contractual init --initial-version 2.0.0 -y"
    Then .contractual/snapshots contains a .json or .yaml file named for the first contract in contractual.yaml

  Scenario Outline: The team chooses <mode> versioning for its contracts
    Given the Order schema is in order.schema.json at the repository root
    When I run "contractual init --versioning <mode> -y"
    Then the command succeeds
    And versioning.mode in contractual.yaml <setting>

    @R19-04
    Examples: Contracts can advance separately by default
      | mode        | setting   |
      | independent | is absent |

    @R19-05
    Examples: Releases advance together
      | mode  | setting    |
      | fixed | is "fixed" |

  @R19-06
  Scenario: Correct the starting version after setting up orders
    Given the Order schema is in order.schema.json at the repository root
    When I run "contractual init --initial-version 1.0.0 -y"
    Then the first entry in .contractual/versions.json records 1.0.0
    When I run "contractual init --initial-version 2.0.0 --force -y"
    Then the command succeeds and the same contract now records 2.0.0

  @R01-04
  Scenario: A teammate repeats setup in a working Petstore project
    Given I have run "contractual init" with Petstore in specs/api.openapi.yaml
    When I run "contractual init" again
    Then the command succeeds and says the project is already initialized or all contracts have snapshots

  @R19-07
  Scenario: A manually written configuration still needs its first versions
    Given contractual.yaml points order-schema and user-schema at existing schemas/order.json and schemas/user.json
    And .contractual/versions.json is an empty object
    When I run "contractual init -y"
    Then the command succeeds and reports missing versions or initialization

  @R19-08
  Scenario: A checkout already includes the saved Order schema
    Given order-schema at schemas/order.json has version 1.0.0 and a matching snapshot
    When I run "contractual init -y"
    Then the command succeeds and says the project is already initialized or all contracts have snapshots
