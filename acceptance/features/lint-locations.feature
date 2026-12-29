@acceptance @cli @J1 @C06 @A28
Feature: Follow lint findings back to the source

  Scenario: Open the Order warnings in the original JSON Schema
    Given the Order schema declares a typed status enum and a custom currency format
    When I lint Orders in the terminal and as JSON
    Then both reports point to the status and currency definitions that caused the warnings

  Scenario: Distinguish the document root from an empty property name
    Given an untitled schema with a custom format under an empty property and "a/b~c"
    When I lint Orders in the terminal and as JSON
    Then the missing title points to the whole document
    And the format warning resolves through both literal property names

  Scenario: Follow an OpenAPI error into a referenced file
    Given Payments references a Money document with a nonnumeric minimum length
    When I lint Payments in the terminal and as JSON
    Then both reports identify the invalid value in Money.yaml
