@acceptance @onboarding @workflow
Feature: Check that generated contracts match the code under review
  A compatible diff of two stale documents would give reviewers false confidence.
  The producer checks generation separately from Contractual's schema comparison.

  Background:
    Given Orders generates a tracked OpenAPI document and a referenced Item schema
    And OrderCreated is a tracked JSON Schema generated from a selected event validator
    And the producer has confirmed the commands and expected output sets

  Rule: Run application code only in the producer's read-only environment

    @OB38
    Scenario: Compose generation, validation and comparison
      Given the producer already runs its node build on pull requests
      When I inspect the generated CI plan
      Then it reuses the approved build environment or identifies a separate read-only job
      And it checks the exact proposed revision with the confirmed toolchain and working directories
      And it compares regenerated files and references with the tracked set before reporting freshness
      And the reusable contract check reads committed schemas in its own checkout
      But no privileged writer executes the generator or consumes an executable built by PR code

    @OB39
    Scenario: Code changes without a schema edit
      Given a PR changes the Orders handler so the generator now omits required "items"
      And no schema file changed in Git
      When the proposed CI jobs run
      Then the freshness check runs despite the absence of schema path changes
      And it fails with the affected file and the local regeneration command
      But a clean schema comparison cannot override that failure

    @OB40
    Scenario Outline: Detect output drift when <change>
      Given the Orders API entrypoint regenerates byte for byte
      When <change>
      Then the freshness check fails and names <file>
      And the CI job leaves the branch unchanged

      Examples:
        | change                                            | file                             |
        | a nested generated reference changes              | models/Item.yaml                 |
        | the generator no longer emits a tracked reference | models/Item.yaml                 |
        | a new untracked generated reference appears       | models/Discount.yaml             |
        | the tracked event no longer matches its validator | events/order-created.schema.json |

    @OB41
    Scenario: An existing tracked file cannot mask an exporter that emitted nothing
      Given the approved Orders document exists in the checkout
      When the export command succeeds without emitting its expected entrypoint
      Then the freshness check fails for the missing output
      But it never treats the pre-existing file as evidence of successful generation

    @OB42
    Scenario: Regeneration faithfully reproduces a breaking change
      Given the latest approval and PR base require "items" in the 201 response to POST /orders
      And the tracked Orders response and the regenerated output both make "items" optional
      And a major changeset covers the edit
      When I run freshness, lint and strict review
      Then freshness passes
      And lint passes for the valid document
      And the review still reports a breaking change to the 201 response of POST /orders
      But CI does not create a repair commit or edit the changeset

    @OB43
    Scenario: An exporter needs credentials unavailable on forks
      Given a fork cannot obtain the private dependency needed by an exporter
      When the fork opens a pull request
      Then the read-only contract check still runs on the proposed revision
      And freshness is visibly incomplete and cannot satisfy its required check
      But no writer, repository secret or privileged checkout is used to work around the failure
