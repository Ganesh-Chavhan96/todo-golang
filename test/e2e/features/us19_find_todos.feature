@US-19 @todos @pagination
Feature: Find todos

  As a project member
  I want to filter, search, sort and page through todos
  So that I can find what matters

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And "bob" is a collaborator on project "Launch"
    And project "Launch" has the following todos:
      | title       | status      | priority | assignee | due_date             |
      | Write docs  | pending     | low      | alice    |                      |
      | Fix bug     | in_progress | high     | bob      | 2020-01-01T00:00:00Z |
      | Ship it     | pending     | high     | alice    | 2030-01-01T00:00:00Z |
      | Old release | done        | medium   | alice    | 2019-01-01T00:00:00Z |

  @AC-19.1
  Scenario Outline: Filter and search todos
    When "alice" lists todos of project "Launch" with "<query>"
    Then the request succeeds
    And the list contains exactly "<titles>"

    Examples:
      | query              | titles              |
      | status=pending     | Write docs, Ship it |
      | priority=high      | Fix bug, Ship it    |
      | assignee={bob}     | Fix bug             |
      | overdue=true       | Fix bug             |
      | q=docs             | Write docs          |

  @AC-19.2
  Scenario: Todos without a due date sort last
    When "alice" lists todos of project "Launch" with "sort=due_date"
    Then the request succeeds
    And the list is in the order "Old release, Fix bug, Ship it, Write docs"

  @AC-19.3
  Scenario: Pages have no duplicates or gaps
    Given project "Launch" has 57 more todos
    When "alice" reads every page of todos of project "Launch" with "limit=10"
    Then 61 distinct items are returned
    And no item appears on more than one page

  @AC-19.4
  Scenario: A page size above 100 is rejected
    When "alice" lists todos of project "Launch" with "limit=500"
    Then the request fails with status 400 and error code "validation_failed"
    And the error details name the field "limit"

  @AC-19.5
  Scenario Outline: A cursor is bound to its filter and sort
    Given project "Launch" has 30 more todos
    And "alice" has a next cursor for todos of project "Launch" with "sort=due_date"
    When "alice" lists todos of project "Launch" with "<query>" and that cursor
    Then the request fails with status 400 and error code "invalid_cursor"

    Examples:
      | query                        |
      | sort=due_date&status=pending |
      | sort=created_at              |

  @AC-19.6
  Scenario: A tampered cursor is rejected
    Given project "Launch" has 30 more todos
    And "alice" has a next cursor for todos of project "Launch" with "sort=due_date"
    When "alice" lists todos of project "Launch" with "sort=due_date" and a tampered cursor
    Then the request fails with status 400 and error code "invalid_cursor"

  @AC-19.7 @concurrency
  Scenario: Concurrent inserts don't duplicate or skip existing todos
    Given project "Launch" has 57 more todos
    When "alice" reads every page of todos of project "Launch" while "bob" creates 20 todos
    Then every todo that existed before reading is returned exactly once
