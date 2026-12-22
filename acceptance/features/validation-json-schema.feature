@regression @bridge
Feature: Review JSON Schema lint findings
  These inherited checks use the native test bridge and its rule metadata.
  They exercise the linter directly and provide no CLI coverage.

  @R15-01
  Scenario: List the available rules
    Given the JSON Schema rule registry
    When I request the list of rule IDs
    Then there are more than 15 registered IDs

  @R15-02
  Scenario: Look up descriptions by rule ID
    Given the JSON Schema rule registry
    When I look up each rule by its ID
    Then each description is nonempty and equals the registered description

  @R15-03
  Scenario: Check every registered severity
    Given the JSON Schema rule registry
    When I inspect the severity of each entry
    Then each severity is either "error" or "warning"

  @R15-04
  Scenario: Identify a missing dialect at the root
    Given an object schema declares a string name without a root $schema
    When I apply the JSON Schema lint rules
    Then "missing-schema" is a warning at "/"

  @R15-05
  Scenario: Recognize the declared dialect
    Given a string schema declares draft 2020-12 at its root
    When I apply the JSON Schema lint rules
    Then no "missing-schema" finding appears

  @R15-06
  Scenario: Locate a misplaced dialect declaration
    Given a draft 2020-12 object repeats $schema on its nested property without $id
    When I apply the JSON Schema lint rules
    Then a "schema-not-at-root" finding has a path containing "nested"

  @R15-07
  Scenario: Allow a nested schema resource with its own identifier
    Given the nested property declares draft 2020-12 and its own $id
    When I apply the JSON Schema lint rules
    Then no "schema-not-at-root" finding appears

  @R15-08
  Scenario: Warn about an untitled schema
    Given a draft 2020-12 string schema has no title
    When I apply the JSON Schema lint rules
    Then "missing-title" is a warning

  @R15-09
  Scenario: Recognize a supplied title
    Given a draft 2020-12 string schema is titled "My Schema"
    When I apply the JSON Schema lint rules
    Then no "missing-title" finding appears

  @R15-10
  Scenario: Find a missing description
    Given a draft 2020-12 string schema has no description
    When I apply the JSON Schema lint rules
    Then a "missing-description" finding appears

  @R15-11
  Scenario: Recognize a supplied description
    Given a draft 2020-12 string schema describes "A string value"
    When I apply the JSON Schema lint rules
    Then no "missing-description" finding appears

  @R15-12
  Scenario: Suggest a constant for one choice
    Given a string enumeration permits only "only-value"
    When I apply the JSON Schema lint rules
    Then an "enum-to-const" finding mentions "const"

  @R15-13
  Scenario: Keep multiple enum choices
    Given a string enumeration permits a, b and c
    When I apply the JSON Schema lint rules
    Then no "enum-to-const" finding appears

  @R15-14
  Scenario: Flag a redundant type for an all-string enumeration
    Given the declared type is string and the allowed values are a, b and c
    When I apply the JSON Schema lint rules
    Then an "enum-with-type" finding mentions "redundant"

  @R15-15
  Scenario: Recognize redundant types in a mixed enumeration
    Given an enumeration contains "a", 1, "b" and 2 and declares both string and number
    When I apply the JSON Schema lint rules
    Then an "enum-with-type" finding appears

  @R15-16
  Scenario: Flag a redundant string type for a constant
    Given a string schema fixes its value to "fixed-value"
    When I apply the JSON Schema lint rules
    Then a "const-with-type" finding mentions "redundant"

  @R15-17
  Scenario: Allow a broader type declaration beside a constant
    Given a schema permits string or null and fixes its value to "fixed-value"
    When I apply the JSON Schema lint rules
    Then no "const-with-type" finding appears

  @R15-18
  Scenario: Identify a conditional without a consequence
    Given an object tests whether its type property equals "a" without then or else
    When I apply the JSON Schema lint rules
    Then an "if-without-then-else" finding mentions "no effect"

  @R15-19
  Scenario: Accept a condition with only a then branch
    Given an object requires extra when its type property equals "a"
    When I apply the JSON Schema lint rules
    Then no "if-without-then-else" finding appears

  @R15-20
  Scenario: Accept a condition with only an else branch
    Given an object requires other in the else branch of an if condition
    When I apply the JSON Schema lint rules
    Then no "if-without-then-else" finding appears

  @R15-21
  Scenario: Find an orphan then branch
    Given an object uses then to require extra without an if condition
    When I apply the JSON Schema lint rules
    Then a "then-else-without-if" finding mentions "then"

  @R15-22
  Scenario: Find an orphan else branch
    Given an object uses else to require other without an if condition
    When I apply the JSON Schema lint rules
    Then a "then-else-without-if" finding mentions "else"

  @R15-23
  Scenario: Explain ignored additional items
    Given an array uses one string schema for items and a number schema for additionalItems
    When I apply the JSON Schema lint rules
    Then an "additional-items-redundant" finding mentions "ignored"

  @R15-24
  Scenario: Allow additional items after a tuple
    Given an array accepts a string and a number as its tuple followed by booleans
    When I apply the JSON Schema lint rules
    Then no "additional-items-redundant" finding appears

  @R15-25
  Scenario: Require a pattern to count minimum matches
    Given an array sets minContains to 2 without contains
    When I apply the JSON Schema lint rules
    Then a "contains-required" finding mentions "minContains"

  @R15-26
  Scenario: Require a pattern to count maximum matches
    Given an array sets maxContains to 5 without contains
    When I apply the JSON Schema lint rules
    Then a "contains-required" finding mentions "maxContains"

  @R15-27
  Scenario: Count strings matched by contains
    Given an array requires between 2 and 5 matches for a string schema using contains
    When I apply the JSON Schema lint rules
    Then no "contains-required" finding appears

  @R15-28
  Scenario: Identify a string constraint on a number
    Given a number schema sets minLength to 5
    When I apply the JSON Schema lint rules
    Then a "type-incompatible-keywords" finding mentions both "minLength" and "string"

  @R15-29
  Scenario: Identify an array constraint on an object
    Given an object schema sets minItems to 1
    When I apply the JSON Schema lint rules
    Then a "type-incompatible-keywords" finding mentions both "minItems" and "array"

  @R15-30
  Scenario: Identify a numeric constraint on a string
    Given a string schema sets minimum to 0
    When I apply the JSON Schema lint rules
    Then a "type-incompatible-keywords" finding mentions "minimum"

  @R15-31
  Scenario: Apply length and pattern constraints to strings
    Given a string must contain 1 to 100 lowercase letters
    When I apply the JSON Schema lint rules
    Then no "type-incompatible-keywords" finding appears

  @R15-32
  Scenario: Allow separate constraints for two types
    Given a string or number schema requires minLength 1 and minimum 0
    When I apply the JSON Schema lint rules
    Then no "type-incompatible-keywords" finding appears

  @R15-33
  Scenario: Reject inverted numeric bounds
    Given a number has minimum 100 and maximum 10
    When I apply the JSON Schema lint rules
    Then "invalid-numeric-range" is an error mentioning "maximum" and "minimum"

  @R15-34
  Scenario: Allow an inclusive numeric interval
    Given a number has minimum 0 and maximum 100
    When I apply the JSON Schema lint rules
    Then no "invalid-numeric-range" finding appears

  @R15-35
  Scenario: Reject an empty exclusive interval
    Given a number has exclusiveMinimum and exclusiveMaximum both equal to 10
    When I apply the JSON Schema lint rules
    Then an "invalid-numeric-range" finding mentions "exclusiveMaximum"

  @R15-36
  Scenario: Reject incompatible length limits
    Given a string has minLength 10 and maxLength 5
    When I apply the JSON Schema lint rules
    Then "invalid-length-range" is an error

  @R15-37
  Scenario: Reject incompatible array limits
    Given an array has minItems 10 and maxItems 5
    When I apply the JSON Schema lint rules
    Then "invalid-items-range" is an error

  @R15-38
  Scenario: Reject incompatible property limits
    Given an object has minProperties 10 and maxProperties 5
    When I apply the JSON Schema lint rules
    Then "invalid-properties-range" is an error

  @R15-39
  Scenario: Name an unrecognized string format
    Given a string declares "custom-format"
    When I apply the JSON Schema lint rules
    Then an "unknown-format" finding mentions "custom-format"

  @R15-40
  Scenario: Recognize standard formats
    Given string schemas use date-time, date, time, email, uri, uuid, ipv4, ipv6, hostname and regex
    When I apply the JSON Schema lint rules
    Then none of those ten schemas has an "unknown-format" finding

  @R15-41
  Scenario: Reject an empty list of alternatives
    Given a string schema has an empty enum
    When I apply the JSON Schema lint rules
    Then "empty-enum" is an error mentioning "never validate"

  @R15-42
  Scenario: Warn about an empty required list
    Given an object defines name but its required list is empty
    When I apply the JSON Schema lint rules
    Then "empty-required" is a warning

  @R15-43
  Scenario: Reject an empty anyOf
    Given anyOf is an empty array
    When I apply the JSON Schema lint rules
    Then "empty-allof-anyof-oneof" is an error

  @R15-44
  Scenario: Reject an empty oneOf
    Given oneOf is an empty array
    When I apply the JSON Schema lint rules
    Then "empty-allof-anyof-oneof" is an error

  @R15-45
  Scenario: Warn about an empty allOf
    Given allOf is an empty array
    When I apply the JSON Schema lint rules
    Then "empty-allof-anyof-oneof" is a warning

  @R15-46
  Scenario: Identify an undefined required field
    Given an object defines only name but requires both name and email
    When I apply the JSON Schema lint rules
    Then a "required-undefined-property" finding mentions "email"

  @R15-47
  Scenario: Allow requirements for declared properties
    Given an object defines and requires both name and email
    When I apply the JSON Schema lint rules
    Then no "required-undefined-property" finding appears

  @R15-48
  Scenario: Identify duplicate requirements
    Given an object defines name and lists it twice in required
    When I apply the JSON Schema lint rules
    Then a "duplicate-required" finding mentions "name"

  @R15-49
  Scenario: Allow distinct requirements
    Given an object requires name and email exactly once each
    When I apply the JSON Schema lint rules
    Then no "duplicate-required" finding appears

  @R15-50
  Scenario: Locate a numeric range inside a nested property
    Given nested.value has minimum 100 and maximum 10
    When I apply the JSON Schema lint rules
    Then an "invalid-numeric-range" path contains both "nested" and "value"

  @R15-51
  Scenario: Locate a single-choice enumeration inside array items
    Given the array items are strings with "only" as their sole allowed value
    When I apply the JSON Schema lint rules
    Then an "enum-to-const" path contains "items"

  @R15-52
  Scenario: Locate a length error inside an anyOf branch
    Given anyOf permits a number or a string with minLength 10 and maxLength 5
    When I apply the JSON Schema lint rules
    Then an "invalid-length-range" path contains "anyOf"

  @R15-53
  Scenario: Locate an invalid array definition
    Given the root refers to BadDef in $defs with minItems 10 and maxItems 5
    When I apply the JSON Schema lint rules
    Then an "invalid-items-range" path contains "$defs"

  @R15-54
  Scenario: Run one selected rule
    Given a string schema permits only "only" with minLength 10 and maxLength 5
    When I enable only the enum-to-const rule and check the schema
    Then exactly one finding appears and its rule is "enum-to-const"

  @R15-55
  Scenario: Suppress two rules
    Given a string schema permits only "only"
    When I disable enum-to-const and enum-with-type and check the schema
    Then neither disabled rule appears among the findings

  @R15-56
  Scenario: Combine schema validation and style checks
    Given a schema declares the invalid type "objekt" and an enumeration containing only "only"
    When I lint the schema object with both checks enabled
    Then the result has at least one error and at least one warning

  @R15-57
  Scenario: Skip schema validation
    Given a schema declares the invalid type "objekt"
    When I lint the schema object with skipMetaValidation enabled
    Then no error has a rule ID starting with "meta:"

  @R15-58
  Scenario: Skip style checks
    Given a string schema permits only "only"
    When I lint the schema object with skipStyleRules enabled
    Then the warnings contain no "enum-to-const" finding

  @R15-59
  Scenario: Accept a valid User schema
    Given a documented draft-07 User requires a UUID, a bounded name and an email, permits ages 0 through 150 and forbids extra properties
    When I lint the schema object with both checks enabled
    Then the result has zero errors
