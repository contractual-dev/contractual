@acceptance @cli @J2
Feature: Approve an existing API for the first time

  Rule: Registration establishes a version without inventing a predecessor

    @C01 @C07 @G6
    Scenario: Review the first registration and the next service edit
      Given a service has an unregistered OpenAPI document with GET /payments
      When I register the existing document at 2.4.0 and review the registration PR
      Then Payments is initial at 2.4.0 with no comparison baseline or compatibility verdict
      When the registration lands and I request the Version Contracts proposal
      Then it proposes exactly 2.4.0 with the registration PR as its source
      But it does not rewrite the service document or its version metadata
      When I merge the proposal and remove GET /payments from the original document
      Then the next comparison uses the approval commit and reports a breaking removal
