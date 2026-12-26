@acceptance @integration @I5
Feature: Distinguish a contract from an ordinary or damaged npm package
  Inventory pages, exact version metadata and available contents are supplied in memory.

  Scenario Outline: A marker identifies a candidate, verification identifies the contract
    Given an inventory entry for a scoped package without a prescribed name prefix
    When I classify a version with "<evidence>"
    Then the result is "<classification>"
    Examples:
      | evidence                                                          | classification                   |
      | an ordinary npm manifest without a marker                         | ordinary package                 |
      | a marker alone with no package read access                        | unverified candidate             |
      | a marker claiming a different entrypoint from contractual.json    | inconsistent artifact            |
      | a manifest claiming a payload digest inconsistent with its files  | integrity failure                |
      | a package version inconsistent with its contract version          | inconsistent artifact            |
      | a supported matching marker, manifest and verified payload        | verified contract                |
      | an unsupported artifact format                                    | unsupported artifact             |

  Scenario: Filter all accessible inventory pages before claiming a complete result
    Given two accessible inventory pages contain these verified contracts
      | page | package             | type        |
      | 1    | @acme/inventory-api | JSON Schema |
      | 1    | @other/payments-api | OpenAPI     |
      | 2    | @acme/payments-api  | OpenAPI     |
      | 2    | @acme/orders-api    | OpenAPI     |
    When the requested owner is acme, the type is OpenAPI and the name is payments-api
    Then the only match is @acme/payments-api from page 2
    And the coverage statement is limited to the accessible inventory
    When I keep owner acme and type OpenAPI but remove the name filter
    Then the results are @acme/payments-api and @acme/orders-api alone

  Scenario Outline: A failed inventory cannot establish an empty catalog
    Given the inventory has returned no verified matches
    When the provider reports "<condition>"
    Then discovery reports "<outcome>"
    Examples:
      | condition                 | outcome                |
      | every page was read       | successful empty result |
      | access denied             | denied                  |
      | inventory unsupported     | unsupported             |
      | rate limit reached        | rate limited            |
      | an unread subsequent page | incomplete              |

  Scenario Outline: Refuse a comparison that cannot establish compatibility
    Given two requested versions of the same npm package
    When one version has "<condition>"
    Then the comparison reports the reason it cannot finish
    And it supplies no successful compatibility verdict
    Examples:
      | condition                           |
      | an incompatible contract type       |
      | an unsupported format               |
      | an unknown structural analysis      |
