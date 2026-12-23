@US-08 @projects
Feature: Rename and describe a project

  As a project owner
  I want to change the project's name and description
  So that they stay accurate

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"

  @AC-08.1
  Scenario: The owner renames and describes the project
    When "alice" renames project "Launch" to "Launch v2" with description "Second attempt"
    Then the request succeeds
    And "alice" sees project "Launch v2" with description "Second attempt"

  @AC-08.2
  Scenario: A collaborator can't rename the project
    Given "bob" is a collaborator on project "Launch"
    When "bob" renames project "Launch" to "Bob's launch" with description "Mine now"
    Then the request fails with status 403 and error code "forbidden"
