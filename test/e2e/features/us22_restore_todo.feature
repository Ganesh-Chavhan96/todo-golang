@US-22 @trash
Feature: Restore or permanently delete a todo

  As a project owner
  I want to restore or permanently delete trashed todos
  So that I decide what is kept

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"
    And project "Launch" has a todo "Learn Go" in "in_progress"
    And "bob" has deleted todo "Learn Go"

  @AC-22.1
  Scenario: The owner restores a todo
    When "alice" restores todo "Learn Go"
    Then the request succeeds
    And todo "Learn Go" has status "in_progress"
    And the trash of project "Launch" is empty for "alice"

  @AC-22.2
  Scenario: The owner permanently deletes a todo
    When "alice" permanently deletes todo "Learn Go"
    Then the request succeeds
    And the trash of project "Launch" is empty for "alice"
    When "alice" restores todo "Learn Go"
    Then the request fails with status 404 and error code "not_found"

  @AC-22.3
  Scenario Outline: A collaborator can't restore or permanently delete
    When "bob" <action> todo "Learn Go"
    Then the request fails with status 403 and error code "forbidden"

    Examples:
      | action              |
      | restores            |
      | permanently deletes |

  @AC-22.4
  Scenario Outline: A non-member can't see trashed todos
    Given "mallory" is logged in
    When "mallory" <action> todo "Learn Go"
    Then the request fails with status 404 and error code "not_found"

    Examples:
      | action              |
      | restores            |
      | permanently deletes |
