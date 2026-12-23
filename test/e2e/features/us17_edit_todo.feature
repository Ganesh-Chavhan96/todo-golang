@US-17 @todos
Feature: Edit a todo safely

  As a project member
  I want edits to carry the version I read
  So that I don't overwrite someone else's change

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"
    And project "Launch" has a todo "Learn Go" in "pending"

  @AC-17.1
  Scenario: A collaborator edits a todo
    When "bob" renames todo "Learn Go" to "Learn Go well"
    Then the request succeeds
    And the version of todo "Learn Go well" has increased

  @AC-17.2
  Scenario: A stale version is a conflict
    Given "alice" has read todo "Learn Go"
    And "bob" has renamed todo "Learn Go" to "Learn Go well"
    When "alice" updates the todo with the version they read
    Then the request fails with status 409 and error code "conflict"
    And the todo is still named "Learn Go well"

  @AC-17.3 @concurrency
  Scenario: Only one of two concurrent edits wins
    Given "alice" has read todo "Learn Go"
    And "bob" has read todo "Learn Go"
    When "alice" and "bob" update the todo at the same time with the versions they read
    Then exactly one request succeeds
    And exactly one request fails with status 409 and error code "conflict"

  @AC-17.4
  Scenario: The assignee of an edited todo must be a member
    Given "carol" is a registered user
    When "alice" assigns todo "Learn Go" to "carol"
    Then the request fails with status 400 and error code "validation_failed"
