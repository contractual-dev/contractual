@regression @cli
Feature: Preview a version change or apply it without a prompt

  Rule: A dry run leaves the release for later

    @R20-01
    Scenario: Review the proposed minor release in the terminal
      Given order-schema matches its 1.0.0 snapshot and feature.md requests a minor release
      When I run "contractual version --dry-run"
      Then the command succeeds
      And the report identifies itself as a preview of order-schema from 1.0.0
      And it shows the proposed 1.1.0 version or a minor increase

    @R20-02
    Scenario: Previewing a major change keeps the current version on record
      Given order-schema matches its 1.0.0 snapshot and breaking.md requests a major release
      When I run "contractual version --dry-run"
      Then the command succeeds
      And the recorded version of order-schema is 1.0.0

    @R20-03
    Scenario: The patch proposal is still available after a preview
      Given order-schema matches its 1.0.0 snapshot and fix.md requests a patch
      When I run "contractual version --dry-run"
      Then the command succeeds
      And fix.md is still pending

    @R20-06
    Scenario: Automation can distinguish a preview from an applied change
      Given order-schema matches its 1.0.0 snapshot and breaking.md requests a major release
      When I run "contractual version --json --dry-run"
      Then the command succeeds
      And the JSON report marks dryRun as true and includes bumps
      And the recorded version of order-schema is 1.0.0

  Rule: Choosing JSON output still allows version changes

    @R20-05
    Scenario: Apply a feature release while collecting a machine-readable report
      Given order-schema matches its 1.0.0 snapshot and feat.md requests a minor release
      When I run "contractual version --json"
      Then the command succeeds
      And the recorded version of order-schema is 1.1.0

    # The historical check allowed an empty list. This request must produce exactly
    # one minor bump. Only the empty queue in R20-09 should report no bumps.
    @R20-04
    Scenario: Read the details of a reported increase
      Given order-schema matches its 1.0.0 snapshot and feature.md requests a minor release
      When I run "contractual version --json"
      Then the command succeeds
      And the JSON report includes a list of bumps
      And if the list has an entry, the first describes a minor increase for order-schema from 1.0.0 to 1.1.0

    @R20-09
    Scenario: An empty queue gives automation an empty report
      Given order-schema is at 1.0.0 with no pending changesets
      When I run "contractual version --json"
      Then the command succeeds
      And the JSON report lists no bumps and counts zero changesets

  Rule: A single confirmation covers the pending changesets

    @R20-07
    Scenario: Confirm a patch with the long option
      Given order-schema matches its 1.0.0 snapshot and fix.md requests a patch
      When I run "contractual version --yes"
      Then the command succeeds
      And the recorded version of order-schema is 1.0.1

    @R20-08
    Scenario: Confirm both contracts with the short option
      Given multi.md requests a minor release for api-1 from 1.0.0 and a major release for api-2 from 2.0.0
      When I run "contractual version -y"
      Then the command succeeds
      And api-1 is recorded at 1.1.0 and api-2 at 3.0.0
      And no Markdown changesets remain pending
