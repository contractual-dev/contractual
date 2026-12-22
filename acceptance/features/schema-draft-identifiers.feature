@regression @bridge
Feature: Recognize supported draft identifiers in JSON Schema files

  Scenario Outline: Check the draft identifier <identifier>
    Given a temporary schema.json declares type "object" and $schema "<identifier>"
    When I lint that file with meta-validation and style rules disabled
    Then the "unknown-draft" warning is <warning>

    @R22A-01
    Examples:
      | identifier                                        | warning |
      | http://json-schema.org/draft-04/schema#           | absent  |

    @R22A-02
    Examples:
      | identifier                                        | warning |
      | https://json-schema.org/draft-06/schema#          | absent  |

    @R22A-03
    Examples:
      | identifier                                        | warning |
      | https://json-schema.org/draft-07/schema#          | absent  |

    @R22A-04
    Examples:
      | identifier                                        | warning |
      | https://json-schema.org/draft/2019-09/schema      | absent  |

    @R22A-05
    Examples:
      | identifier                                        | warning |
      | https://json-schema.org/draft/2020-12/schema      | absent  |

    @R22A-06
    Examples:
      | identifier                                        | warning |
      | https://json-schema.org.evil.test/draft-07/schema | present |

    @R22A-07
    Examples:
      | identifier                                        | warning |
      | https://evil-json-schema.org/draft-07/schema      | present |

    @R22A-08
    Examples:
      | identifier                                        | warning |
      | https://evil.test/json-schema.org/draft-07/schema | present |

    @R22A-09
    Examples:
      | identifier                                        | warning |
      | https://evil.test/?draft-07=json-schema.org       | present |

    @R22A-10
    Examples:
      | identifier                                        | warning |
      | https://json-schema.org@evil.test/draft-07/schema | present |

    @R22A-11
    Examples:
      | identifier                                        | warning |
      | https://json-schema.org/unknown/schema            | present |

    @R22A-12
    Examples:
      | identifier                                        | warning |
      | https://json-schema.org/draft-07/schema/extra     | present |

    @R22A-13
    Examples:
      | identifier                                        | warning |
      | ftp://json-schema.org/draft-07/schema             | present |

    @R22A-14
    Examples:
      | identifier                                        | warning |
      | not-a-url                                         | present |
