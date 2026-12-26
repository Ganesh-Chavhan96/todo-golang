@US-25 @activity @s6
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
    Then the activity feed of project "Launch" eventually shows "alice" a "<type>" event

    Examples:
      | change                                                       | type           |
      | "alice" renames project "Launch" to "Launch" with description "New" | ProjectUpdated |
      | "alice" invites "carol@example.com" to project "Launch"      | MemberInvited  |
      | "bob" leaves project "Launch"                                | MemberLeft     |
      | "alice" removes "bob" from project "Launch"                  | MemberRemoved  |
      | "bob" creates a todo "Learn Go" in project "Launch"          | TodoCreated    |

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
