@acceptance @integration @I1
Feature: Decide what belongs to the workspace from the supplied documents

  @C03
  Scenario: Resolve competing entrypoints explicitly
    Given Payments has both openapi.yaml and schema.json at its root
    When I resolve the entrypoint with no override
    Then the result identifies both candidates as ambiguous
    When the project explicitly selects schema.json
    Then Payments is recognized as JSON Schema with schema.json as its entrypoint

  @C01 @C03
  Scenario: Only valid document versions are suggested
    Given the OpenAPI document version is "next"
    When I request the initial version choices
    Then the choices include 0.1.0 and a custom version
    And "next" is not offered as a version

  @C02
  Scenario: Several services can consume the same package
    Given Payments is a local contract without a package manifest
    And its owner declares that it provides Payments
    And Checkout consumes Payments and "@acme/inventory-api"
    And Reporting also consumes "@acme/inventory-api"
    When I validate these declarations
    Then both consumers are valid
    And Payments remains the only local contract and stays Git-only

  @C02
  Scenario Outline: Invalid service declarations explain what to fix
    Given a project with <problem>
    When I validate the service declarations
    Then validation fails and identifies <problem>

    Examples:
      | problem                                              |
      | a service with no name                               |
      | two services named checkout                          |
      | checkout consuming payments-api twice                |
      | a service providing the same local contract twice    |
      | checkout consuming the malformed name "@/orders-api" |
      | a service claiming to provide an unknown contract    |

  @C05
  Scenario Outline: Only references to the selected contract prevent removal
    Given Payments and Orders are local contracts
    And the only reference is <reference>
    When I check whether Payments can leave the project
    Then the decision is <decision>

    Examples:
      | reference                            | decision |
      | a pending changeset for both         | block    |
      | a service that provides Payments     | block    |
      | a service that consumes Payments     | block    |
      | a pending changeset for Orders alone | allow    |
      | a service that consumes Orders       | allow    |

  @C09
  Scenario: Report drift before attempting repair
    Given the Payments version is 2.4.0 and its npm manifest says 2.3.0
    And OpenAPI synchronization is disabled
    When I validate the supplied version fields
    Then validation fails with both versions and guidance to sync Payments
    And the proposed repair changes only the npm version to 2.4.0
