@regression @cli
Feature: Choose the checks that apply to each contract

  Rule: Teams can use their own tools for Petstore

    @R11C-01
    Scenario: The team's linter leaves a record of its run
      Given Petstore uses a lint script with the {spec} placeholder
      And the script creates lint-marker.txt when it runs
      When I run "contractual lint"
      Then the command succeeds
      And I find lint-marker.txt in the project

    @R11C-05
    Scenario: The team's comparison tool reviews a new endpoint
      Given Petstore has gained GET /pet/health since its 1.0.0 snapshot
      And its comparison script takes {old} and {new} and creates breaking-marker.txt when it runs
      When I run "contractual breaking"
      Then the command succeeds
      And I find breaking-marker.txt in the project

    @R11C-08
    Scenario: A custom linter can coexist with the standard compatibility check
      Given Petstore has a passing lint command with {spec} and uses the default comparison
      When I run "contractual lint"
      Then the command succeeds
      When I run "contractual breaking"
      Then the command succeeds

    @R11C-02
    Scenario: A lint command with no document argument still leaves Petstore errors visible
      Given Petstore sets its lint command to "exit 1" without a {spec} placeholder
      When I run "contractual lint"
      Then the command exits with code 1
      And the lint report mentions an error

    @R11C-06
    Scenario: An override with no file arguments cannot make identical documents fail
      Given Petstore matches its 1.0.0 snapshot
      And its comparison command would report a breaking change and exit 1 but takes neither {old} nor {new}
      When I run "contractual breaking"
      Then the command succeeds

  Rule: A team can turn off a check for an individual contract

    @R11C-03
    Scenario: Opting out of Petstore linting clears the report in both display modes
      Given linting is disabled for Petstore
      When I run "contractual lint"
      Then the command succeeds
      When I run "contractual lint --format json"
      Then the command succeeds
      And the JSON lint report has no results
      And the error count is zero

    @R11C-04
    Scenario: Even a malformed document is excluded when linting is off
      Given bad-spec is an invalid OpenAPI document with linting disabled
      When I run "contractual lint"
      Then the command succeeds
      When I run "contractual lint --format json"
      Then the command succeeds
      And the JSON lint report has no results

    @R11C-09
    Scenario: Turning off checks for the old API leaves the new API under review
      Given api-v1 and api-v2 contain the same Petstore document
      And api-v1 opts out of linting and compatibility checks while api-v2 keeps the defaults
      When I run "contractual lint --format json"
      Then the command exits with code 1
      And api-v2 is the only contract in the JSON lint report
      And the report counts at least one error

    @R11C-07
    Scenario: The review ignores an endpoint removal when compatibility checks are off
      Given Petstore lost GET /pet/findByTags since its 1.0.0 snapshot
      And compatibility checks are disabled for Petstore
      When I run "contractual breaking"
      Then the command succeeds
      And Contractual reports no changes detected

  Rule: A missing tool cannot certify a contract

    @R22R-02
    Scenario: The project asks for unavailable AsyncAPI checks
      Given events is recorded at 1.0.0 and both the contract and snapshot use AsyncAPI 3.0.0
      When I run "contractual lint --format json"
      Then the command fails
      When I run "contractual diff"
      Then the command fails
