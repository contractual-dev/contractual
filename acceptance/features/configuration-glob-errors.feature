@regression @cli
Feature: Explain why an unsafe contract glob failed

  Scenario Outline: Reject <shape> within the status command's timeout
    Given contractual.yaml declares one OpenAPI contract named "api" in JSON
    And its path is <pattern> followed by a final "*"
    When I run "contractual status" with a 5 second timeout
    Then the exit code is 1
    And stderr includes 'Glob for contract "api" exceeds' and "<limit>"
    And stderr includes neither "Maximum call stack" nor the full input pattern

    @R13C-05
    Examples:
      | shape                               | pattern                                              | limit           |
      | deeply nested braces                | 4500 opening braces, x and 4500 closing braces       | 1024 characters |

    @R13C-06
    Examples:
      | shape                               | pattern                                              | limit           |
      | a long flat glob                    | 1024 copies of x                                     | 1024 characters |

    @R13C-07
    Examples:
      | shape                               | pattern                                              | limit           |
      | nested braces                       | 33 opening braces, x and 33 closing braces           | 32 levels       |

    @R13C-08
    Examples:
      | shape                               | pattern                                              | limit           |
      | nested parentheses                  | 33 opening parentheses, x and 33 closing parentheses | 32 levels       |

    @R13C-09
    Examples:
      | shape                               | pattern                                              | limit           |
      | mixed nesting                       | 17 copies of {( then x then 17 copies of )}          | 32 levels       |

    @R13C-10
    Examples:
      | shape                               | pattern                                              | limit           |
      | quoted closing braces               | 33 copies of {"}"                                    | 32 levels       |

    @R13C-11
    Examples:
      | shape                               | pattern                                              | limit           |
      | closing braces in a character class | 33 copies of {[}]                                    | 32 levels       |

    @R13C-12
    Examples:
      | shape                               | pattern                                              | limit           |
      | escaped closing braces              | 33 copies of {\\}                                    | 32 levels       |

    @R13C-13
    Examples:
      | shape                               | pattern                                              | limit           |
      | mismatched closing braces           | 33 copies of (}                                      | 32 levels       |
