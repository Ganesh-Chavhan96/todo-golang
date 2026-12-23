@US-12 @invitations
Feature: Respond to invitations

  As an invited user
  I want to see my invitations and accept or decline them
  So that I choose which projects I join

  Background:
    Given "alice" is logged in
    And "bob" is logged in
    And "alice" has a project "Launch"
    And "bob" has a pending invitation to project "Launch"

  @AC-12.1
  Scenario: See an invitation in the inbox
    When "bob" requests their invitation inbox
    Then the request succeeds
    And the invitation inbox of "bob" contains project "Launch"

  @AC-12.2
  Scenario: Accept an invitation
    When "bob" accepts the invitation to project "Launch"
    Then the request succeeds
    And "bob" has the role "collaborator" on project "Launch"

  @AC-12.3
  Scenario: Decline an invitation
    When "bob" declines the invitation to project "Launch"
    Then the request succeeds
    When "bob" requests project "Launch"
    Then the request fails with status 404 and error code "not_found"

  @AC-12.4
  Scenario: Only the invitee can answer an invitation
    Given "mallory" is logged in
    When "mallory" accepts the invitation to project "Launch"
    Then the request fails with status 404 and error code "not_found"

  @AC-12.5
  Scenario: A pending invitee can't see the project yet
    When "bob" requests project "Launch"
    Then the request fails with status 404 and error code "not_found"

  @AC-12.6
  Scenario: The inbox is paginated with a cursor
    Given "bob" has 29 more pending invitations
    When "bob" requests their invitation inbox
    Then the page contains 25 items
    When "bob" requests the next page
    Then the page contains 5 items
    And no item appears on more than one page
