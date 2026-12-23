@US-15 @members
Feature: Leave a project

  As a collaborator
  I want to leave a project
  So that it no longer appears in my list

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"

  @AC-15.1
  Scenario: A collaborator leaves
    Given "bob" is a collaborator on project "Launch"
    When "bob" leaves project "Launch"
    Then the request succeeds
    When "bob" requests project "Launch"
    Then the request fails with status 404 and error code "not_found"
    And the project "Launch" is shown to "alice" as "private"

  @AC-15.2
  Scenario: The owner can't leave
    When "alice" leaves project "Launch"
    Then the request is rejected
    And "alice" has the role "owner" on project "Launch"
