@acceptance @onboarding
Feature: Take a repository from application code to a verified first review
  The maintainer chooses the scope. The skill explains the repository.
  The workspace produces the same reviewable change with or without an agent.

  Rule: A team can start small and add automation later

    @OB59 @agent
    Scenario: Set up one code-first service without a GitHub connection
      Given I have a single NestJS service with Swagger document construction but no tracked schema
      And the service has a locked toolchain and an existing test command
      When I ask the agent
        """
        Set up Contractual for the public Orders API.
        Keep our current build and use local Git checks for now.
        """
      Then I see the source location for the public API and a proposed offline export
      And I am asked to confirm the API boundary, output path and starting version
      But I am not asked to select a GitHub organization or change package access
      When I authorize the isolated export and choose "orders-api" at "1.0.0"
      Then I see the exact producer edit and the document from the isolated trial
      And I can inspect POST /orders and its required response fields before applying
      When I accept the producer edit and track the validated document and its references
      Then the skill previews the registration with "contractual project init --plan choices.json --dry-run --format json"
      And I see the existing source path, initial version and changeset without any workflow
      When I approve the preview and the skill applies it through "contractual project init"
      And I commit the reviewed files myself
      Then a clean clone can lint Orders and reproduce its document with the approved command
      And my existing tests still run
      But the handoff marks version approval as pending

    @OB60 @agent
    Scenario: Add a generated event to a monorepo that already reviews its API
      Given Orders has an approved handwritten API and an existing Contractual check
      And the repository also contains a code-first event producer and a Checkout client
      When the agent asks which event is public and which consumers are confirmed
      And I select OrderCreated and confirm Checkout only for that event
      Then the skill previews the additions through "contractual project init" in the existing workspace
      And the proposed setup reuses the existing API check
      And it shows the event's exporter, freshness check and initial version separately
      But it leaves the API source, previously approved version and existing declarations unchanged
      When I apply the reviewed additions
      Then status reports both contracts for Orders and the confirmed event consumer
      And a second preview has no changes

    @OB61 @workflow
    Scenario: Generate a complete setup without an agent
      Given a valid Orders API is registered with a confirmed scoped package
      And I have a verified compatible workflow release and confirmed local inputs
      When I run "contractual project init" and choose strict review, proposals and tagless publication
      Then I can inspect the generated caller files without an agent account or language model
      And the review lists each of the following
        * The PR check and its optional comment policy
        * The default branch used to propose versions
        * The package names and the trusted publication trigger
        * The write permissions each caller would grant
      When I apply the reviewed plan
      Then the written caller files match the reviewed bytes
      But setup has made no change to GitHub settings, package permissions or remote refs

  Rule: A successful onboarding run ends with evidence from the selected path

    @OB62 @hosted
    Scenario: Carry an approved change from a generated schema to an independent consumer
      Given the selected Action release and CLI have been verified in separate authorized test repositories
      And the producer has approval for "orders-api" at "1.0.0" and uses the generated callers
      And the consumer can read the existing scoped package
      When a developer adds order tracking, regenerates the schema and records a minor changeset
      Then the PR head has passing freshness and compatibility checks
      When the maintainer merges the source PR
      Then one verified Version Contracts proposal offers "1.1.0"
      But the registry still reports "1.0.0" as the last delivered version
      When the maintainer merges the reviewed proposal preserving both parents
      Then the trusted delivery job verifies the package at "1.1.0" against that approval
      And a fresh consumer job compares "1.0.0" with "1.1.0" and finds the added tracking path
      And the handoff links the source revision, approval, workflow attempts and verified package digest

    @OB63 @hosted
    Scenario: Optional release feedback reflects only verified delivery
      Given a merged approval has its matching trusted lightweight group tag
      And the approval enables "release.tag" and "release.github"
      And the owner has confirmed that repository readers may see the package information
      And the source PR has an accessible bot-owned review comment
      And release, attachments and source notifications were each selected
      When a package is verified but the attachment readback fails
      Then package delivery is shown separately from the failed release step
      But no notification advertises an unverified download
      When the same approval is retried and the attachment bytes are verified
      Then the release contains the approved changelog and exactly one matching archive
      And the existing source comment reports verified package delivery without a second comment
