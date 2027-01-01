@acceptance @onboarding
Feature: Opt into delivery without granting publication during setup
  An organization can use Git approval alone, publish packages, or also enable
  release assets and notifications for an authorized audience.

  Rule: A workflow choice cannot silently authorize a write

    @OB52 @cli
    Scenario Outline: Explain what is missing for <option>
      Given I requested <option>
      When I preview the publication caller
      Then setup identifies <decision> before enabling that option
      But it creates no tag, release, package or access grant

      Examples:
        | option                                        | decision                                        |
        | attachments without a release                 | enable releases or drop attachments             |
        | a release without a trusted group tag source  | provide an existing lightweight approval tag    |
        | notification without audience confirmation    | confirm recipients or keep notification off     |
        | a release for a broader audience than allowed | restrict visibility or keep releases off        |
        | unrestricted first publication                | authorize one exact scoped name and version     |
        | manual recovery using only a branch name      | supply the original approval SHA and release ID |

    @OB53 @cli
    Scenario: Keep optional writers independent
      Given the team selected tagless package delivery without a release or notifications
      When I inspect the proposed permissions
      Then the registry writer has package write and read access to contents and pull requests
      But the delivery caller has no release or notification write permissions
      And no consumer is granted package access automatically

    @OB54 @cli
    Scenario: Use the producer's trusted tag step
      Given the producer enables "release.tag" and "release.github"
      And the maintainer opts into release attachments and explicitly confirms the shared audience
      When I inspect the proposed workflow
      Then the plan identifies who supplies the lightweight group tag at the exact approval SHA
      And the release job requires an existing matching tag and package read access
      But no Contractual Action is described as creating or moving that tag
      And the plan does not depend on a second workflow firing from a token-created tag

  Rule: A lost registry response requires independent observation

    @OB69 @policy
    Scenario: Count writes when the first package was stored but its response was lost
      Given a controlled registry records every upload attempt and every accepted write
      And it stores Orders, drops that response and leaves OrderCreated absent
      When the operator retries the same approval
      Then the registry records a readback of Orders before accepting it as complete
      And the retry attempts zero uploads for Orders and one upload for OrderCreated
      And the resulting receipts identify both approved versions and their verified bytes

  Rule: Qualify delivery separately using authorized test infrastructure

    Background:
      Given an authorized private producer and a separate Checkout repository
      And a compatible released Action and CLI running without source overrides

    @OB55 @hosted
    Scenario: A first publication grant cannot cover a second package
      Given the approved group includes two previously unpublished packages
      And the exact first-publication grant names only "@acme/orders-api@1.0.0"
      When delivery inspects both package versions
      Then the other package requires its own authorization
      But no upload is attempted for the ungranted package

    @OB56 @hosted
    Scenario: Recover a hosted interruption after the first verified package
      Given two existing packages have new approved versions and a matching protected group tag
      And the first attempt stops after verifying Orders while OrderCreated is still absent
      And the test records attempted uploads separately from the resulting package versions
      When an operator retries the original approval SHA, release ID and group tag from the default branch
      Then delivery verifies the existing Orders bytes without another upload attempt
      And it uploads and verifies only OrderCreated
      When the operator repeats the same successful delivery
      Then no package upload, duplicate release asset or extra source comment is attempted
      And package, release and notification outcomes remain independently visible

    @OB57 @hosted
    Scenario: A conflict remains visible during recovery
      Given an existing package version has different bytes from its approved artifact
      When the operator retries the original approval
      Then the package is reported as a conflict
      But it is neither overwritten nor advertised as a verified download

    @OB58 @hosted
    Scenario: An independent consumer verifies access and revocation
      Given Checkout has no producer checkout or package grant
      When Checkout tries to read the approved package with its own job token
      Then access is denied
      When an authorized owner grants Checkout read access and a fresh job repeats the read
      Then Checkout verifies the expected version, entrypoint and approved payload digest
      When the owner restores the previous access and a fresh job runs without cached packages
      Then Checkout is denied again
      And the handoff records the three results and restoration without exposing a token
