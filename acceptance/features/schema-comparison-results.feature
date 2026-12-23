@regression @bridge
Feature: Read a JSON Schema comparison before choosing a release
  Reviewers can examine the reasons for a change, ask for the next version,
  or request just the compatibility verdict.

  @R14S-39
  Scenario: Follow a change from the old schema to the proposed schema
    Given a contract currently accepts strings
    When I compare it with a revision accepting only numbers
    Then the comparison provides at least one change trace
    And each trace contains a "left" field
    And each trace contains a "right" field
    And each trace contains a "compatibility" field
    And each compatibility value is "compatible", "incompatible" or "unknown"

  Scenario Outline: Find a reason for the verdict when a revision <change>
    Given a contract currently accepts strings
    When I compare it with a revision accepting <values>
    Then at least one change trace is marked "<verdict>"

    @R14S-40
    Examples:
      | change                        | values       | verdict      |
      | replaces strings with numbers | only numbers | incompatible |

    @R14S-41
    Examples:
      | change                         | values             | verdict    |
      | adds another permitted type    | strings or numbers | compatible |

  Scenario Outline: Read the next version after <change> in 1.2.3
    Given version 1.2.3 of the contract describes <published>
    When I compare it with a proposal describing <proposed>
    Then the proposed version has exactly these components
      | major   | minor   | patch   | version   |
      | <major> | <minor> | <patch> | <version> |

    @R14S-42
    Examples:
      | change           | published | proposed | major | minor | patch | version |
      | replacing a type | a string  | a number | 2     | 0     | 0     | 2.0.0   |

    @R14S-43
    Examples:
      | change             | published | proposed             | major | minor | patch | version |
      | widening the type  | a string  | a string or a number | 1     | 3     | 0     | 1.3.0   |

    @R14S-44
    Examples:
      | change                 | published                       | proposed                        | major | minor | patch | version |
      | editing a description  | a string with description "old" | a string with description "new" | 1     | 2     | 4     | 1.2.4   |

  @R14S-45
  Scenario: The published version includes a tag prefix
    Given a string contract whose current version is "v1.2.3"
    When I compare it with a revision accepting only numbers
    Then the proposed version string is "2.0.0"

  @R14S-46
  Scenario: A breaking change alone does not supply a starting version
    Given a string contract with no current version
    When I compare it with a revision accepting only numbers
    Then the comparison returns null for "newVersion"

  Scenario Outline: Request a compatibility verdict for <change>
    Given the current contract describes <published>
    When I request the compatibility verdict for a revision describing <proposed>
    Then the verdict is "<verdict>"

    @R14S-47
    Examples:
      | change            | published | proposed | verdict      |
      | a type replacement | a string | a number | incompatible |

    @R14S-48
    Examples:
      | change             | published | proposed             | verdict    |
      | a type extension   | a string  | a string or a number | compatible |

    @R14S-49
    Examples:
      | change                   | published                       | proposed                        | verdict    |
      | a documentation change   | a string with description "old" | a string with description "new" | compatible |

    @R14S-50
    Examples:
      | change           | published | proposed | verdict    |
      | an unchanged copy | a string | a string | compatible |
