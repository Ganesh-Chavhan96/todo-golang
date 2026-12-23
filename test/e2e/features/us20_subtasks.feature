@US-20 @subtasks
Feature: Break a todo into subtasks

  As a project member
  I want an ordered checklist on each todo
  So that I can track its steps

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"
    And project "Launch" has a todo "Learn Go" in "pending"
    And todo "Learn Go" has the following subtasks:
      | title      |
      | syntax     |
      | goroutines |
      | channels   |

  @AC-20.1
  Scenario: Add a subtask at the end
    When "bob" adds the subtask "testing" to todo "Learn Go"
    Then the request succeeds
    And the subtasks of todo "Learn Go" are in the order "syntax, goroutines, channels, testing"

  @AC-20.2
  Scenario: Checking off a subtask updates progress
    When "bob" checks off the subtask "syntax"
    Then the request succeeds
    And todo "Learn Go" shows progress 1 of 3
    When "bob" unchecks the subtask "syntax"
    Then todo "Learn Go" shows progress 0 of 3

  @AC-20.3
  Scenario: Rename a subtask
    When "alice" renames the subtask "syntax" to "basics"
    Then the request succeeds
    And the subtasks of todo "Learn Go" are in the order "basics, goroutines, channels"

  @AC-20.4
  Scenario Outline: Reorder subtasks
    When "alice" moves the subtask "channels" <position> the subtask "<other>"
    Then the request succeeds
    And the subtasks of todo "Learn Go" are in the order "<order>"

    Examples:
      | position | other      | order                        |
      | before   | syntax     | channels, syntax, goroutines |
      | after    | syntax     | syntax, channels, goroutines |

  @AC-20.5
  Scenario: Deleting a subtask is permanent
    When "bob" deletes the subtask "goroutines"
    Then the request succeeds
    And the subtasks of todo "Learn Go" are in the order "syntax, channels"
    And the trash of project "Launch" is empty for "alice"

  @AC-20.6
  Scenario: A subtask needs a title
    When "alice" adds the subtask "" to todo "Learn Go"
    Then the request fails with status 400 and error code "validation_failed"

  @AC-20.7 @pagination
  Scenario: The subtask list is paginated with a cursor
    When "alice" lists subtasks of todo "Learn Go" with "limit=2"
    Then the page contains 2 items
    When "alice" requests the next page
    Then the page contains 1 items
    And no item appears on more than one page

  @AC-20.8
  Scenario Outline: A subtask change keeps the todo's version
    Given "alice" has read todo "Learn Go"
    When "bob" <change>
    Then the request succeeds
    When "alice" updates the todo with the version they read
    Then the request succeeds

    Examples:
      | change                                                   |
      | adds the subtask "testing" to todo "Learn Go"            |
      | checks off the subtask "syntax"                          |
      | renames the subtask "syntax" to "basics"                 |
      | moves the subtask "channels" before the subtask "syntax" |
      | deletes the subtask "goroutines"                         |
