@regression @bridge
Feature: Read Strands change traces, computed versions and compatibility verdicts

  @R14S-39
  Scenario: Each change trace describes both sides of the comparison
    Given a string schema
    When I compare it with a number schema
    Then the result contains at least one trace
    And each trace has "left", "right" and "compatibility" fields
    And every compatibility value is "incompatible", "compatible" or "unknown"

  @R14S-40
  Scenario: Replacing strings with numbers produces an incompatible trace
    Given a string schema
    When I compare it with a number schema
    Then at least one trace has compatibility "incompatible"

  @R14S-41
  Scenario: Allowing numbers alongside strings produces a compatible trace
    Given a string schema
    When I compare it with a type array allowing string and number
    Then at least one trace has compatibility "compatible"

  Scenario Outline: Compute <version> from version 1.2.3
    Given <original> at version 1.2.3
    When I compare it with <updated>
    Then newVersion is exactly
      | major   | minor   | patch   | version   |
      | <major> | <minor> | <patch> | <version> |

    @R14S-42
    Examples:
      | original                        | updated                                 | major | minor | patch | version |
      | a string schema                 | a number schema                         | 2     | 0     | 0     | 2.0.0   |

    @R14S-43
    Examples:
      | original                        | updated                                 | major | minor | patch | version |
      | a string schema                 | a type array allowing string and number | 1     | 3     | 0     | 1.3.0   |

    @R14S-44
    Examples:
      | original                        | updated                                 | major | minor | patch | version |
      | a string with description "old" | a string with description "new"         | 1     | 2     | 4     | 1.2.4   |

  @R14S-45
  Scenario: A leading v in the current version is accepted
    Given a string schema with current version "v1.2.3"
    When I compare it with a number schema
    Then the new version string is "2.0.0"

  @R14S-46
  Scenario: Without a starting version there is no computed version
    Given a string schema without a current version
    When I compare it with a number schema
    Then newVersion is null

  Scenario Outline: Check compatibility when <change>
    Given <original>
    When I check its compatibility with <updated>
    Then the compatibility verdict is "<verdict>"

    @R14S-47
    Examples:
      | change                  | original                        | updated                                 | verdict      |
      | the type changes        | a string schema                 | a number schema                         | incompatible |

    @R14S-48
    Examples:
      | change                  | original                        | updated                                 | verdict      |
      | the type widens         | a string schema                 | a type array allowing string and number | compatible   |

    @R14S-49
    Examples:
      | change                  | original                        | updated                                 | verdict      |
      | the description changes | a string with description "old" | a string with description "new"         | compatible   |

    @R14S-50
    Examples:
      | change                  | original                        | updated                                 | verdict      |
      | nothing changes         | a string schema                 | itself                                  | compatible   |
