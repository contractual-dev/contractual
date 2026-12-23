@regression @cli
Feature: Get a useful error when a contract path pattern exceeds a limit

  Scenario Outline: The length limit applies even to <shape>
    Given the OpenAPI contract "api" uses a path made of <pattern> and a final asterisk
    When I run "contractual status" with a 5 second timeout
    Then the command exits with code 1
    And standard error includes 'Glob for contract "api" exceeds' and "1024 characters"
    And standard error omits the full pattern and "Maximum call stack"

    @R13C-05
    Examples: Both length and depth exceed the limits
      | shape                        | pattern                              |
      | thousands of matching braces | 4500 pairs of braces nested around x |

    @R13C-06
    Examples: Only length exceeds the limit
      | shape                | pattern          |
      | a single long prefix | 1024 copies of x |

  Scenario Outline: A short path can still go too deep with <shape>
    Given the OpenAPI contract "api" uses a path made of <pattern> and a final asterisk
    When I run "contractual status" with a 5 second timeout
    Then the command exits with code 1
    And standard error includes 'Glob for contract "api" exceeds' and "32 levels"
    And standard error omits the full pattern and "Maximum call stack"

    @R13C-07
    Examples: Braces
      | shape         | pattern                            |
      | grouped lists | 33 pairs of braces nested around x |

    @R13C-08
    Examples: Parentheses
      | shape           | pattern                                 |
      | grouped choices | 33 pairs of parentheses nested around x |

    @R13C-09
    Examples: Two kinds of group
      | shape              | pattern                                               |
      | alternating groups | 17 copies of {( before x and 17 copies of )} after it |

    @R13C-10
    Examples: Quotes keep a closing brace literal
      | shape                 | pattern           |
      | quoted closing braces | 33 copies of {"}" |

    @R13C-11
    Examples: A closing brace inside a character class
      | shape             | pattern           |
      | character classes | 33 copies of {[}] |

    @R13C-12
    Examples: A backslash keeps a closing brace literal
      | shape                  | pattern           |
      | escaped closing braces | 33 copies of {\\} |

    @R13C-13
    Examples: A brace cannot close a parenthesis
      | shape             | pattern         |
      | mismatched groups | 33 copies of (} |
