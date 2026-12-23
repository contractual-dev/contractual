@regression @bridge
Feature: Locate a contract from the path in its project configuration
  A contract owner can name one document directly or describe a set of files with a glob.

  Scenario Outline: Locate the order document using <selector>
    Given the only document in the schemas directory is order.json
    When I resolve "<path>" for the order JSON Schema
    Then the search returns exactly one contract
    And its absolute path is the repository root joined with "schemas/order.json"

    @R13C-14
    Examples:
      | selector           | path                     |
      | alternative names  | schemas/{order,other}.j* |

    @R13C-15
    Examples:
      | selector            | path                             |
      | nested alternatives | schemas/{order,{other,third}}.j* |

    @R13C-16
    Examples:
      | selector         | path                       |
      | an extended glob | schemas/@(order\|other).j* |

    @R13C-17
    Examples:
      | selector          | path               |
      | a character class | schemas/[o]rder.j* |

  @R13C-23
  Scenario: An exact path keeps even deeply nested braces in the filename
    Given the order schema is in "schemas" with 40 pairs of braces around "order" before the .json extension
    When I look it up by its literal relative path
    Then the first resolved path is the absolute path of that file with all 80 braces intact

  @R13C-18
  Scenario: One extra wildcard takes the resolved path over the length limit
    Given the OpenAPI path consists of enough x characters and a final "*" to reach 1024 characters including the repository root and separator
    When I resolve that glob
    Then the resolver accepts the path
    When I resolve it with another "*" at the end
    Then the resolver raises a configuration error
    And the diagnostic contains "1024 characters"

  @R13C-19
  Scenario: The maximum nesting depth itself is allowed
    Given the OpenAPI path wraps x in 32 nested pairs of braces followed by a wildcard
    When I resolve that glob
    Then the resolver accepts the path

  Scenario Outline: <notation> keeps braces literal inside a glob
    Given the OpenAPI path starts with <prefix> and ends in "*"
    When I resolve that glob
    Then the resolver accepts the path

    @R13C-20
    Examples:
      | notation         | prefix                                        |
      | A leading escape | 40 copies of \\{, then x, then 40 copies of \\} |

    @R13C-21
    Examples:
      | notation       | prefix                                                     |
      | Double quoting | x surrounded by 40 pairs of braces, all inside double quotes |

    @R13C-22
    Examples:
      | notation          | prefix                                   |
      | A character class | 40 opening braces inside square brackets |
