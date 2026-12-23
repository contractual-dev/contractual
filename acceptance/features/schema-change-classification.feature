@regression @bridge
Feature: Decide the version impact of a proposed JSON Schema edit
  The published schema is the starting point. Reversing an edit can change the recommendation.

  @R14S-01
  Scenario: An untouched object gives the reviewer an empty change list
    Given the published object declares a single string property "name"
    When I compare the published schema with an identical copy
    Then the version classification is "equal"
    And there are no change traces

  @R14S-02
  Scenario: An unchanged contract retains its published version
    Given version 1.0.0 accepts a string
    When I compare the published schema with an identical copy
    Then the version classification is "equal"
    And the proposed version has exactly these components
      | major | minor | patch | version |
      | 1     | 0     | 0     | 1.0.0   |

  Scenario Outline: Decide the next version when a string contract <edit>
    Given version 1.0.0 accepts a string
    When I compare it with a proposal that accepts <values>
    Then the version classification is "<impact>"
    And the proposed version string is "<next>"

    @R14S-03
    Examples:
      | edit                  | values                           | impact | next  |
      | specifies email syntax | strings with the "email" format | patch  | 1.0.1 |

    @R14S-06
    Examples:
      | edit                  | values       | impact | next  |
      | switches to numbers   | numbers only | major  | 2.0.0 |

    @R14S-08
    Examples:
      | edit                 | values             | impact | next  |
      | also accepts numbers | strings or numbers | minor  | 1.1.0 |

  Scenario Outline: A revision of the email format <edit>
    Given version 1.0.0 describes a string with format "email"
    When I compare it with a string schema <proposal>
    Then the version classification is "patch"

    @R14S-04
    Examples:
      | edit                   | proposal          |
      | drops the format hint  | without a format  |

    @R14S-05
    Examples:
      | edit                     | proposal          |
      | substitutes a URI hint   | with format "uri" |

  @R14S-07
  Scenario: Existing clients could have supplied a number
    Given the published type accepts both strings and numbers
    When I compare it with a proposal that accepts strings only
    Then the version classification is "major"

  Scenario Outline: Review a change to the contact fields when <edit>
    Given the published object has <before>
    When I compare it with an object that has <after>
    Then the version classification is "<impact>"

    @R14S-09
    Examples:
      | edit            | before                          | after                                          | impact |
      | email is added  | an optional string field "name" | optional string fields "name" and "email"      | minor  |

    @R14S-10
    Examples:
      | edit             | before                                    | after                           | impact |
      | email is removed | optional string fields "name" and "email" | an optional string field "name" | major  |

    @R14S-11
    Examples:
      | edit                  | before                          | after                          | impact |
      | name becomes required | an optional string field "name" | a required string field "name" | major  |

    @R14S-12
    Examples:
      | edit                  | before                         | after                           | impact |
      | name becomes optional | a required string field "name" | an optional string field "name" | minor  |

  Scenario Outline: Reassess the allowed string values when <edit>
    Given the published schema permits <before>
    When I compare it with a proposal that permits <after>
    Then the version classification is "<impact>"

    @R14S-13
    Examples:
      | edit              | before          | after                | impact |
      | a choice is added | only "a" or "b" | only "a", "b" or "c" | minor  |

    @R14S-14
    Examples:
      | edit                | before               | after           | impact |
      | a choice is removed | only "a", "b" or "c" | only "a" or "b" | major  |

    @R14S-15
    Examples:
      | edit                    | before     | after           | impact |
      | a fixed list is imposed | any string | only "a" or "b" | major  |

    @R14S-16
    Examples:
      | edit                   | before          | after      | impact |
      | the list is withdrawn  | only "a" or "b" | any string | minor  |

  Scenario Outline: Move the lower bound on a number from <before> to <after>
    Given the published schema accepts numbers starting at <before>
    When I compare it with a proposal that sets minimum to <after>
    Then the version classification is "<impact>"

    @R14S-17
    Examples:
      | before | after | impact |
      | 0      | 10    | major  |

    @R14S-18
    Examples:
      | before | after | impact |
      | 10     | 0     | minor  |

  Scenario Outline: Tighten <bound> on a list of strings
    Given the published array of strings has <bound> set to <before>
    When I compare it with a proposal that sets <bound> to 5
    Then the version classification is "major"

    @R14S-19
    Examples:
      | bound    | before |
      | minItems | 1      |

    @R14S-20
    Examples:
      | bound    | before |
      | maxItems | 10     |

  Scenario Outline: Review a revision that <after> on an object with a name
    Given an object declares a string property "name" and <before>
    When I compare it with the same object that <after>
    Then the version classification is "<impact>"

    @R14S-21
    Examples: Close the object
      | before                      | after                             | impact |
      | omits additionalProperties  | sets additionalProperties to false | major  |

    @R14S-22
    Examples: Reopen the object
      | before                             | after                       | impact |
      | sets additionalProperties to false | omits additionalProperties  | minor  |

  Scenario Outline: Editing the <field> of a string affects the patch version
    Given a published string schema with <field> set to <before>
    When I compare it with the same schema where <field> is <after>
    Then the version classification is "patch"

    @R14S-23
    Examples:
      | field       | before            | after             |
      | description | "Old description" | "New description" |

    @R14S-24
    Examples:
      | field | before      | after       |
      | title | "Old title" | "New title" |

    @R14S-25
    Examples:
      | field   | before | after |
      | default | "old"  | "new" |

    @R14S-26
    Examples:
      | field    | before  | after   |
      | examples | ["old"] | ["new"] |

  Scenario Outline: Mark a string as <annotation> without changing its type
    Given the published string schema has no annotations
    When I compare it with a proposal that sets <annotation> to true
    Then the version classification is "patch"

    @R14S-27
    Examples:
      | annotation |
      | deprecated |

    @R14S-28
    Examples:
      | annotation |
      | readOnly   |

    @R14S-29
    Examples:
      | annotation |
      | writeOnly  |
