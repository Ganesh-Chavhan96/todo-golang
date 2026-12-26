@US-25 @activity
Feature: See project activity

  As a project member
  I want a feed of what happened in the project
  So that I can follow changes

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"
    And "carol" is a registered user

  @AC-25.1
  Scenario: Changes appear in the feed, newest first
    Given "bob" has created a todo "Learn Go" in project "Launch"
    And "bob" has moved todo "Learn Go" to "done"
    When "alice" requests the activity feed of project "Launch"
    Then the request succeeds
    And the feed eventually lists these events newest first:
      | type        | actor |
      | TodoMoved   | bob   |
      | TodoCreated | bob   |

  @AC-25.2
  Scenario Outline: Each kind of change is recorded
    When <change>
    Then the request returns status <status>
    And the newest event "alice" sees in project "Launch" becomes "<type>" with "<field>" "<value>"

    Examples:
      | change                                                              | status | type           | field       | value    |
      | "alice" renames project "Launch" to "Launch" with description "New" | 200    | ProjectUpdated | description | New      |
      | "alice" invites "carol@example.com" to project "Launch"             | 201    | MemberInvited  | invitee_id  | carol    |
      | "bob" leaves project "Launch"                                       | 204    | MemberLeft     | user_id     | bob      |
      | "alice" removes "bob" from project "Launch"                         | 204    | MemberRemoved  | user_id     | bob      |
      | "bob" creates a todo "Learn Go" in project "Launch"                 | 201    | TodoCreated    | title       | Learn Go |

  @AC-25.3
  Scenario: A collaborator can view the feed
    When "bob" requests the activity feed of project "Launch"
    Then the request succeeds

  @AC-25.4
  Scenario: The feed is paginated with a cursor
    Given project "Launch" has 30 more todos
    And the activity feed of project "Launch" has caught up
    When "alice" requests the activity feed of project "Launch"
    Then the page contains 25 items
    When "alice" requests the next page
    Then the request succeeds
    And no item appears on more than one page
