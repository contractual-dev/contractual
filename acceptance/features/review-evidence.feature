@acceptance @cli
Feature: Explain what an OpenAPI change allows a client to receive
  As a reviewer I need to distinguish a changed rule from a response that
  the proposed contract permits and the previous contract rejects.

  Background:
    Given the approved Orders API requires id and items in its POST /orders 201 response

  Rule: A demonstrated change has a reproducible counterexample

    Scenario Outline: Demonstrate the missing field in <representation>
      Given the author removes items from the required list in <representation>
      When I review the same revisions twice
      Then both reports identify the same response change in <media>
      And both contain the same example object with a string id and no items
      * The previous schema rejects that object because items is missing
      * The proposed schema accepts that object
      But the finding makes no claim about a running service

      Examples:
        | representation  | media                       |
        | inline JSON     | application/json            |
        | vendor JSON     | application/vnd.orders+json |
        | referenced JSON | application/json            |

    Scenario: A major changeset covers the bump while strict review still fails
      Given the author removes items from the required list in inline JSON
      And records a major changeset for Orders
      When I review the proposed merge
      Then the version decision is covered
      But strict compatibility still fails with a demonstrated response change

  Rule: A change to one required list alone cannot establish that an omission is allowed

    Scenario Outline: Withhold the example when <constraint>
      Given the author removes items from the required list in inline JSON
      And <constraint>
      When I review the proposed merge
      Then the report identifies a detected removal of items from the required list
      But it supplies no example or claim that the response can omit items
      And strict review keeps the original breaking verdict

      Examples:
        | constraint                                        |
        | an allOf branch still requires items              |
        | the unchanged id must match a private pattern     |
        | the proposed schema forbids the generated id      |

    Scenario: Restoring the guarantee clears the finding
      Given the author removes items from the required list in inline JSON
      And restores the original requirement before review
      When I review the proposed merge
      Then neither comparison reports a change or a counterexample
