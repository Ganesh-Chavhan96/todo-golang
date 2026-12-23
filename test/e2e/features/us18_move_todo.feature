@US-18 @todos
Feature: Move and reorder todos on the board

  As a project member
  I want to move todos between and within columns
  So that the board shows progress and order

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"
    And project "Launch" has the following todos:
      | title | status      |
      | A     | pending     |
      | B     | pending     |
      | C     | pending     |
      | D     | in_progress |

  @AC-18.1
  Scenario Outline: Move a todo to another column
    When "bob" moves todo "A" to "<status>"
    Then the request succeeds
    And todo "A" has status "<status>"

    Examples:
      | status      |
      | in_progress |
      | done        |

  @AC-18.2
  Scenario: Place a todo before another
    When "alice" moves todo "C" before todo "A"
    Then the request succeeds
    And the "pending" column of project "Launch" is in the order "C, A, B"

  @AC-18.3
  Scenario: Place a todo after another in a different column
    When "alice" moves todo "A" after todo "D"
    Then the request succeeds
    And the "in_progress" column of project "Launch" is in the order "D, A"

  @AC-18.4
  Scenario: Order survives many moves into the same gap
    When "alice" moves todos "B" and "C" alternately after todo "A" 30 times
    Then every request succeeds
    And the "pending" column of project "Launch" is in the order "A, C, B"

  @AC-18.5
  Scenario: A column can't be invented
    When "alice" moves todo "A" to "blocked"
    Then the request fails with status 400 and error code "validation_failed"

  @AC-18.6
  Scenario: A move makes an earlier version stale
    Given "alice" has read todo "A"
    And "bob" has moved todo "A" to "done"
    When "alice" updates the todo with the version they read
    Then the request fails with status 409 and error code "conflict"
    And todo "A" has status "done"
