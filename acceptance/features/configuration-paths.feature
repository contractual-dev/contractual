@regression @bridge
Feature: Resolve contract paths without counting literal braces as nested globs

  Scenario Outline: Find the order schema using <syntax>
    Given order-base.json is at schemas/order.json
    When I resolve the JSON Schema contract "order" with the path "<pattern>"
    Then exactly one contract resolves
    And its absolute path points to schemas/order.json in the repository

    @R13C-14
    Examples:
      | syntax              | pattern                          |
      | alternatives        | schemas/{order,other}.j*         |

    @R13C-15
    Examples:
      | syntax              | pattern                          |
      | nested alternatives | schemas/{order,{other,third}}.j* |

    @R13C-16
    Examples:
      | syntax              | pattern                          |
      | an extended glob    | schemas/@(order\|other).j*       |

    @R13C-17
    Examples:
      | syntax              | pattern                          |
      | a character class   | schemas/[o]rder.j*               |

  @R13C-18
  Scenario: The absolute directory prefix counts towards the path limit
    Given the OpenAPI contract "api" has a glob of repeated x characters followed by "*"
    And the absolute repository path, separator and glob total 1024 characters
    When I resolve that path
    Then resolution raises no error
    When I append one more "*" and resolve the path again
    Then resolution raises ConfigError with a message containing "1024 characters"

  Scenario Outline: Accept <shape> without a nesting error
    Given the OpenAPI contract "api" has the pattern <pattern> followed by "*"
    When I resolve its path
    Then resolution raises no error

    @R13C-19
    Examples:
      | shape                       | pattern                                                               |
      | the exact limit             | 32 opening braces, x and 32 closing braces                            |

    @R13C-20
    Examples:
      | shape                       | pattern                                                               |
      | escaped braces              | 40 copies of \\{ then x then 40 copies of \\}                         |

    @R13C-21
    Examples:
      | shape                       | pattern                                                               |
      | quoted braces               | 40 opening braces, x and 40 closing braces all inside double quotes   |

    @R13C-22
    Examples:
      | shape                       | pattern                                                               |
      | braces in a character class | 40 opening braces inside square brackets                             |

  @R13C-23
  Scenario: A literal filename can contain forty pairs of braces
    Given order-base.json is in schemas with "order" surrounded by 40 pairs of braces before ".json"
    When I resolve the JSON Schema contract "order" using that relative filename
    Then the first absolute path points to that exact file including the braces
