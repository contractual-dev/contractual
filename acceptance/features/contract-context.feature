@acceptance @cli
Feature: Retrieve reproducible contract context before changing a service

  Background:
    Given a committed Payments contract with a referenced Money schema and a declared consumer

  Rule: Only files selected from the requested commit belong to its context

    Scenario: Read a referenced schema after the working copy changes
      When I inspect the committed Payments context
      Then the digest and file inventory match the independent review record
      And the report identifies the direct operation and the declared consumer
      But the report includes no source bytes or private configuration
      When I edit Money locally and request it at the recorded commit and digest
      Then I receive the original Money schema
      And both requests leave the checkout unchanged and run offline

    Scenario Outline: Refuse a request outside the reviewed inputs
      When I request Payments with <invalid input>
      Then the command fails without returning contract content
      And the request leaves the checkout unchanged and runs offline

      Examples:
        | invalid input          |
        | a different digest     |
        | an unselected filename |
        | a mutable branch       |
