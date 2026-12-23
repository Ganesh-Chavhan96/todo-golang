@US-16 @todos
Feature: Create and view todos

  As a project member
  I want to add todos to the board
  So that the team can track work

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"

  @AC-16.1
  Scenario Outline: Owners and collaborators create todos
    When "<user>" creates a todo "Learn Go" in project "Launch"
    Then the request succeeds
    And todo "Learn Go" has status "pending"
    And todo "Learn Go" has creator "<user>"

    Examples:
      | user  |
      | alice |
      | bob   |

  @AC-16.2
  Scenario: A todo keeps all its fields
    When "alice" creates a todo in project "Launch" with:
      | title       | Learn Go             |
      | description | Read the tour        |
      | status      | in_progress          |
      | priority    | high                 |
      | due_date    | 2030-01-31T00:00:00Z |
      | assignee    | bob                  |
    Then the request succeeds
    When "alice" requests todo "Learn Go"
    Then the todo has:
      | title       | Learn Go             |
      | description | Read the tour        |
      | status      | in_progress          |
      | priority    | high                 |
      | due_date    | 2030-01-31T00:00:00Z |
      | assignee    | bob                  |

  @AC-16.3
  Scenario Outline: Reject invalid todo fields
    When "alice" creates a todo in project "Launch" with:
      | title   | Learn Go |
      | <field> | <value>  |
    Then the request fails with status 400 and error code "validation_failed"
    And the error details name the field "<field>"

    Examples:
      | field    | value   |
      | title    |         |
      | status   | blocked |
      | priority | urgent  |

  @AC-16.4
  Scenario: The assignee must be a project member
    Given "carol" is a registered user
    When "alice" creates a todo in project "Launch" with:
      | title    | Learn Go |
      | assignee | carol    |
    Then the request fails with status 400 and error code "validation_failed"
