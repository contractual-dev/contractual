@regression @cli
Feature: Compare changes to the Order JSON Schema
  The legacy order-schema contract reads schemas/order.json.
  Unless this is its first version, the snapshot is order-base.json at 1.0.0.

  @R09-01
  Scenario: Remove the customer email field
    Given customer_email is removed
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And "property-removed" is breaking and its path contains "customer_email"

  @R09-02
  Scenario: Require a previously optional customer email
    Given customer_email becomes required
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And "required-added" is breaking at "/required" and its message names "customer_email"

  @R09-03
  Scenario: Change the amount type
    Given amount changes from a string to a number
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And "type-changed" is breaking and its path contains "amount"
    And the message mentions type or mentions string followed by number

  @R09-04
  Scenario: Narrow the order statuses
    Given the status enumeration loses "delivered"
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And "enum-value-removed" is breaking and its path contains "status"
    And the message names "delivered"

  @R09-05
  Scenario: Reduce the length limits
    Given the ZIP code limit falls to 5 characters and the notes limit falls to 200
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And "constraint-tightened" is breaking and its message mentions maxLength or constraint

  @R09-06
  Scenario: Disallow new metadata properties
    Given metadata stops allowing additional properties
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And "additional-properties-denied" is breaking and its path contains "metadata"

  @R09-07
  Scenario: Allow a tracking number
    Given tracking_number is added as an optional field
    When I run "contractual breaking --format json"
    Then the command exits with 0 and the JSON report sets hasBreaking to false
    And "property-added" is non-breaking and its path contains "tracking_number"
    And the summary counts at least one non-breaking change and zero breaking changes

  @R09-08
  Scenario: Extend the order statuses
    Given the status enumeration gains "cancelled"
    When I run "contractual breaking --format json"
    Then the command exits with 0 and the JSON report sets hasBreaking to false
    And "enum-value-added" is non-breaking and its path contains "status"
    And the message names "cancelled"

  @R09-09
  Scenario: Edit only the description
    Given the description changes
    When I run "contractual breaking --format json"
    Then the command exits with 0 and the JSON report sets hasBreaking to false
    And "description-changed" has patch severity
    And the summary counts at least one patch and zero breaking changes

  @R09-10
  Scenario: Compare identical orders
    Given the current schema matches the snapshot
    When I run "contractual breaking --format json"
    Then the command exits with 0 and the JSON report sets hasBreaking to false
    And the first result has no changes and zero breaking, non-breaking and patch counts

  @R09-11
  Scenario: Report multiple breaks together
    Given the order ID becomes numeric, statuses are removed and properties disappear
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And at least two breaking findings include "type-changed" and either "enum-value-removed" or "property-removed"

  @R09-12
  Scenario: Keep compatible findings beside breaking ones
    Given the ID type changes while tracking_number and a status are added
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And the summary counts at least one breaking and at least one non-breaking change

  @R09-13
  Scenario: Locate a tighter nested ZIP code limit
    Given shipping_address.zip has its maximum length reduced from 10 to 5
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And a "constraint-tightened" path contains both "shipping_address" and "zip"

  @R09-14
  Scenario: Locate the changed type inside a line item
    Given each item SKU changes from a string to a number
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And a "type-changed" path contains both "items" and "sku"

  @R09-15
  Scenario: Check the first Order schema
    Given there is no previous Order snapshot
    When I run "contractual breaking --format json"
    Then the command exits with 0 and the JSON report sets hasBreaking to false
    And if results are present the first one has no changes

  @R09-16
  Scenario: Skip a disabled breaking check
    Given order-schema has breaking checks disabled and customer_email is removed
    When I run "contractual breaking"
    Then the command exits with 0 and stdout contains "No changes detected"
