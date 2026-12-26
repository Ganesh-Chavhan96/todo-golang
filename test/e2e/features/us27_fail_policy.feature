@US-27 @resilience
Feature: Behave safely when Valkey is unavailable

  As an operator
  I want a defined fail policy
  So that an outage never lets revoked tokens through

  Background:
    Given "alice" is logged in
    And "alice" has a project "Launch"

  @AC-27.1 @fault-injection @service-level
  Scenario Outline: Revocation checks fail closed
    Given Valkey is unavailable
    When "alice" <action>
    Then the request fails with status 503 and error code "unavailable"

    Examples:
      | action                    |
      | requests their profile    |
      | requests the project list |
      | requests project "Launch" |

  @AC-27.2 @fault-injection @service-level
  Scenario: Rate limits fail open
    Given Valkey is unavailable
    When a visitor sends 6 logins for identifier "alice" within one minute
    Then no response is rate limited

  @AC-27.3
  Scenario: The cached board never hides a write
    Given "alice" has requested the board of project "Launch"
    When "alice" creates a todo "Learn Go" in project "Launch"
    Then the board of project "Launch" contains "Learn Go"
