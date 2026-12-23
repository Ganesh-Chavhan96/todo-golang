@US-07 @projects
Feature: Create and view projects

  As a user
  I want to create projects and see my project list
  So that I can organise my todos

  Background:
    Given "alice" is logged in

  @AC-07.1
  Scenario: A new project is private and owned by its creator
    When "alice" creates a project "Launch" with description "Launch tasks"
    Then the request succeeds
    And the project "Launch" is shown to "alice" as "private"
    And "alice" has the role "owner" on project "Launch"

  @AC-07.2
  Scenario: A project needs a name
    When "alice" creates a project "" with description "No name"
    Then the request fails with status 400 and error code "validation_failed"

  @AC-07.3
  Scenario: The project list holds only my projects and shared projects
    Given "bob" is logged in
    And "alice" has a project "Launch"
    And "bob" has a project "Secret"
    And "bob" has a project "Team"
    And "alice" is a collaborator on project "Team"
    When "alice" requests the project list
    Then the request succeeds
    And the list contains exactly "Launch, Team"

  @AC-07.4
  Scenario: The project list is paginated with a cursor
    Given "alice" has 30 projects
    When "alice" requests the project list
    Then the page contains 25 items
    And the response contains a next cursor
    When "alice" requests the next page
    Then the page contains 5 items
    And no item appears on more than one page
