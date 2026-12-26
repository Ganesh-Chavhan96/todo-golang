@S8 @platform
Feature: Operate the running services
  As an operator
  I want health checks, metrics and safe concurrent writes
  So that I can trust the running system

  Scenario Outline: Each service reports its health
    When a visitor requests "<path>" of the <service> service
    Then the request succeeds

    Examples:
      | service | path    |
      | auth    | /healthz |
      | auth    | /readyz  |
      | todo    | /healthz |
      | todo    | /readyz  |

  Scenario Outline: A revoked token is rejected by the running todo service and shows in the metrics
    Given "alice" is logged in
    When "alice" requests the project list
    Then the request succeeds
    Given "alice" has logged out
    When "alice" requests the project list
    Then the request fails with status 401 and error code "unauthenticated"
    When a visitor requests "/metrics" of the <service> service
    Then the request succeeds
    And the metrics include the families "http_requests_total, http_request_duration_seconds, authn_revocation_errors_total, ratelimit_fail_open_total"

    Examples:
      | service |
      | auth    |
      | todo    |

  @concurrency
  Scenario: Parallel edits with the same version have one winner
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And project "Launch" has a todo "Learn Go" in "pending"
    When 10 edits of todo "Learn Go" are sent at the same time by "alice" with the same version
    Then exactly 1 request succeeds
    And exactly 9 requests fail with status 409 and error code "conflict"

  @concurrency
  Scenario: Parallel moves leave a consistent order
    Given "alice" is logged in
    And "alice" has a project "Launch"
    And project "Launch" has the following todos:
      | title | status  |
      | A     | pending |
      | B     | pending |
      | C     | pending |
      | D     | pending |
      | E     | pending |
      | F     | pending |
    When "alice" moves the todos "A, B, C, D, E, F" to "done" at the same time
    Then every request succeeds
    And the "done" column of project "Launch" holds "A, B, C, D, E, F" in one consistent order
