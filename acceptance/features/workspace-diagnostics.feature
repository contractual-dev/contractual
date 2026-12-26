@regression @cli
Feature: Understand why a command cannot use the current project

  Scenario Outline: Running <command> before setup points back to the missing configuration
    Given this directory has no contractual.yaml
    When I run "contractual <command>"
    Then the command fails
    And the output mentions "contractual.yaml", "not found" or "init"

    @R12E-01
    Examples: Check document quality
      | command |
      | lint    |

    @R12E-02
    Examples: Check compatibility
      | command  |
      | breaking |

    @R12E-03
    Examples: Inspect the project
      | command |
      | status  |

  @R12E-04
  Scenario: A malformed second contract prevents linting
    Given the second contract in contractual.yaml has an unclosed bracket in its type
    When I run "contractual lint"
    Then the command fails
    And the output mentions parsing, YAML, syntax or invalid input

  @R12E-05
  Scenario: The contracts setting contains prose instead of a list
    Given contractual.yaml sets contracts to the string "this should be an array"
    When I run "contractual lint"
    Then the command fails
    And the output mentions invalid input, an error or an array

  @R12E-06
  Scenario: A newly created configuration file is still blank
    Given contractual.yaml contains no text
    When I run "contractual lint"
    Then the command fails
    And the output mentions empty or invalid input or an error

  Scenario Outline: An empty list leaves <command> with no contracts to process
    Given the project has its .contractual directory but an empty contracts list
    When I run "contractual <command>"
    Then the command fails
    And the output mentions invalid input, an error, a contract or minItems

    @R12E-15
    Examples: Document checks
      | command |
      | lint    |

    @R12E-16
    Examples: Compatibility checks
      | command  |
      | breaking |

    @R12E-17
    Examples: Project status
      | command |
      | status  |

  @R12E-07
  Scenario: The API file was never checked in
    Given missing-api points at the absent specs/nonexistent.yaml
    When I run "contractual lint"
    Then the command fails
    And the output includes a warning, a missing file message or ENOENT

  @R12E-08
  Scenario: A saved release cannot supply the missing working document
    Given missing-api points at the absent specs/nonexistent.yaml but has a Petstore snapshot at 1.0.0
    When I run "contractual breaking"
    Then the output mentions a warning, missing input, failure, an error or no contracts

  @R12E-09
  Scenario: The missing API remains visible alongside a readable one
    Given valid-api points at a Petstore document and missing-api points at the absent specs/nonexistent.yaml
    When I run "contractual lint"
    Then the output mentions "nonexistent", "not found" or "ENOENT"

  @R12E-20
  Scenario: The API exists but the developer cannot read it
    Given the file system allows me to remove all permissions from specs/petstore.yaml in a Petstore project
    When I run "contractual lint"
    Then the command fails
    And the output mentions permissions, EACCES, denied access or an error

  @R12E-10
  Scenario: Malformed release data leaves Petstore without a usable version
    Given the Petstore project has invalid JSON in .contractual/versions.json
    When I run "contractual status"
    Then the command succeeds and shows "unreleased" or "0.0.0"

  @R12E-11
  Scenario: Status still opens when the saved versions have the wrong shape
    Given the Petstore project has a JSON array in .contractual/versions.json
    When I run "contractual status"
    Then the command succeeds

  @R12E-12
  Scenario: A newly tracked API has nothing to compare against yet
    Given the project tracks Petstore without a snapshot
    When I run "contractual breaking"
    Then the command succeeds and prints "No changes detected"

  @R12E-13
  Scenario: Pending work remains visible after a contract disappears
    Given the Petstore project has a minor changeset for the unregistered "unknown-contract"
    When I run "contractual status"
    Then the command succeeds and mentions a changeset or pending work

  @R12E-14
  Scenario: A bad changeset must not consume a valid one
    Given valid-change.md requests a patch for the registered Petstore API
    And orphan-change.md requests a major version of unregistered ghost-api
    When I run "contractual version"
    Then the command fails
    And standard error names "ghost-api"
    And both valid-change.md and orphan-change.md remain in .contractual/changesets

  Scenario Outline: Lint honors the opt-out for <name> at its configured path
    Given the Petstore document at "<path>" is registered as "<name>" with lint disabled
    When I run "contractual lint"
    Then the command succeeds

    @R12E-18
    Examples: Spaces in a file name
      | path                   | name       |
      | specs/my api spec.yaml | spaced-api |

    @R12E-19
    Examples: A version in a contract name
      | path           | name        |
      | specs/api.yaml | api-v2-beta |

  @R12E-21
  Scenario: Several commands can use the same checkout
    Given the Petstore project has disabled lint and compatibility checks
    When I run "contractual lint", "contractual status" and "contractual breaking" in that checkout
    Then all three commands exit successfully
