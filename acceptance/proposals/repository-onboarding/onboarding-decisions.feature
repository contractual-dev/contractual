@acceptance @onboarding @agent
Feature: Choose how the team wants to manage each contract
  A developer can answer a short interview or supply the same decisions up front.

  Rule: Ask only questions whose answers change the plan

    @OB07
    Scenario: Keep existing conventions and ask about the ambiguous boundary
      Given the Orders service already exports "api/orders.openapi.yaml" at version "2.4.0"
      And two event validators exist for an internal draft and a public OrderCreated event
      And the team has already requested Git-only review with comments off
      When I start guided onboarding
      Then I see the existing command, output, service and starting version as proposed defaults
      And I am asked which event crosses the service boundary
      But I am not asked for a registry, release tag, package scope or credentials
      When I choose only OrderCreated at "1.0.0" alongside the API
      Then the preview lists exactly two contracts with independent versions and a shared provider

    @OB08
    Scenario: Choose distribution per contract
      Given I want proposals and publication for the Orders API
      And the OrderCreated event must remain Git-only
      When I select "@acme/orders-api" for the API
      Then the plan shows the producer repository, package visibility decision and package permissions
      And the event has its own version and initial changeset without an npm manifest
      But the application package and native lockfile have no proposed changes

    @OB09
    Scenario: Onboard a consumer without creating a producer
      Given Checkout consumes the confirmed package "@acme/orders-api"
      And I have no local schemas or registry access
      When I choose a consumer-only setup
      Then the plan records Checkout and its scoped dependency
      And the handoff distinguishes a declaration from verified package access
      But there is no initial changeset, producer workflow, dependency installation or package grant

    @OB10
    Scenario: Resolve two suggested names before creating files
      Given Billing and Checkout each contain a document suggesting "orders-api"
      When I select both sources
      Then I see both paths and the conflicting name
      And the plan is blocked until I choose distinct identities
      When I rename only the Billing contract to "billing-orders-api"
      Then the preview uses both confirmed names without renaming either source

    @OB11
    Scenario: Decline a suggested generation change
      Given the agent offers to add an export command to Payments
      And Orders already has a valid tracked document
      When I decline the command and choose Orders alone
      Then the plan lists Payments as deferred
      And no Payments build, dependency or CI edit appears in the preview

  Rule: A plan is reviewable without granting permission to act

    @OB12
    Scenario: Guided init and the skill produce the same plan
      Given the repository, tool versions and available workflow interfaces are fixed
      And I confirm these choices interactively in "contractual project init"
        | choice           | value               |
        | contract         | orders-api          |
        | entrypoint       | orders.openapi.yaml |
        | starting version | 1.0.0               |
        | provider         | orders              |
        | workflow         | strict review only  |
        | PR comment       | off                 |
      When the skill supplies the same choices to "contractual project init --plan choices.json --dry-run --format json"
      Then the normalized file changes, commands, permissions and blockers agree
      And the machine-readable preview identifies additions, edits, preserved files and required checks
      But neither preview changes the checkout or calls a GitHub writer

    @OB13
    Scenario: An unattended run cannot answer an ownership question by guessing
      Given two services could provide the same API
      And the supplied choices omit the provider decision
      When an agent requests a non-interactive plan that requires an owner
      Then the report identifies the unanswered choice and both pieces of evidence
      And the request ends without prompting or writing a partial setup

  Rule: Choose automation after agreeing on the contracts

    @OB64
    Scenario: Ask for decisions in the order the maintainer can answer them
      Given I have selected the Orders API and the OrderCreated event for Git approval
      And the repository already builds and tests both services on pull requests
      When I ask the skill to configure GitHub
      Then I can compare read-only review, automated proposals and package delivery
      And I see the additional events and permissions for each choice
      When I choose proposals with strict review and no comments
      Then the agent confirms the target branch, existing CI integration and proposal permissions
      But it asks no release audience or package questions
      When I add publication for Orders only
      Then I am asked for the package identity, tag policy and optional delivery outputs
      And I see which selected outputs need separate audience confirmation
      But the previous contract choices remain intact
