@acceptance @cli @C03
Feature: Adopt another contract in an existing project

  @R18-01 @R18-02
  Scenario Outline: Register a second <type> at its own version
    Given a workspace tracking Orders at 1.0.0
    And a <type> document at "<path>"
    When I add the document as users at 0.5.0
    Then the catalog lists both contracts and their versions
    And the sources and Orders registration are unchanged
    But no snapshots exist

    Examples:
      | type        | path                     |
      | json-schema | schemas/user.schema.json |
      | openapi     | services/users/api.yaml  |

  @R18-03 @R18-04 @R18-05 @R18-06
  Scenario Outline: Reject <problem> without changing the existing workspace
    Given a workspace tracking Orders at 1.0.0
    And a malformed document at "schemas/broken.schema.json"
    When I run "contractual contract add <options>"
    Then the command fails without modifying the workspace

    Examples:
      | problem                      | options                                                                             |
      | an existing name             | --name orders --path schemas/user.schema.json --initial-version 0.5.0 --yes           |
      | a malformed source           | --name user --path schemas/broken.schema.json --initial-version 0.5.0 --yes           |
      | a missing file               | --name user --path missing.json --initial-version 0.5.0 --yes                        |
      | a validation bypass          | --name user --path schemas/user.schema.json --initial-version 0.5.0 --yes --skip-validation |
      | an already registered source | --name second --path schemas/order.schema.json --initial-version 0.5.0 --yes         |

  @R18-08
  Scenario: Look up one contract by its exact name in the terminal
    Given a workspace tracking Orders at 1.0.0
    And the workspace also tracks orders-archive and users
    When I run "contractual contract list orders"
    Then the terminal lists only orders at 1.0.0 as Git-only

  @R18-07 @R18-09
  Scenario: List and filter contracts in a script
    Given a workspace tracking Orders at 1.0.0
    And a second registration for users
    When I run "contractual contract list orders --json"
    Then only the Orders JSON Schema is listed at 1.0.0

  @R18-10
  Scenario: A legacy list is not a workspace
    Given contractual.yaml declares "contracts: []"
    When I run "contractual contract list"
    Then the command reports a configuration error
