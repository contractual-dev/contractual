@regression @cli
Feature: Review the impact of an OpenAPI change on existing clients
  Each comparison starts from the API document saved for version 1.0.0.

  Scenario Outline: Existing clients rely on <promise>
    Given the OpenAPI <format> Petstore proposal <edit>
    When I run "contractual breaking"
    Then the command exits with code 1
    And the terminal output mentions "breaking"

    @R10-01
    Examples: Searching by tag
      | format | edit                    | promise             |
      | 3.0    | removes /pet/findByTags | finding pets by tag |

    @R11O-01
    Examples: Fetching a single pet
      | format | edit                  | promise              |
      | 3.1    | removes /pets/{petId} | fetching a pet by ID |

    @R10-04
    Examples: An order identifier
      | format | edit                                  | promise           |
      | 3.0    | changes Order.id from integer to text | numeric order IDs |

    @R13O-02
    Examples: Listing pets without an API key
      | format | edit                                    | promise                    |
      | 3.1    | requires the new apiKey query parameter | requests without an apiKey |

  Scenario Outline: Automation can identify the API that lost a route in OpenAPI <format>
    Given the OpenAPI <format> Petstore proposal removes <route>
    When I run "contractual breaking --format json"
    Then the JSON report sets hasBreaking to true
    And the results array is nonempty and names "petstore" in its first entry

    @R10-06
    Examples: Tag search
      | format | route           |
      | 3.0    | /pet/findByTags |

    @R11O-05
    Examples: Lookup by ID
      | format | route         |
      | 3.1    | /pets/{petId} |

  Scenario Outline: A clean checkout passes with OpenAPI <format>
    Given the OpenAPI <format> Petstore proposal matches the saved API
    When I run "contractual breaking"
    Then the command succeeds
    And the output indicates no changes, no breaks or identical documents

    @R10-03
    Examples: Original Petstore
      | format |
      | 3.0    |

    @R11O-04
    Examples: Petstore with nullable tags
      | format |
      | 3.1    |

  @R10-02
  Scenario: A new health endpoint leaves existing routes usable
    Given the OpenAPI 3.0 Petstore proposal adds GET /pet/health
    When I run "contractual breaking"
    Then the command succeeds
    And the output describes a non-breaking change, a minor release or no breaks

  Scenario Outline: Changing the response type of <field> calls for a <bump> release
    Given the OpenAPI 3.1 Petstore proposal <edit>
    When I run "contractual breaking --format json"
    Then the command exits with code <exit> and reports hasBreaking as <breaks>
    And the first result suggests a "<bump>" version bump
    And these responses each report a <severity> "<category>" for "<field>"
      | method | route         | status |
      | GET    | /pets         | 200    |
      | POST   | /pets         | 201    |
      | GET    | /pets/{petId} | 200    |

    @R11O-02 @corrected
    Examples: Clients already handle a string tag
      | field   | edit                            | exit | breaks | bump  | severity     | category      |
      | Pet.tag | stops returning null in Pet.tag | 0    | false  | minor | non-breaking | type-narrowed |

    @R11O-03 @corrected
    Examples: Clients that require integer IDs can receive a string
      | field  | edit                                    | exit | breaks | bump  | severity | category     |
      | Pet.id | returns an integer or string for Pet.id | 1    | true   | major | breaking | type-widened |

  @R13O-01
  Scenario: Callers can continue listing pets without pagination
    Given the OpenAPI 3.1 Petstore proposal adds the optional offset query parameter
    When I run "contractual breaking"
    Then the command succeeds

  Scenario Outline: Making goals optional in the <side> calls for a <bump> release
    Given POST /agents previously required goals in both directions and now makes it optional in the <side>
    When I run "contractual breaking --format json"
    Then the command exits with code <code>
    And the JSON report sets hasBreaking to <breaks>
    And the first result suggests a "<bump>" version bump

    @R10-07
    Examples: Clients may stop receiving the field
      | side     | code | breaks | bump  |
      | response | 1    | true   | major |

    @R10-08
    Examples: Clients may continue sending the field
      | side    | code | breaks | bump  |
      | request | 0    | false  | minor |

  @R12O-01
  Scenario: Following a category back to its parent terminates
    Given the saved and proposed circular-api documents both describe the same recursive categories and nodes
    When I run "contractual breaking" with a 10 second timeout
    Then the command succeeds
    And the output indicates no changes, no breaks or identical documents

  @R12O-02
  Scenario: A category identifier changes inside a recursive definition
    Given the circular-api proposal changes Category.id from integer to string while keeping the recursive links
    When I run "contractual breaking" with a 10 second timeout
    Then the command exits with code 1
    And the terminal output mentions "breaking"

  Scenario Outline: A reviewer can tell what was added from the <category> message
    Given the OpenAPI <format> Petstore proposal <edit>
    When I run "contractual diff --format json"
    Then the command succeeds
    And the Petstore "<category>" message includes "<phrase>" and excludes "Unknown change"

    @R14O-01
    Examples: A new route
      | format | edit                 | category   | phrase         |
      | 3.0    | adds GET /pet/health | path-added | new path added |

    @R14O-03
    Examples: An optional query parameter
      | format | edit                                     | category        | phrase                   |
      | 3.1    | adds the optional offset query parameter | parameter-added | optional parameter added |

    @R14O-04
    Examples: A required query parameter
      | format | edit                                    | category                 | phrase                   |
      | 3.1    | requires the new apiKey query parameter | parameter-required-added | required parameter added |

  @R14O-02
  Scenario: Reviewers see route text without JSON Pointer escapes
    Given the OpenAPI 3.0 Petstore proposal removes /pet/findByTags
    When I run "contractual diff --format json"
    Then the command succeeds and the Petstore change messages omit both "~1" and "~0"

  Scenario Outline: Documentation edits leave the OpenAPI <format> compatibility check green
    Given the OpenAPI <format> Petstore proposal <edit>
    When I run "contractual breaking"
    Then the command succeeds

    @R10-05
    Examples: Service overview
      | format | edit                             |
      | 3.0    | rewrites the service description |

    @R13O-03
    Examples: Operation details
      | format | edit                                 |
      | 3.1    | revises summaries and operation text |

  @R13O-05
  Scenario: Review a documentation edit in the terminal
    Given the OpenAPI 3.1 Petstore proposal revises summaries and operation text
    When I run "contractual diff"
    Then the command succeeds and the output mentions a change, patch or description

  @R14O-05
  Scenario: The JSON report explains documentation edits
    Given the OpenAPI 3.1 Petstore proposal revises summaries and operation text
    When I run "contractual diff --format json"
    Then the command succeeds
    And Petstore has at least one change and no message says "Unknown change"

  @R13O-04
  Scenario: Prepare the documentation change for release
    Given the OpenAPI 3.1 Petstore proposal revises summaries and operation text
    When I run "contractual changeset"
    Then the command succeeds and reports that it created a changeset
