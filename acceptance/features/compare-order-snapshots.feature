@regression @cli
Feature: Review an edit to orders before preparing a release

  Background:
    Given order-schema at schemas/order.json has a saved copy of the original Order schema at 1.0.0

  @R16-01
  Scenario: The checkout still matches the last release
    Given the working file contains the original Order schema
    When I run "contractual diff"
    Then the command succeeds and prints "no changes"

  @R16-02
  Scenario: A reviewer can tell which contract lost a field
    Given the working Order schema omits customer_email
    When I run "contractual diff"
    Then the command succeeds and the output names "order-schema" and mentions "breaking"

  @R16-03
  Scenario: A script can collect the report even when the edit breaks compatibility
    Given the working Order schema omits customer_email
    When I run "contractual diff"
    Then the command succeeds
    And the terminal output mentions "breaking"

  @R16-04
  Scenario: Review orders separately from pending edits to the user schema
    Given the working Order schema omits customer_email
    And user-schema also starts from the Order snapshot at 1.0.0 but adds an optional tracking_number
    When I run "contractual diff --contract order-schema"
    Then the command succeeds and the output includes "order-schema" but omits "user-schema"

  @R16-05
  Scenario: A release tool can read the comparison as JSON
    Given the working Order schema omits customer_email
    When I run "contractual diff --format json"
    Then the command succeeds
    And the only order-schema finding in the JSON report is "breaking" at "/properties/customer_email"
    And the order-schema report counts one breaking change and suggests a major bump

  Scenario Outline: Review just the <severity> findings
    Given the working Order schema adds optional tracking_number
    And I also remove customer_email from the working Order schema
    When I run "contractual diff --severity <severity> --format json"
    Then the command succeeds
    And the only order-schema finding in the JSON report is "<severity>" at "<path>"

    @R16-06
    Examples: A customer detail disappears
      | severity | path                       |
      | breaking | /properties/customer_email |

    @R16-07
    Examples: An optional shipment detail appears
      | severity     | path                        |
      | non-breaking | /properties/tracking_number |

  @R16-08
  Scenario: A reviewer asks where the edit occurred
    Given the working Order schema omits customer_email
    When I run "contractual diff --verbose"
    Then the command succeeds and prints a "path:" label

  @R16-11
  Scenario: A project can exclude orders from the comparison
    Given the working Order schema omits customer_email
    And order-schema has "breaking: false" in contractual.yaml
    When I run "contractual diff"
    Then the command succeeds and mentions a disabled check, a skip or no changes

  Scenario Outline: Decide whether to allow a revision that <edit>
    Given the working Order schema <edit>
    When I run "contractual breaking"
    Then the command exits with code <code>

    @R16-14
    Examples: An existing field is gone
      | edit                 | code |
      | omits customer_email | 1    |

    @R16-15
    Examples: An optional field is new
      | edit                          | code |
      | adds optional tracking_number | 0    |

  @R16-16
  Scenario: Record the removal for the next release
    Given the working Order schema omits customer_email
    When I run "contractual changeset"
    Then the command succeeds and reports that it created a changeset

  @R16-17
  Scenario: Ask for a changeset before making any edits
    Given the working file contains the original Order schema
    When I run "contractual changeset"
    Then the command succeeds and the output contains "no change"
