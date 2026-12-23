@US-21 @trash
Feature: Delete a todo to trash and view the trash

  As a project member
  I want deleted todos to go to trash
  So that mistakes can be undone

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"
    And project "Launch" has a todo "Learn Go" in "pending"

  @AC-21.1
  Scenario Outline: A deleted todo leaves the board and enters the trash
    When "<user>" deletes todo "Learn Go"
    Then the request succeeds
    And the board of project "Launch" does not contain "Learn Go"
    And the trash of project "Launch" contains "Learn Go" for "alice"

    Examples:
      | user  |
      | alice |
      | bob   |

  @AC-21.2
  Scenario: A collaborator can view the trash
    Given "alice" has deleted todo "Learn Go"
    When "bob" requests the trash of project "Launch"
    Then the request succeeds
    And the list contains exactly "Learn Go"

  @AC-21.3
  Scenario: The trash is paginated with a cursor
    Given project "Launch" has 30 todos in trash
    When "alice" requests the trash of project "Launch"
    Then the page contains 25 items
    When "alice" requests the next page
    Then the page contains 5 items
    And no item appears on more than one page
