@regression @bridge
Feature: Tell an official JSON Schema dialect from a lookalike
  The draft warning is useful even when a team turns off style checks and meta-validation.

  Scenario Outline: Recognize the published identifier for <draft>
    Given an object schema file declares "<identifier>" as its $schema
    When I lint the file with style checks and meta-validation disabled
    Then the warnings omit "unknown-draft"

    @R22A-01
    Examples:
      | draft    | identifier                              |
      | draft 04 | http://json-schema.org/draft-04/schema# |

    @R22A-02
    Examples:
      | draft    | identifier                               |
      | draft 06 | https://json-schema.org/draft-06/schema# |

    @R22A-03
    Examples:
      | draft    | identifier                               |
      | draft 07 | https://json-schema.org/draft-07/schema# |

    @R22A-04
    Examples:
      | draft   | identifier                                   |
      | 2019-09 | https://json-schema.org/draft/2019-09/schema |

    @R22A-05
    Examples:
      | draft   | identifier                                   |
      | 2020-12 | https://json-schema.org/draft/2020-12/schema |

  Scenario Outline: A different host places the official name in <position>
    Given an object schema file declares "<identifier>" as its $schema
    When I lint the file with style checks and meta-validation disabled
    Then the warnings include "unknown-draft"

    @R22A-06
    Examples:
      | position    | identifier                                        |
      | a subdomain | https://json-schema.org.evil.test/draft-07/schema |

    @R22A-07
    Examples:
      | position                 | identifier                                    |
      | a longer hyphenated name | https://evil-json-schema.org/draft-07/schema |

    @R22A-08
    Examples:
      | position | identifier                                        |
      | the path | https://evil.test/json-schema.org/draft-07/schema |

    @R22A-09
    Examples:
      | position         | identifier                                  |
      | the query string | https://evil.test/?draft-07=json-schema.org |

    @R22A-10
    Examples:
      | position           | identifier                                        |
      | the username field | https://json-schema.org@evil.test/draft-07/schema |

  Scenario Outline: The official host alone cannot identify a draft with <problem>
    Given an object schema file declares "<identifier>" as its $schema
    When I lint the file with style checks and meta-validation disabled
    Then the warnings include "unknown-draft"

    @R22A-11
    Examples:
      | problem             | identifier                             |
      | an unfamiliar draft | https://json-schema.org/unknown/schema |

    @R22A-12
    Examples:
      | problem                | identifier                                    |
      | an extra path segment  | https://json-schema.org/draft-07/schema/extra |

    @R22A-13
    Examples:
      | problem                 | identifier                            |
      | an unsupported protocol | ftp://json-schema.org/draft-07/schema |

  @R22A-14
  Scenario: A plain label cannot identify a draft
    Given an object schema file declares "not-a-url" as its $schema
    When I lint the file with style checks and meta-validation disabled
    Then the warnings include "unknown-draft"
