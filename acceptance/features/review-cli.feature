@acceptance @cli
Feature: Keep command discovery and existing automation usable

  @J1 @C01
  Scenario: Help distinguishes local packages, approvals and registry access
    Given the native CLI is available without Node or npm
    When I read the command help and the help for each group
    Then the usage shows "contractual <group> <action> [target] [options]"
    And the groups advertise these actions
      | group     | actions                                         |
      | project   | init, status                                    |
      | contract  | add, list, remove, lint, diff, breaking, sync    |
      | changeset | add, plan, apply                                |
      | pre       | enter, status, exit                             |
      | package   | init, export                                    |
      | release   | list, inspect, plan, publish                     |
      | registry  | list, inspect, diff                             |

  Scenario Outline: Existing automation can still call <legacy>
    Given the reviewed legacy invocation for "<legacy>" with its supported flags and inputs
    When I invoke that spelling on the candidate
    Then it performs the same operation as "<current>"
    And its exit behavior and machine output retain the legacy contract
    And where --json was supported, stdout remains valid legacy JSON without a deprecation message

    @J1 @C01 @C02 @C06
    Examples: Workspace commands
      | legacy | current        |
      | init   | project init   |
      | status | project status |
      | lint   | contract lint  |

    @J2 @C07 @C08 @C10 @C12
    Examples: Review commands
      | legacy    | current           |
      | diff      | contract diff     |
      | breaking  | contract breaking |
      | changeset | changeset add     |
      | version   | changeset apply   |

  @J2 @C11 @C12
  Scenario: A legacy dry run remains a preview
    Given Orders has a pending patch and a previously approved version of 1.8.2
    When I use the existing version dry-run invocation
    Then the preview shows Orders 1.8.3 without changing files or Git refs
    And the patch is still pending and nothing was published

  # Apply these checks to the same CLI runs as the journeys below.
  # C02 owns the project status pair. W3 and W6 cover the separate Action report.
  @A28
  Scenario Outline: Automation can read each supported <operation> report even on failure
    Given a known success and a known failure for each supported JSON command in <operation>
    When I request the reports using --format json for new commands
    Then each command's entire stdout parses as one versioned JSON document for that operation
    And its result and process exit agree with the expected success, policy failure or operational error
    And progress and diagnostics go only to stderr without prompts or spinners
    And each finding includes its native code, severity, location and an actionable explanation
    And totals match the details or the report identifies truncation and links to the full results

    Examples:
      | operation                                      |
      | J1 contract queries and validation             |
      | J2 comparisons, compatibility checks and plans |
      | J3 prerelease status                           |
      | J4 approval queries, delivery plans and publication |
      | J5 registry queries and comparisons            |
