@regression @bridge
Feature: Review a change to how a JSON Schema combines constraints
  The comparison reports the version impact of the change in the direction proposed.

  Scenario Outline: Introduce a boolean branch alongside the string and number branches of <choice>
    Given the published <choice> lists a string schema and a number schema
    When I compare it with a proposal that appends a boolean schema
    Then the version classification is "major"

    @R14S-30
    Examples:
      | choice |
      | anyOf  |

    @R14S-32
    Examples:
      | choice |
      | oneOf  |

  Scenario Outline: Withdraw the boolean branch from <choice>
    Given the published <choice> lists a string schema, a number schema and a boolean schema
    When I compare it with a proposal that keeps the first two branches
    Then the version classification is "minor"

    @R14S-31
    Examples:
      | choice |
      | anyOf  |

    @R14S-33
    Examples:
      | choice |
      | oneOf  |

  @R14S-34
  Scenario: Apply a second object schema to every value
    Given allOf contains one object schema declaring "a" as a string
    When I compare it with a revision that also applies an object schema declaring "b" as a number
    Then the version classification is "major"

  @R14S-35
  Scenario: Stop applying the constraint on the second property
    Given allOf combines an object schema declaring "a" as a string with another declaring "b" as a number
    When I compare it with a revision that keeps only the schema for "a"
    Then the version classification is "minor"

  @R14S-36
  Scenario: A different set of values would be excluded
    Given the published schema excludes strings with the "not" keyword
    When I compare it with a revision that excludes numbers instead
    Then the version classification is "major"

  @R14S-37
  Scenario: Card payments start requiring an address
    Given a payment has independent string fields "creditCard" and "billingAddress"
    When I compare it with a proposal that uses dependentRequired to require "billingAddress" whenever "creditCard" is present
    Then the version classification is "major"

  @R14S-38
  Scenario: A client may now provide a card without an address
    Given a payment has string fields "creditCard" and "billingAddress" linked by dependentRequired
    And supplying "creditCard" requires "billingAddress"
    When I compare it with a proposal that drops that dependency and retains both fields
    Then the version classification is "minor"
