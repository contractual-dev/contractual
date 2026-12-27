@acceptance @cli @openapi-compatibility
Feature: Keep existing OpenAPI clients working
  Clients must still be able to send every valid request and read every possible response.
  For example, a client that decodes an integer ID cannot safely read the string "42".

  Background:
    Given POST /pets uses this OpenAPI 3.1 schema for its request and response
      """json
      {
        "type": "object",
        "required": ["id"],
        "properties": { "id": { "type": "integer" } }
      }
      """

  Rule: A server must accept every ID that a client could send before

    Scenario Outline: The server <edit> the request ID type
      Given the request ID changes from <before> to <after>
      When I run "contractual breaking --format json"
      Then the command exits with code <exit> and reports hasBreaking as <breaks>
      And the only finding is a <severity> "<category>" on the request ID
      And the first result suggests a "<bump>" version bump

      Examples:
        | edit    | before            | after             | exit | breaks | severity     | category      | bump  |
        | widens  | integer           | integer or string | 0    | false  | non-breaking | type-widened  | minor |
        | narrows | integer or string | integer           | 1    | true   | breaking     | type-narrowed | major |

  Rule: The server must only return IDs that existing clients can read

    Scenario Outline: The server <edit> the response ID type
      Given the response ID changes from <before> to <after>
      When I run "contractual breaking --format json"
      Then the command exits with code <exit> and reports hasBreaking as <breaks>
      And the only finding is a <severity> "<category>" on the response ID
      And the first result suggests a "<bump>" version bump

      Examples:
        | edit    | before            | after             | exit | breaks | severity     | category      | bump  |
        | widens  | integer           | integer or string | 1    | true   | breaking     | type-widened  | major |
        | narrows | integer or string | integer           | 0    | false  | non-breaking | type-narrowed | minor |
