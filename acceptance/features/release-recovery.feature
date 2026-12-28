@acceptance
Feature: Recover an older approval after an interrupted upload
  The CLI sees the same timeout in both cases. An independent reader can tell what Verdaccio stored.
  The retry has access only to Git, the registry and current credentials.
  Missing independent registry evidence leaves the case inconclusive.

  @cli @C21 @J4 @T1 @G7
  Scenario: Orders times out before forwarding the request
    Given an independently prepared R1 approves multi-file Payments 3.0.0 and Orders 1.8.3 at registry A
    And both versions are absent, the group tag is valid and GitHub delivery is off
    And I retain R1's original Git inputs and registry request history outside the publisher's reach
    And I arrange to interrupt the first Orders upload before forwarding the request
    When I run "contractual release publish" for R1
    And I interrupt Orders only after Payments has been uploaded and verified
    And I block every further registry request from that publisher until it exits
    Then the publisher reports an Orders timeout and fails with Payments verified and Orders unresolved
    And the independent history shows Verdaccio received zero Orders uploads
    And after the publisher exits an authorized reader verifies Payments and confirms Orders is absent with adequate access
    And there is no persistent Contractual attempt journal in the workspace, home, cache or remote state

    Given I discard the first workspace and approve only Payments 3.1.0 as R2
    When I publish R2 by its explicit ID
    Then Payments 3.1.0 is delivered and verified as the only R2 member
    And the publisher makes no attempt to upload Orders or change its channel

    Given later commits add both unrelated intent and a new changeset for Orders
    And I prepare a fresh clone, home, npm cache and valid credentials without previous reports
    And the clone has later Orders edits, a distinct staged edit and stale ignored output
    When I retry R1 by its explicit ID from that clone
    Then registry records show the retry checked Orders at A and confirmed absence before its single upload
    And the retry reads back both exact R1 versions from A
    And the CLI reports success only after verifying the producer and approved content for each
    And the retry makes no Payments upload attempt and exactly one Orders upload attempt
    And the registry accepts the single Orders upload during the retry
    And R2, pending changesets, working files, ignored files, the index and refs are unchanged
    And a clean install of the exact R1 versions matches R1's original files and approved generated content
    And a separate clean default install still selects Payments 3.1.0
    When another fresh runner publishes R1 again
    Then it reads back and verifies both exact R1 versions successfully without attempting any upload

  @cli @C21 @J4 @T2 @C11 @C12
  Scenario: Orders times out after acceptance but before the reply
    Given Payments 2.4.0 has a breaking change with major intent and Orders 1.8.2 has a documentation patch
    And the verified source PRs and full landed commits include an amendment to Payments
    When I run "contractual changeset plan" and "contractual changeset apply" for those changes
    Then the proposal records Payments 3.0.0 and Orders 1.8.3 at registry A with the original PR associations
    When I land the exact proposal and reviewed files on the authorized branch
    Then the approval R1 contains the unmodified proposal bytes and reviewed inputs
    Given the group tag for R1 points to that full approval commit
    And both approved versions are absent at A and GitHub delivery is off
    And I retain R1's original Git inputs and registry request history outside the publisher's reach
    And I arrange to interrupt the first Orders upload after acceptance but before the reply
    When I run "contractual release publish" for R1
    And I interrupt Orders only after Payments has been uploaded and verified
    And I block every further registry request from that publisher until it exits
    Then the publisher reports an Orders timeout and fails with Payments verified and Orders unresolved
    And the independent history shows Verdaccio committed Orders once before its acknowledgement was lost
    And after the publisher exits an authorized reader verifies Payments and downloads and verifies the exact Orders package
    And there is no persistent Contractual attempt journal in the workspace, home, cache or remote state

    Given I discard the first workspace and approve only Payments 3.1.0 as R2
    When I publish R2 by its explicit ID
    Then Payments 3.1.0 is delivered and verified as the only R2 member
    And the publisher makes no attempt to upload Orders or change its channel

    Given later commits add both unrelated intent and a new changeset for Orders
    And I prepare a fresh clone, home, npm cache and valid credentials without previous reports
    And the clone has a clean current tree
    When I retry R1 by its explicit ID from that clone
    Then registry records show the retry checked Orders at A and found the original R1 delivery
    And the retry reads back both exact R1 versions from A
    And the CLI reports success only after verifying the producer and approved content for each
    And the retry makes no upload attempt for either package, including rejected attempts
    And the registry accepts no Orders uploads during the retry
    And R2, pending changesets, working files, ignored files, the index and refs are unchanged
    And a clean install of the exact R1 versions matches R1's original files and approved generated content
    And a separate clean default install still selects Payments 3.1.0
    When I inspect R1 from the fresh clone after the retry
    Then R1 still identifies the exact applied proposal and each original PR and full landed commit
    When another fresh runner publishes R1 again
    Then it reads back and verifies both exact R1 versions successfully without attempting any upload

  @observer
  Scenario: Qualify the registry recorder independently of the publisher
    Given the retry identity reads both seeded archives through the recorder
    Then the retry evidence shows zero submissions and zero acceptances
    But without both recorded reads the recorder cannot certify a clean retry
    When Verdaccio rejects an additional Orders PUT with or without an archive
    Then either rejected write disqualifies the retry despite zero acceptances
    And the independently downloaded Orders archive is unchanged
