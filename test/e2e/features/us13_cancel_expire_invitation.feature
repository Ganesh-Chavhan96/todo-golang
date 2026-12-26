@US-13 @invitations
Feature: Cancel and expire invitations

  As a project owner
  I want pending invitations to be cancellable and to expire
  So that old invitations can't be used

  Background:
    Given "alice" is logged in
    And "bob" is logged in
    And "alice" has a project "Launch"
    And "bob" has a pending invitation to project "Launch"

  @AC-13.1
  Scenario: The owner sees the invitations of a project
    When "alice" requests the invitations of project "Launch"
    Then the request succeeds
    And the list contains exactly "bob"

  @AC-13.2
  Scenario: A cancelled invitation can't be accepted
    When "alice" cancels the invitation for "bob" to project "Launch"
    Then the request succeeds
    When "bob" accepts the invitation to project "Launch"
    Then the request fails with status 409 and error code "conflict"
    And "bob" is not a member of project "Launch"

  @AC-13.3 @time-control @service-level
  Scenario: An invitation can't be accepted after 7 days
    Given 8 days have passed
    When "bob" logs in
    And "bob" accepts the invitation to project "Launch"
    Then the request fails with status 409 and error code "conflict"
    And "bob" is not a member of project "Launch"

  @AC-13.4
  Scenario: A collaborator can't cancel an invitation
    Given "carol" is a collaborator on project "Launch"
    When "carol" cancels the invitation for "bob" to project "Launch"
    Then the request fails with status 403 and error code "forbidden"

  @AC-13.5 @pagination
  Scenario: The project's invitation list is paginated with a cursor
    Given "carol" has a pending invitation to project "Launch"
    When "alice" lists invitations of project "Launch" with "limit=1"
    Then the page contains 1 items
    When "alice" requests the next page
    Then the page contains 1 items
    And no item appears on more than one page

  @AC-13.6
  Scenario: A collaborator can't list invitations
    Given "carol" is a collaborator on project "Launch"
    When "carol" requests the invitations of project "Launch"
    Then the request fails with status 403 and error code "forbidden"
