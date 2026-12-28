@regression @cli
Feature: Find out which existing orders a schema edit could affect
  The project tracks schemas/order.json as order-schema.
  Its reference is the saved Order schema at 1.0.0 unless this is the first version.

  Scenario Outline: Check what is no longer allowed in <field>
    Given the proposed Order schema <edit>
    When I run "contractual breaking --format json"
    Then the command exits with code 1 and reports hasBreaking as true
    And a breaking "<category>" finding points to a path containing "<field>"

    @R09-01
    Examples: Contact details
      | field          | edit                 | category         |
      | customer_email | drops customer_email | property-removed |

    @R09-06
    Examples: Merchant extensions
      | field    | edit                               | category                     |
      | metadata | disallows extra fields in metadata | additional-properties-denied |

  @R09-02
  Scenario: Orders submitted without an email used to be valid
    Given the proposed Order schema makes customer_email mandatory
    When I run "contractual breaking --format json"
    Then the command exits with code 1 and reports hasBreaking as true
    And a breaking "required-added" finding at "/required" names "customer_email" in its message

  @R09-03
  Scenario: A total sent as text no longer matches the expected amount
    Given the proposed Order schema changes amount from string to number
    When I run "contractual breaking --format json"
    Then the command exits with code 1 and reports hasBreaking as true
    And a breaking "type-changed" finding points to a path containing "amount"
    And its message mentions the type or describes a string followed by a number

  Scenario Outline: The team <edit> the order status "<value>"
    Given the proposed Order schema <edit> the status "<value>"
    When I run "contractual breaking --format json"
    Then the command exits with code <code> and reports hasBreaking as <breaks>
    And the "<category>" finding has severity "<severity>" and a path containing "status"
    And its message names "<value>"

    @R09-04
    Examples: A status already in use disappears
      | edit    | value     | code | breaks | category           | severity |
      | removes | delivered | 1    | true   | enum-value-removed | breaking |

    @R09-08
    Examples: A cancellation status becomes available
      | edit | value     | code | breaks | category         | severity     |
      | adds | cancelled | 0    | false  | enum-value-added | non-breaking |

  @R09-05
  Scenario: Shorter text limits put existing shipping details at risk
    Given the proposed Order schema cuts ZIP codes from 10 to 5 characters and notes from 500 to 200
    When I run "contractual breaking --format json"
    Then the command exits with code 1 and reports hasBreaking as true
    And a breaking "constraint-tightened" finding mentions "maxLength" or a constraint

  Scenario Outline: Locate the affected field inside <container>
    Given the proposed Order schema <edit>
    When I run "contractual breaking --format json"
    Then the command exits with code 1 and reports hasBreaking as true
    And the path for "<category>" contains both "<container>" and "<field>"

    @R09-13
    Examples: A shorter postal code
      | container        | field | category             | edit                                                  |
      | shipping_address | zip   | constraint-tightened | cuts the ZIP code limit alone from 10 to 5 characters |

    @R09-14
    Examples: A numeric product identifier
      | container | field | category     | edit                                      |
      | items     | sku   | type-changed | changes each item SKU from text to number |

  @R09-07
  Scenario: Older orders need no tracking number
    Given the proposed Order schema adds an optional tracking_number
    When I run "contractual breaking --format json"
    Then the command exits with code 0 and reports hasBreaking as false
    And a non-breaking "property-added" finding points to a path containing "tracking_number"
    And the summary counts at least one non-breaking change and no breaks

  @R09-09
  Scenario: Clarifying how orders work calls for a patch
    Given the proposed Order schema revises the description only
    When I run "contractual breaking --format json"
    Then the command exits with code 0 and reports hasBreaking as false
    And the "description-changed" finding has severity "patch"
    And the summary counts at least one patch and no breaks

  @R09-11
  Scenario: A reviewer can see more than the first incompatibility
    Given the proposed Order schema makes id numeric, drops amount and removes the shipped and delivered statuses
    When I run "contractual breaking --format json"
    Then the command exits with code 1 and reports hasBreaking as true
    And at least two breaking findings include "type-changed" plus "enum-value-removed" or "property-removed"

  @R09-12
  Scenario: Safe additions remain visible when another edit blocks the release
    Given the proposed Order schema makes id numeric while adding tracking_number and the cancelled status
    When I run "contractual breaking --format json"
    Then the command exits with code 1 and reports hasBreaking as true
    And the summary counts both breaking and non-breaking changes

  @R09-10
  Scenario: A clean checkout has nothing to review
    Given the working Order schema matches the saved version
    When I run "contractual breaking --format json"
    Then the command exits with code 0 and reports hasBreaking as false
    And the first result has no changes and zero counts for breaking, non-breaking and patch

  @R09-15
  Scenario: The team checks orders before its first release
    Given the project tracks the original Order schema without a snapshot
    When I run "contractual breaking --format json"
    Then the command succeeds
    And the report sets hasBreaking to false with no changes in the first result, if present

  @R09-16
  Scenario: The team has opted orders out of compatibility checks
    Given the project disables breaking checks for order-schema and the proposed schema drops customer_email
    When I run "contractual breaking"
    Then the command succeeds and prints "No changes detected"
