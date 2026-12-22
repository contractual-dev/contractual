@cli @C21 @J4
Feature: Recover an older approval after an interrupted upload
  The CLI sees the same timeout in both cases. An independent reader can tell what Verdaccio stored.
  The retry has access only to Git, the registry and current credentials.
  Missing independent registry evidence leaves the case inconclusive.

  Background:
    Given approval R1 covers multi-file Payments 3.0.0 and Orders 1.8.3 at registry A
    And both versions are absent, the group tag is valid and GitHub delivery is off
    And I retain R1's original Git inputs and registry request history outside the publisher's reach

  Scenario Outline: Orders times out <interruption>
    Given I arrange to interrupt the first Orders upload <interruption>
    When I run "contractual release publish" for R1
    And I interrupt Orders only after Payments has been uploaded and verified
    And I block every further registry request from that publisher until it exits
    Then the publisher reports an Orders timeout and fails with Payments verified and Orders unresolved
    And the independent history shows Verdaccio <first attempt>
    And after the publisher exits an authorized reader verifies Payments and <observation>
    And there is no persistent Contractual attempt journal in the workspace, home, cache or remote state

    Given I discard the first workspace and approve only Payments 3.1.0 as R2
    When I publish R2 by its explicit ID
    Then Payments 3.1.0 is delivered and verified as the only R2 member
    And the publisher makes no attempt to upload Orders or change its channel

    Given later commits add both unrelated intent and a new changeset for Orders
    And I prepare a fresh clone, home, npm cache and valid credentials without previous reports
    And the clone has <checkout>
    When I retry R1 by its explicit ID from that clone
    Then registry records show the retry checked Orders at A and <reconciliation>
    And the retry reads back both exact R1 versions from A
    And the CLI reports success only after verifying the producer and approved content for each
    And the retry makes zero Payments uploads and <count> Orders upload attempts including rejected attempts
    And the registry accepts <count> Orders uploads during the retry
    And R2, pending changesets, working files, ignored files, the index and refs are unchanged
    And a clean install of the exact R1 versions matches R1's original files and approved generated content
    And a separate clean default install still selects Payments 3.1.0
    When another fresh runner publishes R1 again
    Then it reads back and verifies both exact R1 versions successfully without attempting any upload

    @T1 @G7
    Examples: The registry never received Orders
      | interruption                  | first attempt                  | observation                                    | reconciliation                             | checkout                                                           | count |
      | before forwarding the request | received zero Orders uploads   | confirms Orders is absent with adequate access | confirmed absence before its single upload | later Orders edits, a distinct staged edit and stale ignored output | 1     |

    @T2
    Examples: The registry stored Orders but the reply was lost
      | interruption                          | first attempt                                              | observation                                     | reconciliation                 | checkout             | count |
      | after acceptance but before the reply | committed Orders once before its acknowledgement was lost | downloads and verifies the exact Orders package | found the original R1 delivery | a clean current tree | 0     |
