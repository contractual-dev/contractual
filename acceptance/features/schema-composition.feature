@regression @bridge
Feature: Compare compound schemas and dependent requirements using Strands

  Scenario Outline: Change <keyword> from <before> to <after>
    Given a schema whose <keyword> branches have types <before> in that order
    When I compare it with the same keyword listing <after>
    Then the version classification is "<classification>"

    @R14S-30
    Examples:
      | keyword | before                  | after                   | classification |
      | anyOf   | string, number          | string, number, boolean | major          |

    @R14S-31
    Examples:
      | keyword | before                  | after                   | classification |
      | anyOf   | string, number, boolean | string, number          | minor          |

    @R14S-32
    Examples:
      | keyword | before                  | after                   | classification |
      | oneOf   | string, number          | string, number, boolean | major          |

    @R14S-33
    Examples:
      | keyword | before                  | after                   | classification |
      | oneOf   | string, number, boolean | string, number          | minor          |

  @R14S-34
  Scenario: Add a second allOf member
    Given an allOf containing one object with string property "a"
    When I compare it with an allOf that appends an object with numeric property "b"
    Then the version classification is "major"

  @R14S-35
  Scenario: Remove the second allOf member
    Given an allOf containing an object with string property "a" and another with numeric property "b"
    When I compare it with an allOf containing only the first object
    Then the version classification is "minor"

  @R14S-36
  Scenario: Change the excluded type
    Given a schema using "not" to exclude strings
    When I compare it with a schema using "not" to exclude numbers
    Then the version classification is "major"

  @R14S-37
  Scenario: Require a billing address for a credit card
    Given an object with string properties "creditCard" and "billingAddress"
    When I add dependentRequired so "creditCard" requires "billingAddress" and compare the schemas
    Then the version classification is "major"

  @R14S-38
  Scenario: Drop the billing address requirement
    Given an object with string properties "creditCard" and "billingAddress"
    And dependentRequired makes "billingAddress" mandatory when "creditCard" is present
    When I remove dependentRequired and compare the schemas
    Then the version classification is "minor"
