@regression @policy
Feature: Restrict the release preview workflow to trusted sources

  @R22A-15
  Scenario: A caller cannot select the branch that the preview checks out
    Given I read .github/workflows/release-preview.yml
    When I inspect its dispatch inputs and preview job
    Then the inputs omit "target_branch"
    And the job condition is exactly "github.ref == 'refs/heads/next'"
    And the first "actions/checkout@" step uses ref "next" with persist-credentials false

  @R22A-16
  Scenario: The preview declares read-only permissions and no cache settings
    Given I read .github/workflows/release-preview.yml
    When I inspect its permissions and every step in the preview job
    Then the only permission is read access to contents
    And no step's action starts with "actions/cache/" or "actions/cache@"
    And every step omits the "cache" input
