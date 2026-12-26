@US-10 @projects @access
Feature: Keep projects hidden from non-members

  As a project member
  I want non-members to see nothing
  So that a project's existence isn't revealed

  Background:
    Given "alice" is logged in
    And "mallory" is logged in
    And "alice" has a project "Launch"
    And project "Launch" has a todo "Learn Go" in "pending"
    And todo "Learn Go" has the following subtasks:
      | title  |
      | syntax |

  @AC-10.1
  Scenario Outline: A non-member gets 404 for everything in a project
    When "mallory" <action>
    Then the request fails with status 404 and error code "not_found"

    Examples:
      | action                                                       |
      | requests project "Launch"                                    |
      | renames project "Launch" to "Mine" with description "Mine"   |
      | deletes project "Launch"                                     |
      | requests the members of project "Launch"                     |
      | requests the invitations of project "Launch"                 |
      | invites "mallory" to project "Launch"                        |
      | requests the board of project "Launch"                       |
      | creates a todo "Intrude" in project "Launch"                 |
      | requests todo "Learn Go"                                     |
      | renames todo "Learn Go" to "Hacked"                          |
      | moves todo "Learn Go" to "done"                              |
      | deletes todo "Learn Go"                                      |
      | requests the subtasks of todo "Learn Go"                     |
      | adds the subtask "intrude" to todo "Learn Go"                |
      | checks off the subtask "syntax"                              |
      | deletes the subtask "syntax"                                 |
      | requests the trash of project "Launch"                       |
    @s6
    Examples:
      | action                                                       |
      | requests the activity feed of project "Launch"               |

  @AC-10.2
  Scenario: A missing project looks the same as a hidden one
    When "mallory" requests a project that does not exist
    Then the request fails with status 404 and error code "not_found"

  @AC-10.3
  Scenario: A project is shared once a collaborator accepts
    Given "bob" is logged in
    And "bob" has a pending invitation to project "Launch"
    Then the project "Launch" is shown to "alice" as "private"
    When "bob" accepts the invitation to project "Launch"
    Then the project "Launch" is shown to "alice" as "shared"

  @AC-10.4
  Scenario: A project is private again when the last collaborator goes
    Given "bob" is a collaborator on project "Launch"
    When "alice" removes "bob" from project "Launch"
    Then the project "Launch" is shown to "alice" as "private"
