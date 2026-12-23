@regression @policy
Feature: Review what a manual release preview can access

  @R22A-15
  Scenario: Only next supplies the source for a preview
    Given the release preview definition in .github/workflows/release-preview.yml
    When I inspect the manual inputs and the preview job
    Then the operator has no "target_branch" input
    And the job requires exactly "github.ref == 'refs/heads/next'"
    And the first checkout selects "next" with persist-credentials set to false

  @R22A-16
  Scenario: The preview reads repository contents without sharing a cache
    Given the release preview definition in .github/workflows/release-preview.yml
    When I inspect the workflow permissions and the preview steps
    Then the complete permission set is "contents: read"
    And no preview step uses an action under "actions/cache/" or a version of "actions/cache@"
    And every preview step leaves the "cache" input unset
