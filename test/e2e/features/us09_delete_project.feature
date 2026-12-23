@US-09 @projects
Feature: Delete a project

  As a project owner
  I want to delete a project
  So that it leaves my list but can still be recovered

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And project "Launch" has a todo "Learn Go" in "pending"

  @AC-09.1
  Scenario: Deleting moves the project and its todos to trash
    When "alice" deletes project "Launch"
    Then the request succeeds
    And the project trash of "alice" contains "Launch"
    When "alice" requests project "Launch"
    Then the request fails with status 404 and error code "not_found"
    When "alice" requests todo "Learn Go"
    Then the request fails with status 404 and error code "not_found"

  @AC-09.2
  Scenario: A collaborator can't delete the project
    Given "bob" is a collaborator on project "Launch"
    When "bob" deletes project "Launch"
    Then the request fails with status 403 and error code "forbidden"

  @AC-09.3
  Scenario: Deleting a project cancels its pending invitations for good
    Given "bob" is logged in
    And "bob" has a pending invitation to project "Launch"
    When "alice" deletes project "Launch"
    And "alice" restores project "Launch"
    Then the request succeeds
    When "bob" accepts the invitation to project "Launch"
    Then the request fails with status 409 and error code "conflict"
    And "bob" is not a member of project "Launch"
