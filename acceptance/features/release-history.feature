@acceptance @cli @J4
Feature: Find exactly what Acme approved in Git
  R1 and R2 are names for approvals in these examples.
  The CLI receives their real release IDs, calculated from the independent Git history.

  @C18 @C19 @G3
  Scenario: A later proposal replaces the file but preserves both approvals
    Given a side branch contains an unmerged Inventory proposal and a matching tag
    And a reviewed squash on the authorized branch introduces R1 with the words "brave-silver-ocean"
    And R1 approves these members for registry A without a tag
      | package            | version |
      | @acme/payments-api | 3.0.0   |
      | @acme/orders-api   | 1.8.3   |
    And R1 records both Payments source PRs and the full commits landing their changes, including an amendment
    And Orders has no verified source PR
    And a later commit changes Payments while retaining the same .contractual/release.json
    And a reviewed merge introduces R2 by replacing that file with Payments 3.1.0 for registry B
    When I run "contractual release list"
    Then the only approvals are R1 and R2, each listed once at its introducing commit
    And R1's ID is the first seven hexadecimal characters of its squash commit followed by "-brave-silver-ocean"
    When I run "contractual release inspect" for R1 by its ID
    Then I see R1's full approval SHA, producer and both original package versions at A
    And the original R1 record in Git retains both Payments associations and attributes no PR to Orders
    And neither command changes files, Git refs or registry state

  @C18 @C20 @G3
  Scenario: A project with complete history has never approved a release
    Given the full authorized history contains only the initial project and an npm opt-in
    When I run "contractual release list" and "contractual release plan"
    Then both commands succeed with no approved releases and no pending deliveries
    And no tag or upload is requested

  @C18 @C20 @G3
  Scenario: A shallow checkout hides the approval that introduced the current record
    Given a shallow clone contains a later copy of the release record but lacks its introducing commit
    When I run "contractual release list" and "contractual release plan" in that clone
    Then both commands fail with instructions to obtain the missing history
    And neither reports a new approval or an empty backlog
    And the CLI makes no automatic fetch or registry write

  @C19 @C21 @G3
  Scenario Outline: A plausible name cannot authorize a different approval
    Given the supplied release identity <problem>
    When I try to inspect and then publish that identity with the CLI
    Then both operations report that the identity cannot establish a unique approval
    And no tag, package or channel changes
    And there is no upload attempt

    Examples:
      | problem                                                         |
      | identifies only a tagged draft outside the authorized branch     |
      | combines one approval's commit prefix with a different word set  |
      | matches two approvals with the same short prefix and three words |

  @C20 @C21 @G4
  Scenario Outline: A missing or misplaced group tag stops publication
    Given R1 approves Payments and Orders for an empty registry with tagging enabled
    And the bare Git remote has historical per-contract tags
    And the bare R1 release ID <tag state>
    When I run "contractual release plan" and then "contractual release publish" for R1
    Then the plan leaves the Git remote and registry untouched
    And publication <outcome>
    And all original tag names and full targets remain unchanged

    Examples:
      | tag state                                        | outcome                                                     |
      | is missing                                       | stops before upload and identifies the missing required tag |
      | points at a later commit carrying the same record | reports a tag conflict before any upload                    |

  @C18 @C20 @C21 @G4
  Scenario Outline: Notifications stays in Git with no npm distribution
    Given Notifications 1.0.0 has a reviewed approval without a package manifest
    And GitHub Releases are off and <tag policy>
    And this workspace has no Node, npm or registry credentials
    When I list the releases, plan delivery and run "contractual release publish"
    Then the approval is listed and delivery is complete
    And the remote retains <tags>
    And there is no package operation, registry request or GitHub download

    Examples:
      | tag policy                                                 | tags                                    |
      | the default group tag already points at the approved commit | one tag named exactly by the release ID |
      | tagging is explicitly disabled and there is no tag          | no tags                                 |
