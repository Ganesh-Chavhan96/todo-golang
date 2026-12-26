@US-11 @invitations
Feature: Invite a collaborator

  As a project owner
  I want to invite a registered user by email or username
  So that we can work on the project together

  Background:
    Given "alice" is logged in
    And "bob" is logged in
    And "alice" has a project "Launch"

  @AC-11.1
  Scenario Outline: Invite by email or username
    When "alice" invites "<identifier>" to project "Launch"
    Then the request succeeds
    And the invitation inbox of "bob" contains project "Launch"

    Examples:
      | identifier      |
      | bob@example.com |
      | bob             |

  @AC-11.2
  Scenario: Only registered users can be invited
    When "alice" invites "nobody@example.com" to project "Launch"
    Then the request fails with status 400 and error code "validation_failed"

  @AC-11.3
  Scenario: A second pending invitation is a conflict
    Given "bob" has a pending invitation to project "Launch"
    When "alice" invites "bob" to project "Launch"
    Then the request fails with status 409 and error code "conflict"

  @AC-11.4
  Scenario: An existing member can't be invited again
    Given "bob" is a collaborator on project "Launch"
    When "alice" invites "bob" to project "Launch"
    Then the request fails with status 409 and error code "conflict"

  @AC-11.5
  Scenario: A collaborator can't invite
    Given "bob" is a collaborator on project "Launch"
    And "carol" is a registered user
    When "bob" invites "carol" to project "Launch"
    Then the request fails with status 403 and error code "forbidden"

  @AC-11.6 @time-control @service-level
  Scenario: A user can be invited again after an invitation expires
    Given "bob" has a pending invitation to project "Launch"
    And 8 days have passed
    When "alice" logs in
    And "alice" invites "bob" to project "Launch"
    Then the request succeeds
