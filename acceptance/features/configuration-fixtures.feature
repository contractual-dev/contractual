@regression @policy
Feature: Identify the document format declared in an example project
  These checks read the saved YAML directly. They exercise no Contractual command.

  Scenario Outline: The project declares the format of <contract>
    Given a project with no recorded versions points "<contract>" at "<path>" with type "<type>"
    And the referenced file describes <document>
    When I read the contracts list from contractual.yaml
    Then the first entry declares type "<type>"

    @R13C-29
    Examples: An event stream with no channels yet
      | contract | path              | type     | document                                               |
      | events   | specs/events.yaml | asyncapi | Events API 1.0.0 using AsyncAPI 2.6.0 with no channels |

    @R13C-30
    Examples: A data contract
      | contract      | path                | type | document                                                  |
      | data-contract | contracts/data.yaml | odcs | Data Contract 1.0.0 using dataContractSpecification 1.0.0 |
