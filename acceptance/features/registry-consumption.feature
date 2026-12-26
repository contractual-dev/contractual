@acceptance @cli @J5
Feature: Discover and compare packages without a producer checkout

  Background:
    Given registry A is an isolated npm registry with independently prepared package versions
    And Reporting has package read access only and no producer checkout or Contractual project
    And I observe requests to A and protect a copy of Reporting's files and credentials

  @C22
  Scenario: Ask what this registry can enumerate
    Given A has a marked Payments package and an ordinary npm package
    When Reporting runs "contractual registry list"
    Then the result describes the actual inventory coverage available at A
    And an unsupported inventory is identified explicitly and cannot count as an empty list
    And any confirmed Payments result includes the scoped name, type, version, prerelease status and entrypoint
    And any available authorized source and history link or history are reported
    And the ordinary package does not appear as a verified contract
    And the evidence identifies the provider and leaves unexercised capabilities unverified

  @C23
  Scenario: A known version remains accessible without a provider inventory session
    Given Reporting has no GitHub API credentials or inventory session
    And @acme/payments-api at A has versions 2.4.0 and 3.0.0
    When Reporting runs "contractual registry inspect" for @acme/payments-api at 2.4.0
    Then A records a read of the exact requested artifact
    And the result identifies Payments 2.4.0 and its verified entrypoint
    And the embedded source commit is declared provenance without an independent Git check
    And no credentials appear in the output and no project or dependency files are written

  @C23
  Scenario: An inventory session does not unlock a restricted archive
    Given a restricted package at A is visible to an inventory account
    And the supplied npm identity has no package read permission
    When Reporting inspects that known package version
    Then inspection fails without claiming absence or successful verification
    And the command neither switches identities nor exposes credentials in its output

  @C24
  Scenario Outline: Reverse the comparison of two exact versions
    Given version 2.4.0 of @acme/payments-api contains GET /legacy-payments
    And version 3.0.0 differs structurally only by removing that operation
    And unrelated local edits disagree with both published versions
    When Reporting runs "contractual registry diff" from "<old>" to "<new>" of @acme/payments-api
    Then the result names "<old>" as the starting version and "<new>" as the ending version
    And GET /legacy-payments is "<change>" with classification "<classification>" and suggested bump "<bump>"
    And neither local edits nor default registry tags affect the result
    When an independent checkout compares the same resolved schema trees at exact Git revisions in that direction with the same policy
    Then structural findings and classifications agree even if source locations and provenance differ
    Examples:
      | old   | new   | change  | classification | bump  |
      | 2.4.0 | 3.0.0 | removed | breaking       | major |
      | 3.0.0 | 2.4.0 | added   | compatible     | minor |

  @C24
  Scenario: A missing comparison target cannot fall back to a nearby version
    Given A has Payments 2.4.0 and 3.0.0 but no 2.9.9
    When Reporting requests a registry diff of Payments from 2.4.0 to 2.9.9
    Then the command fails identifying the unavailable 2.9.9 version
    And the result contains no successful compatibility verdict

  @N7 @C23
  Scenario Outline: Inspect a damaged or unsafe archive without executing it
    Given a real npm download from A presents "<fault>"
    And an independent sentinel detects any package code execution or write outside the inspection workspace
    When Reporting inspects that exact version by its registry identity
    Then inspection fails with the relevant integrity, format or safety diagnostic
    And no package code executes and no unexpected files appear
    And Reporting's original files and credentials remain unchanged
    Examples:
      | fault                                      |
      | a tarball inconsistent with registry integrity |
      | modified schema bytes with the old hashes  |
      | a missing transitive reference             |
      | an unlisted executable file                |
      | an archive entry escaping the package root |
      | a link targeting a file outside the package |
      | contents exceeding the approved size limit |
      | an unsupported format version              |
