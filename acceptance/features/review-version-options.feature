@regression @cli
Feature: Preview and confirm legacy version changes

  @R20-01
  Scenario: Show the proposed minor in a dry run
    Given order-schema at 1.0.0 has a matching snapshot and a minor request in feature.md
    When I run the legacy CLI with "version --dry-run"
    Then the preview succeeds and mentions dry run or preview, order-schema and 1.0.0
    And it shows 1.1.0 or minor

  @R20-02
  Scenario: Preview a major without changing the recorded version
    Given order-schema at 1.0.0 has a matching snapshot and a major request in breaking.md
    When I run the legacy CLI with "version --dry-run"
    Then the preview succeeds and versions.json still records order-schema at 1.0.0

  @R20-03
  Scenario: Preview a patch without deleting its changeset
    Given order-schema at 1.0.0 has a matching snapshot and a patch request in fix.md
    When I run the legacy CLI with "version --dry-run"
    Then the preview succeeds and fix.md remains pending

  @R20-04
  Scenario: Inspect the first bump when the JSON array contains one
    Given order-schema at 1.0.0 has a matching snapshot and a minor request in feature.md
    When I run the legacy CLI with "version --json"
    Then the command succeeds and stdout is JSON with a bumps array
    And if present the first bump names order-schema, old 1.0.0, new 1.1.0 and type minor

  @R20-05
  Scenario: Apply a minor using JSON mode alone
    Given order-schema at 1.0.0 has a matching snapshot and a minor request in feat.md
    When I run the legacy CLI with "version --json"
    Then versioning succeeds and records order-schema at 1.1.0

  @R20-06
  Scenario: Combine JSON mode with a dry run
    Given order-schema at 1.0.0 has a matching snapshot and a major request in breaking.md
    When I run the legacy CLI with "version --json --dry-run"
    Then the preview succeeds with dryRun true and a defined bumps value in JSON
    And versions.json still records order-schema at 1.0.0

  @R20-07
  Scenario: Confirm a patch with the long option
    Given order-schema at 1.0.0 has a matching snapshot and a patch request in fix.md
    When I run the legacy CLI with "version --yes"
    Then versioning succeeds and records order-schema at 1.0.1

  @R20-08
  Scenario: Confirm two bumps with the short option
    Given multi.md requests a minor for api-1 at 1.0.0 and a major for api-2 at 2.0.0
    When I run the legacy CLI with "version -y"
    Then versioning succeeds and records api-1 at 1.1.0 and api-2 at 3.0.0
    And no Markdown changesets remain

  @R20-09
  Scenario: Report an empty JSON result
    Given order-schema is at 1.0.0 with no pending changesets
    When I run the legacy CLI with "version --json"
    Then the command succeeds with zero bumps and a changesets count of zero in JSON
