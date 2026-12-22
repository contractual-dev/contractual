@regression @bridge
Feature: Classify JSON Schema edits using the Strands comparison rules

  @R14S-01
  Scenario: An identical object has no differences
    Given an object schema with a string property "name"
    When I compare it with itself
    Then the version classification is "equal" and there are no traces

  @R14S-02
  Scenario: An unchanged string keeps its current version
    Given a string schema at version 1.0.0
    When I compare it with itself
    Then the version classification is "equal"
    And newVersion is exactly
      | major | minor | patch | version |
      | 1     | 0     | 0     | 1.0.0   |

  @R14S-03
  Scenario: Add an email format
    Given a string schema at version 1.0.0
    When I compare it with a string formatted as email
    Then the version classification is "patch"
    And the new version string is "1.0.1"

  @R14S-04
  Scenario: Remove the email format
    Given a string formatted as email at version 1.0.0
    When I compare it with a string without a format
    Then the version classification is "patch"

  @R14S-05
  Scenario: Change email to URI
    Given a string formatted as email at version 1.0.0
    When I compare it with a string with format "uri"
    Then the version classification is "patch"

  @R14S-06
  Scenario: Replace strings with numbers
    Given a string schema at version 1.0.0
    When I compare it with a number schema
    Then the version classification is "major"
    And the new version string is "2.0.0"

  @R14S-07
  Scenario: Narrow a union to one type
    Given a type array allowing string and number
    When I compare it with a schema allowing only string
    Then the version classification is "major"

  @R14S-08
  Scenario: Widen a type to accept numbers too
    Given a string schema at version 1.0.0
    When I compare it with a type array allowing string and number
    Then the version classification is "minor"
    And the new version string is "1.1.0"

  @R14S-09
  Scenario: Add an optional property
    Given an object with a string property "name"
    When I compare it with the same object plus a string property "email"
    Then the version classification is "minor"

  @R14S-10
  Scenario: Remove an optional property
    Given an object with string properties "name" and "email"
    When I compare it with the same object without "email"
    Then the version classification is "major"

  @R14S-11
  Scenario: Require a name
    Given an object with an optional string property "name"
    When I compare it with the same object requiring "name"
    Then the version classification is "major"

  @R14S-12
  Scenario: Make the name optional
    Given an object with a required string property "name"
    When I compare it with the same object without a required list
    Then the version classification is "minor"

  @R14S-13
  Scenario: Extend an enumeration
    Given a string limited to "a" and "b"
    When I compare it with a string limited to "a", "b" and "c"
    Then the version classification is "minor"

  @R14S-14
  Scenario: Remove an enumeration value
    Given a string limited to "a", "b" and "c"
    When I compare it with a string limited to "a" and "b"
    Then the version classification is "major"

  @R14S-15
  Scenario: Restrict an unrestricted string
    Given an unrestricted string
    When I compare it with a string limited to "a" and "b"
    Then the version classification is "major"

  @R14S-16
  Scenario: Drop an enumeration
    Given a string limited to "a" and "b"
    When I compare it with an unrestricted string
    Then the version classification is "minor"

  @R14S-17
  Scenario: Increase a numeric minimum
    Given a number with minimum 0
    When I compare it with a number with minimum 10
    Then the version classification is "major"

  @R14S-18
  Scenario: Decrease a numeric minimum
    Given a number with minimum 10
    When I compare it with a number with minimum 0
    Then the version classification is "minor"

  @R14S-19
  Scenario: Raise the minimum item count
    Given an array of strings with minItems 1
    When I compare it with the same array with minItems 5
    Then the version classification is "major"

  @R14S-20
  Scenario: Reduce the maximum item count
    Given an array of strings with maxItems 10
    When I compare it with the same array with maxItems 5
    Then the version classification is "major"

  @R14S-21
  Scenario: Forbid additional properties
    Given an object with a string property "name"
    When I compare it with the same object with additionalProperties false
    Then the version classification is "major"

  @R14S-22
  Scenario: Allow additional properties again
    Given an object with a string property "name" and additionalProperties false
    When I compare it with the same object without additionalProperties
    Then the version classification is "minor"

  Scenario Outline: Change the string's <keyword> annotation
    Given a string schema with <keyword> <original>
    When I compare it with the same schema with <keyword> <updated>
    Then the version classification is "patch"

    @R14S-23
    Examples:
      | keyword     | original          | updated           |
      | description | "Old description" | "New description" |

    @R14S-24
    Examples:
      | keyword     | original          | updated           |
      | title       | "Old title"       | "New title"       |

    @R14S-25
    Examples:
      | keyword     | original          | updated           |
      | default     | "old"             | "new"             |

    @R14S-26
    Examples:
      | keyword     | original          | updated           |
      | examples    | ["old"]           | ["new"]           |

    @R14S-27
    Examples:
      | keyword     | original          | updated           |
      | deprecated  | absent            | true              |

    @R14S-28
    Examples:
      | keyword     | original          | updated           |
      | readOnly    | absent            | true              |

    @R14S-29
    Examples:
      | keyword     | original          | updated           |
      | writeOnly   | absent            | true              |
