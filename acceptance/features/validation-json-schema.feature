@regression @bridge
Feature: Give a schema author actionable lint feedback
  An author can check individual style rules while editing a document and run
  the full linter before sharing it. A diagnostic has a rule ID, a severity,
  a message and a location in the schema.

  Rule: Authors can identify a rule and understand its importance

    @R15-01
    Scenario: Discover which rules can be selected
      Given the JSON Schema linter's built-in rule catalog
      When I ask for the available rule IDs
      Then the list contains at least 16 entries

    @R15-02
    Scenario: Use an ID from the catalog to retrieve its explanation
      Given the JSON Schema linter's built-in rule catalog
      When I request a description for every rule ID
      Then every rule in the catalog has a nonempty description
      And every returned description matches the catalog entry for that ID

    @R15-03
    Scenario: Distinguish errors from warnings before selecting rules
      Given the JSON Schema linter's built-in rule catalog
      When I read the severity of every registered rule
      Then every severity is either "warning" or "error"

  Rule: The dialect declaration belongs at the root of a schema resource

    @R15-04
    Scenario: The author omitted the dialect for the whole document
      Given an object with a string field "name" and no $schema declaration
      When I check the schema against the style rules
      Then the findings include "missing-schema"
      And that finding is a warning
      And its path is "/"

    @R15-05
    Scenario: The document identifies its dialect
      Given a string schema declaring draft 2020-12
      When I check the schema against the style rules
      Then the findings omit "missing-schema"

    @R15-06
    Scenario: An ordinary property repeats the document's dialect
      Given a draft 2020-12 object whose string field "nested" repeats the root $schema
      And the field has no $id
      When I check the schema against the style rules
      Then the findings include "schema-not-at-root"
      And the reported path contains "nested"

    @R15-07
    Scenario: A property can introduce a separate schema resource
      Given a draft 2020-12 object whose string field "nested" repeats the root $schema
      And the field declares its own $id "https://example.com/nested"
      When I check the schema against the style rules
      Then the findings omit "schema-not-at-root"

  Rule: A title and a description help readers understand the schema

    @R15-08
    Scenario: A string document has no title
      Given a draft 2020-12 string schema without a title
      When I check the schema against the style rules
      Then the findings include "missing-title"
      And that finding is a warning

    @R15-10
    Scenario: A string document has no description
      Given a draft 2020-12 string schema without a description
      When I check the schema against the style rules
      Then the findings include "missing-description"

    Scenario Outline: Provide the missing <field>
      Given a draft 2020-12 string schema with <field> "<value>"
      When I check the schema against the style rules
      Then the findings omit "<rule>"

      @R15-09
      Examples:
        | field | value     | rule          |
        | title | My Schema | missing-title |

      @R15-11
      Examples:
        | field       | value          | rule                |
        | description | A string value | missing-description |

  Rule: A fixed value and a list of choices have different uses

    @R15-12
    Scenario: A list with one possible value can be expressed more simply
      Given a string enum containing only "only-value"
      When I check the schema against the style rules
      Then the findings include "enum-to-const"
      And the explanation mentions "const"

    @R15-13
    Scenario: A real choice needs more than a constant
      Given a string enum containing "a", "b" and "c"
      When I check the schema against the style rules
      Then the findings omit "enum-to-const"

    @R15-14
    Scenario: The list itself establishes the string type
      Given a string enum containing "a", "b" and "c"
      When I check the schema against the style rules
      Then the findings include "enum-with-type"
      And the explanation mentions "redundant"

    @R15-15
    Scenario: The list already covers both declared types
      Given an enum containing "a", 1, "b" and 2 with type set to string or number
      When I check the schema against the style rules
      Then the findings include "enum-with-type"

    @R15-16
    Scenario: The constant already establishes the string type
      Given the constant "fixed-value" with type set to string
      When I check the schema against the style rules
      Then the findings include "const-with-type"
      And the explanation mentions "redundant"

    @R15-17
    Scenario: The type also permits null, which the constant does not
      Given the constant "fixed-value" with type set to string or null
      When I check the schema against the style rules
      Then the findings omit "const-with-type"

  Rule: A conditional needs a test and at least one consequence

    @R15-18
    Scenario: The author wrote only the condition
      Given an object whose "if" checks whether the type field equals "a"
      And neither branch is present
      When I check the schema against the style rules
      Then the findings include "if-without-then-else"
      And the explanation mentions "no effect"

    Scenario Outline: The condition works with just the "<branch>" branch
      Given an object whose "if" checks whether the type field equals "a"
      And only the "<branch>" branch is present and requires "<field>"
      When I check the schema against the style rules
      Then the findings omit "if-without-then-else"

      @R15-19
      Examples:
        | branch | field |
        | then   | extra |

      @R15-20
      Examples:
        | branch | field |
        | else   | other |

    Scenario Outline: The "<branch>" requirement has no condition to activate it
      Given an object with a "<branch>" branch requiring "<field>" and no "if"
      When I check the schema against the style rules
      Then the findings include "then-else-without-if"
      And the explanation mentions "<branch>"

      @R15-21
      Examples:
        | branch | field |
        | then   | extra |

      @R15-22
      Examples:
        | branch | field |
        | else   | other |

  Rule: Array constraints need a clear target

    @R15-23
    Scenario: A rule for every item leaves no extra positions to validate
      Given an array uses one string schema for all items and a numeric schema for additionalItems
      When I check the schema against the style rules
      Then the findings include "additional-items-redundant"
      And the explanation mentions "ignored"

    @R15-24
    Scenario: Extra positions after a tuple can have their own type
      Given the items tuple starts with a string and a number and additionalItems permits booleans
      When I check the schema against the style rules
      Then the findings omit "additional-items-redundant"

    Scenario Outline: The <limit> limit needs a schema to match against
      Given an array sets <limit> to <count> without a contains schema
      When I check the schema against the style rules
      Then the findings include "contains-required"
      And the explanation mentions "<limit>"

      @R15-25
      Examples: Lower limit
        | limit       | count |
        | minContains | 2     |

      @R15-26
      Examples: Upper limit
        | limit       | count |
        | maxContains | 5     |

    @R15-27
    Scenario: Count only the strings in the array
      Given an array uses contains to match strings with minContains 2 and maxContains 5
      When I check the schema against the style rules
      Then the findings omit "contains-required"

  Rule: A constraint must apply to at least one declared type

    Scenario Outline: Explain why <keyword> does not apply to type <type>
      Given the schema declares type "<type>" and sets <keyword> to <value>
      When I check the schema against the style rules
      Then the findings include "type-incompatible-keywords"
      And the explanation mentions "<keyword>"
      And the explanation identifies the applicable type as "<target>"

      @R15-28
      Examples:
        | type   | keyword   | value | target |
        | number | minLength | 5     | string |

      @R15-29
      Examples:
        | type   | keyword  | value | target |
        | object | minItems | 1     | array  |

    @R15-30
    Scenario: A numeric lower bound cannot constrain text
      Given the schema declares type "string" and sets minimum to 0
      When I check the schema against the style rules
      Then the findings include "type-incompatible-keywords"
      And the explanation mentions "minimum"

    @R15-31
    Scenario: A length range and a pattern can constrain the same text
      Given a string with minLength 1, maxLength 100 and pattern "^[a-z]+$"
      When I check the schema against the style rules
      Then the findings omit "type-incompatible-keywords"

    @R15-32
    Scenario: Different constraints can apply to different members of a union
      Given a string or number with minLength 1 and minimum 0
      When I check the schema against the style rules
      Then the findings omit "type-incompatible-keywords"

  Rule: At least one value must fit between the bounds

    @R15-33
    Scenario: The minimum number is larger than the maximum
      Given a number with minimum 100 and maximum 10
      When I check the schema against the style rules
      Then the findings include "invalid-numeric-range"
      And that finding is an error
      And the explanation mentions "maximum"
      And the explanation mentions "minimum"

    @R15-34
    Scenario: An inclusive interval leaves numbers to choose from
      Given a number with minimum 0 and maximum 100
      When I check the schema against the style rules
      Then the findings omit "invalid-numeric-range"

    @R15-35
    Scenario: Both endpoints exclude the only possible number
      Given a number with exclusiveMinimum 10 and exclusiveMaximum 10
      When I check the schema against the style rules
      Then the findings include "invalid-numeric-range"
      And the explanation mentions "exclusiveMaximum"

    Scenario Outline: A minimum of ten <units> conflicts with a maximum of five
      Given a schema of type "<kind>" with <lower> set to 10 and <upper> set to 5
      When I check the schema against the style rules
      Then the findings include "<rule>"
      And that finding is an error

      @R15-36
      Examples:
        | kind   | units      | lower     | upper     | rule                 |
        | string | characters | minLength | maxLength | invalid-length-range |

      @R15-37
      Examples:
        | kind  | units | lower    | upper    | rule                |
        | array | items | minItems | maxItems | invalid-items-range |

      @R15-38
      Examples:
        | kind   | units      | lower         | upper         | rule                     |
        | object | properties | minProperties | maxProperties | invalid-properties-range |

  Rule: Authors can tell which string formats the linter recognizes

    @R15-39
    Scenario: A project introduces a private format
      Given a string with format "custom-format"
      When I check the schema against the style rules
      Then the findings include "unknown-format"
      And the explanation mentions "custom-format"

    @R15-40
    Scenario: Check the supported formats used across several documents
      Given one string schema for each of these formats
        | format    |
        | date-time |
        | date      |
        | time      |
        | email     |
        | uri       |
        | uuid      |
        | ipv4      |
        | ipv6      |
        | hostname  |
        | regex     |
      When I check each schema against the style rules
      Then every report omits "unknown-format"

  Rule: The meaning of an empty list depends on its keyword

    @R15-41
    Scenario: A list of permitted values leaves no possible choice
      Given a string schema with an empty enum
      When I check the schema against the style rules
      Then the findings include "empty-enum"
      And that finding is an error
      And the explanation mentions "never validate"

    @R15-42
    Scenario: The author wrote a requirement list without naming any fields
      Given an object declares a string field "name" and an empty required list
      When I check the schema against the style rules
      Then the findings include "empty-required"
      And that finding is a warning

    Scenario Outline: Review an empty <keyword> before publishing a compound schema
      Given the only keyword is "<keyword>" with an empty list of schemas
      When I check the schema against the style rules
      Then the findings include "empty-allof-anyof-oneof"
      And the severity of that finding is "<severity>"

      @R15-43
      Examples:
        | keyword | severity |
        | anyOf   | error    |

      @R15-44
      Examples:
        | keyword | severity |
        | oneOf   | error    |

      @R15-45
      Examples:
        | keyword | severity |
        | allOf   | warning  |

  Rule: A required field should be declared and listed only once

    @R15-46
    Scenario: The contact requires an email that has no definition
      Given a contact declares only the string field "name" but requires both "name" and "email"
      When I check the schema against the style rules
      Then the findings include "required-undefined-property"
      And the explanation mentions "email"

    @R15-48
    Scenario: The contact requires its name twice
      Given a contact declares one string field "name" and lists "name" twice in required
      When I check the schema against the style rules
      Then the findings include "duplicate-required"
      And the explanation mentions "name"

    Scenario Outline: A fully specified contact has no <problem>
      Given a contact declares string fields "name" and "email" and requires each exactly once
      When I check the schema against the style rules
      Then the findings omit "<rule>"

      @R15-47
      Examples:
        | problem                    | rule                        |
        | undeclared required field  | required-undefined-property |

      @R15-49
      Examples:
        | problem                  | rule               |
        | repeated requirement     | duplicate-required |

  Rule: A finding points to the part of the document the author can fix

    Background:
      Given a draft 2020-12 document titled "Root" with description "Root schema"

    @R15-50
    Scenario: Trace inconsistent bounds through two levels of properties
      Given the root contains an object "nested" whose numeric field "value" has minimum 100 and maximum 10
      When I check the schema against the style rules
      Then the findings include "invalid-numeric-range"
      And the reported path contains "nested"
      And the reported path contains "value"

    @R15-51
    Scenario: Find a single choice in the item definition
      Given the root is an array whose string items have an enum containing only "only"
      When I check the schema against the style rules
      Then the findings include "enum-to-const"
      And the reported path contains "items"

    @R15-52
    Scenario: Find a contradictory string length inside an alternative
      Given the root uses anyOf to permit a string with minLength 10 and maxLength 5 or a number
      When I check the schema against the style rules
      Then the findings include "invalid-length-range"
      And the reported path contains "anyOf"

    @R15-53
    Scenario: Find a contradictory item count inside a referenced definition
      Given the root refers to "#/$defs/BadDef" where the array has minItems 10 and maxItems 5
      When I check the schema against the style rules
      Then the findings include "invalid-items-range"
      And the reported path contains "$defs"

  Rule: Teams can choose which style advice to see

    @R15-54
    Scenario: Focus on a single rule even when the document has other problems
      Given a string enum containing only "only" with minLength 10 and maxLength 5
      When I check the schema with only "enum-to-const" enabled
      Then the report contains exactly one finding
      And its rule ID is "enum-to-const"

    @R15-55
    Scenario: Suppress both suggestions about a single-choice enum
      Given a string enum containing only "only"
      When I check the schema with "enum-to-const" and "enum-with-type" disabled
      Then no finding belongs to either disabled rule

  Rule: Schema validity and style advice can be checked independently

    @R15-56
    Scenario: A broken declaration still gets style feedback
      Given a schema declares the invalid type "objekt" and permits only "only" in its enum
      When I lint the document with both checks enabled
      Then the report contains at least one error
      And the report contains at least one warning

    @R15-57
    Scenario: Review style while the type declaration is unfinished
      Given a schema declares the invalid type "objekt"
      When I lint the document with meta-validation disabled
      Then no error has a rule ID starting with "meta:"

    @R15-58
    Scenario: Check validity without suggesting a shorter way to express one value
      Given a string enum containing only "only"
      When I lint the document with style checks disabled
      Then the warnings omit "enum-to-const"

    @R15-59
    Scenario: Review the complete user document before sharing it
      Given a draft-07 object titled "User" with description "A user object" and no additional properties
      And the object declares the following fields
        | field | required | type    | constraint            |
        | id    | yes      | string  | uuid format           |
        | name  | yes      | string  | 1 to 100 characters   |
        | email | yes      | string  | email format          |
        | age   | no       | integer | 0 to 150 inclusive    |
      When I lint the document with both checks enabled
      Then the report contains no errors
