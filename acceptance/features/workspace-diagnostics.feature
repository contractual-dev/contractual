@regression @cli
Feature: Handle invalid workspaces and unusual project files
  These examples preserve the legacy configuration and snapshot layout.
  Output means combined captured stdout and stderr unless a single stream is specified.
  If changing permissions fails, the inherited permission case returns without checking lint.

  @R12E-01
  Scenario: Run lint in an empty workspace
    Given the temporary repository has no contractual.yaml
    When I run "contractual lint"
    Then the command fails and the output mentions contractual.yaml, "not found" or init

  @R12E-02
  Scenario: Run breaking in an empty workspace
    Given the temporary repository has no contractual.yaml
    When I run "contractual breaking"
    Then the command fails and the output mentions contractual.yaml, "not found" or init

  @R12E-03
  Scenario: Run status in an empty workspace
    Given the temporary repository has no contractual.yaml
    When I run "contractual status"
    Then the command fails and the output mentions contractual.yaml, "not found" or init

  @R12E-04
  Scenario: Reject malformed YAML
    Given contractual.yaml has an unterminated array in a contract type
    When I run "contractual lint"
    Then the command fails and the output mentions parse, YAML, syntax or invalid

  @R12E-05
  Scenario: Reject a string where the contract list belongs
    Given the contracts value is a string in contractual.yaml
    When I run "contractual lint"
    Then the command fails and the output mentions invalid, error or array

  @R12E-06
  Scenario: Reject an empty configuration
    Given contractual.yaml is empty
    When I run "contractual lint"
    Then the command fails and the output mentions empty, invalid or error

  @R12E-07
  Scenario: Lint an absent document
    Given missing-api points at the absent specs/nonexistent.yaml
    When I run "contractual lint"
    Then the command fails and the output mentions warning, "not found", "no such file" or ENOENT

  @R12E-08
  Scenario: Compare without a current document
    Given missing-api has a Petstore snapshot at 1.0.0 but specs/nonexistent.yaml is absent
    When I run "contractual breaking"
    Then the output mentions warning, "not found", failed, error or "no contracts"

  @R12E-09
  Scenario: Find a missing file beside a valid document
    Given valid-api has the Petstore document and missing-api points at specs/nonexistent.yaml
    When I run "contractual lint"
    Then the output mentions nonexistent, "not found" or ENOENT

  @R12E-10
  Scenario: Read corrupt version metadata
    Given Petstore has malformed JSON in .contractual/versions.json
    When I run "contractual status"
    Then the command exits with 0 and stdout mentions unreleased or 0.0.0

  @R12E-11
  Scenario: Read a version array instead of a map
    Given Petstore has an array in .contractual/versions.json
    When I run "contractual status"
    Then the command exits with 0

  @R12E-12
  Scenario: Check Petstore without a snapshot
    Given Petstore has a current document and no snapshot
    When I run "contractual breaking"
    Then the command exits with 0 and stdout contains "No changes detected"

  @R12E-13
  Scenario: Read status with a changeset for an unknown contract
    Given Petstore is the only contract and orphan-change.md requests a minor for unknown-contract
    When I run "contractual status"
    Then the command exits with 0 and stdout mentions changeset or pending

  @R12E-14
  Scenario: Keep both changesets when a contract is unknown
    Given valid-change.md requests a Petstore patch and orphan-change.md requests a major for unknown ghost-api
    When I run "contractual version"
    Then the command fails and stderr contains "ghost-api"
    And valid-change.md and orphan-change.md both still exist

  @R12E-15
  Scenario: Reject an empty contract list during lint
    Given contractual.yaml contains an empty contracts array
    When I run "contractual lint"
    Then the command fails and the output mentions invalid, error, contract or minItems

  @R12E-16
  Scenario: Reject an empty contract list during breaking
    Given contractual.yaml contains an empty contracts array
    When I run "contractual breaking"
    Then the command fails and the output mentions invalid, error, contract or minItems

  @R12E-17
  Scenario: Reject an empty contract list during status
    Given contractual.yaml contains an empty contracts array
    When I run "contractual status"
    Then the command fails and the output mentions invalid, error, contract or minItems

  @R12E-18
  Scenario: Accept a space in the configured path
    Given spaced-api uses "specs/my api spec.yaml" with linting disabled
    When I run "contractual lint"
    Then the command exits with 0

  @R12E-19
  Scenario: Accept numbers and dashes in the configured name
    Given api-v2-beta uses specs/api.yaml with linting disabled
    When I run "contractual lint"
    Then the command exits with 0

  @R12E-20
  Scenario: Report an unreadable spec where permissions can be changed
    Given the platform allows setting the Petstore document permissions to 000
    When I run "contractual lint"
    Then the command fails and the output mentions permission, EACCES, denied or error

  @R12E-21
  Scenario: Share one checkout across three commands
    Given Petstore disables linting and breaking checks
    When I run "contractual lint", "contractual status" and "contractual breaking" on that checkout
    Then all three invocations exit with 0
