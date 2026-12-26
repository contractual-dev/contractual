@regression @cli
Feature: Check whether existing clients can still use the order schema
  The team compares its working copy with the last snapshot before accepting a change.

  @R03-01
  Scenario: There is no previous version to compare
    Given I have just added order-schema and have no snapshot for it
    When I run "contractual breaking"
    Then the command succeeds
    And Contractual reports no changes detected

  @R03-04
  Scenario: The working copy still matches the snapshot
    Given order-schema is unchanged since its 1.0.0 snapshot
    When I run "contractual breaking"
    Then the command succeeds
    And the report shows no outstanding breaking change

  @R03-03
  Scenario: Older clients can omit the new tracking number
    Given I have added optional tracking_number to order-schema since its 1.0.0 snapshot
    When I run "contractual breaking"
    Then the command succeeds
    And the report describes the change as minor or non-breaking

  @R03-02
  Scenario: An order no longer carries the customer's email
    Given I have removed customer_email from order-schema since its 1.0.0 snapshot
    When I run "contractual breaking"
    Then the command exits with code 1
    And the report flags a breaking change

  @R03-06
  Scenario: Clients expecting a string now receive a number
    Given the 1.0.0 snapshot of order-schema defines amount as a string
    And the working copy defines amount as a number
    When I run "contractual breaking"
    Then the command exits with code 1
    And the report mentions a breaking change or a type change

  @R03-05
  Scenario: A review tool can read the details of a field removal
    Given I have removed customer_email from order-schema since its 1.0.0 snapshot
    When I run "contractual breaking --format json"
    Then the JSON report marks hasBreaking as true
    And the first entry in the results list includes both changes and a summary

  @R03-07
  Scenario: A change to orders does not block a review of users
    Given order-schema and user-schema each have a 1.0.0 snapshot
    And I have removed customer_email only from order-schema
    When I run "contractual breaking --contract user-schema"
    Then the command succeeds

  @R03-08
  Scenario: The team has opted out of compatibility checks for orders
    Given order-schema has breaking checks disabled
    And I have removed customer_email since its 1.0.0 snapshot
    When I run "contractual breaking"
    Then the command succeeds
    And Contractual reports no changes detected
