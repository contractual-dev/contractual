@regression @policy
Feature: Read contract types back from YAML fixtures
  These examples inspect the fixture files directly. They do not run CLI validation.

  Background:
    Given .contractual/versions.json contains an empty object

  @R13C-29
  Scenario: Events API is declared as AsyncAPI
    Given contractual.yaml declares "events" of type "asyncapi" at specs/events.yaml
    And that file describes "Events API" version 1.0.0 with AsyncAPI 2.6.0 and empty channels
    When I read contractual.yaml as YAML
    Then the first contract's type is "asyncapi"

  @R13C-30
  Scenario: Data Contract is declared as ODCS
    Given contractual.yaml declares "data-contract" of type "odcs" at contracts/data.yaml
    And that file describes "Data Contract" version 1.0.0 with dataContractSpecification 1.0.0
    When I read contractual.yaml as YAML
    Then the first contract's type is "odcs"
