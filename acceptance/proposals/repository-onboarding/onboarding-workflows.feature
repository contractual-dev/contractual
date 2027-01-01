@acceptance @onboarding @cli
Feature: Generate the GitHub workflows the repository needs
  The workspace proposes small caller workflows. Contractual Actions own the jobs
  that check, propose, verify and deliver the contracts.

  Rule: Check availability before installing a caller

    @OB29
    Scenario Outline: Block activation when <condition>
      Given I chose GitHub automation for Orders
      And <condition>
      When I preview the GitHub setup
      Then I see <reason> against the affected capability
      And I can inspect the proposed wiring and continue with a separately confirmed Git-only plan
      But no unusable caller is written under ".github/workflows"

      Examples:
        | condition                                        | reason                                  |
        | the selected release has only root and Setup     | the missing reusable workflow           |
        | the caller exists but a nested action is absent  | the missing action at its effective ref |
        | the nested alias still resolves to snapshots     | the incompatible alias target           |
        | Setup defaults to a snapshot-only CLI            | the incompatible CLI default            |
        | an input is absent from the released interface   | the unsupported input                   |
        | an offline checkout has no verified release data | availability is unknown                 |

    @OB30
    Scenario: The version chosen for the caller does not pin every dependency
      Given a numbered workflow calls Setup and Check through a moving alias
      When I inspect the proposed version selection
      Then I see the caller ref, the nested action refs and the CLI version selected by Setup
      And the plan states which dependencies can still move
      But it does not add an unsupported CLI override or claim an immutable installation

  Rule: Generate only the automation selected by the maintainer

    Background:
      Given the selected release and its nested actions support the requested workflow interfaces
      And the producer's default branch is "trunk"

    @OB31
    Scenario Outline: Generate callers for <level>
      Given Orders uses a <distribution> registration
      When I choose <level> with comments, releases and notifications disabled
      Then the plan contains exactly <callers> as reusable Contractual workflow calls
      And the new caller jobs together require <writes>
      But no unrelated GitHub permissions, inherited secrets or workflow dispatches are added

      Examples:
        | distribution | level                    | callers                                                          | writes                                   |
        | Git-only     | local checks             | none                                                             | no writes                                |
        | Git-only     | pull request review only | contract-check.yml                                               | no writes                                |
        | Git-only     | review and proposals     | contract-check.yml, version-contracts.yml                        | contents and pull requests for proposals |
        | scoped npm   | review through delivery  | contract-check.yml, version-contracts.yml, publish-contracts.yml | proposal writes and package uploads      |

    @OB32
    Scenario: Start with a strict read-only check
      When I request review only with the default policy
      Then the caller subscribes to pull requests with contents read access
      And strict compatibility is enabled and PR comments are disabled
      And the handoff identifies the check to require in branch protection
      But setup leaves branch protection unchanged and never promises automatic changesets

    @OB33
    Scenario: Add feedback without changing the verdict
      Given I explicitly enable same-repository comments
      When I inspect the rendered caller and the jobs it invokes
      Then the review caller permits the optional writer to update pull requests
      And the check job still has contents read access only
      And the comment job consumes the matching report without checking out proposed code
      But no PR event can invoke a version proposal or package upload

    @OB34
    Scenario: Respect a nonstandard default branch
      Given the producer releases from "trunk"
      And I opted into version proposals and tagless publication
      When I inspect the caller triggers
      Then proposals can start from a trusted push to "trunk" or a manual run there
      And publication selects an approved merge or an explicit recovery of that approval
      But the callers do not assume a branch named "main" or grant package writes to planning

    @OB35
    Scenario Outline: Identify the missing prerequisite when <condition>
      Given I requested delivery and <condition>
      When setup checks the prerequisites
      Then the report identifies <action> for the owner
      And shows whether read-only review can proceed independently
      But it never changes organization policy, merge settings, credentials or package access

      Examples:
        | condition                                     | action                                      |
        | the organization forbids bot-created PRs      | enable proposal creation or defer proposals |
        | only squash merges are allowed                | preserve both parents for trusted delivery  |
        | the release branch differs from "trunk"       | reconcile the producer's branch policy      |
        | every contract is Git-only                    | opt a contract into scoped packaging        |
        | the npm scope belongs to another organization | correct the package owner                   |
        | repository permissions cannot be inspected    | verify access before claiming readiness     |

    @OB36
    Scenario: Adopt the team workflow instead of creating duplicate checks
      Given an existing CI file already calls the selected check for all pull requests
      When I request the same review coverage
      Then setup recognizes the existing call and lists its file and job
      But the plan adds no second check for the same PR

    @OB37
    Scenario: An occupied filename is not permission to replace the team's CI
      Given an unrelated workflow occupies the proposed path
      When I request a review caller
      Then the preview shows the collision and offers a separate destination
      And I must resolve the collision before the caller can be written
      But existing jobs, triggers, permissions and comments remain unchanged

    @OB67
    Scenario: Render only the inputs that the selected workflow accepts
      Given I choose strict review with a comment and version proposals
      When I inspect the caller files against the selected workflow declarations
      Then the review call explicitly selects the following values
        | input            | value |
        | comment          | true  |
        | fail-on-breaking | true  |
      And the version call supplies no inputs to a workflow that declares none
      And the caller jobs resolve to the same verified Action release
      But no local CLI path, generator command or unsupported version argument crosses a job boundary

    @OB68
    Scenario: Upgrade an existing snapshot workflow deliberately
      Given an old root Action still controls snapshot review and release
      When I preview workspace adoption
      Then the handoff identifies the existing triggers, branch and possible duplicate writers
      And requires a separate migration decision before enabling overlapping callers
      But neither snapshot history nor the active workflow is replaced
