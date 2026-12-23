@US-23 @trash
Feature: Restore or permanently delete a project

  As a project owner
  I want to recover or remove a deleted project
  So that deleting it is not a one-way mistake

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"
    And project "Launch" has the following todos:
      | title | status  |
      | Kept  | pending |
      | Gone  | pending |
    And "alice" has deleted todo "Gone"
    And "alice" has deleted project "Launch"

  @AC-23.1
  Scenario: Restoring a project brings back the todos trashed with it
    When "alice" restores project "Launch"
    Then the request succeeds
    And the board of project "Launch" contains "Kept"
    And the board of project "Launch" does not contain "Gone"
    And the trash of project "Launch" contains "Gone" for "alice"
    And "bob" has the role "collaborator" on project "Launch"

  @AC-23.2
  Scenario: Permanently deleting a project removes it
    When "alice" permanently deletes project "Launch"
    Then the request succeeds
    And the project trash of "alice" does not contain "Launch"
    When "alice" restores project "Launch"
    Then the request fails with status 404 and error code "not_found"

  @AC-23.3
  Scenario Outline: A collaborator can't restore or permanently delete the project
    When "bob" <action> project "Launch"
    Then the request fails with status 403 and error code "forbidden"

    Examples:
      | action              |
      | restores            |
      | permanently deletes |

  @AC-23.4
  Scenario Outline: A non-member can't see a trashed project
    Given "mallory" is logged in
    When "mallory" <action> project "Launch"
    Then the request fails with status 404 and error code "not_found"

    Examples:
      | action              |
      | restores            |
      | permanently deletes |

  @AC-23.5
  Scenario: The project trash is paginated with a cursor
    Given "alice" has 29 more projects in trash
    When "alice" requests the project trash
    Then the page contains 25 items
    When "alice" requests the next page
    Then the page contains 5 items
    And no item appears on more than one page
