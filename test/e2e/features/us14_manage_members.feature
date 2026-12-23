@US-14 @members
Feature: List and remove members

  As a project owner
  I want to see and remove members
  So that I control who has access

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"

  @AC-14.1
  Scenario: The owner lists members
    When "alice" requests the members of project "Launch"
    Then the request succeeds
    And the list contains exactly "alice, bob"

  @AC-14.2
  Scenario: A removed collaborator loses access at once
    When "alice" removes "bob" from project "Launch"
    Then the request succeeds
    When "bob" requests project "Launch"
    Then the request fails with status 404 and error code "not_found"

  @AC-14.3
  Scenario: A collaborator can't remove members
    Given "carol" is a collaborator on project "Launch"
    When "bob" removes "carol" from project "Launch"
    Then the request fails with status 403 and error code "forbidden"

  @AC-14.4 @pagination
  Scenario: The member list is paginated with a cursor
    When "alice" lists members of project "Launch" with "limit=1"
    Then the page contains 1 items
    When "alice" requests the next page
    Then the page contains 1 items
    And no item appears on more than one page

  @AC-14.5
  Scenario: Removing a collaborator unassigns their todos
    Given project "Launch" has the following todos:
      | title    | status  | assignee |
      | Learn Go | pending | bob      |
    And "alice" has read todo "Learn Go"
    When "alice" removes "bob" from project "Launch"
    Then the request succeeds
    When "alice" requests todo "Learn Go"
    Then the todo has:
      | assignee |  |
    And the version of todo "Learn Go" has increased

  @AC-14.6
  Scenario: A collaborator lists members
    When "bob" requests the members of project "Launch"
    Then the request succeeds
    And the list contains exactly "alice, bob"

  @AC-14.7
  Scenario: The owner can't be removed
    When "alice" removes "alice" from project "Launch"
    Then the request fails with status 409 and error code "conflict"
    And "alice" has the role "owner" on project "Launch"
