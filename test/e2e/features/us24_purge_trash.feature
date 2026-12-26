@US-24 @trash @time-control @service-level
Feature: Purge old trash

  As a project owner
  I want trash older than 30 days to be purged
  So that deleted data doesn't stay forever

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And project "Launch" has a todo "Learn Go" in "pending"

  @AC-24.1
  Scenario Outline: A trashed todo is purged only after 30 days
    Given "alice" has deleted todo "Learn Go"
    And <days> days have passed
    When the trash purge runs
    And "alice" logs in
    Then the trash of project "Launch" <result> "Learn Go" for "alice"

    Examples:
      | days | result           |
      | 29   | contains         |
      | 31   | does not contain |

  @AC-24.2
  Scenario: A trashed project is purged after 30 days
    Given "alice" has deleted project "Launch"
    And 31 days have passed
    When the trash purge runs
    And "alice" logs in
    Then the project trash of "alice" does not contain "Launch"
