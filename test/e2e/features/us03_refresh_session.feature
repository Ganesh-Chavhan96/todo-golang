@US-03 @auth
Feature: Refresh a session

  As a logged-in user
  I want my refresh token to rotate on every use
  So that a stolen token can't be used quietly

  Background:
    Given "alice" is logged in

  @AC-03.1
  Scenario: Refreshing returns a new token pair
    When "alice" refreshes the session
    Then the request succeeds
    And the response contains an access token and a refresh token
    And the refresh token differs from the previous refresh token

  @AC-03.2
  Scenario: Reusing an old refresh token revokes the whole token family
    Given "alice" has refreshed the session
    When "alice" refreshes the session with the previous refresh token
    Then the request fails with status 401 and error code "unauthenticated"
    When "alice" refreshes the session
    Then the request fails with status 401 and error code "unauthenticated"

  @AC-03.3
  Scenario: Reuse detection leaves other sessions alone
    Given "alice" has a second session
    And "alice" has refreshed the session
    When "alice" refreshes the session with the previous refresh token
    And "alice" refreshes the second session
    Then the request succeeds

  @AC-03.4 @time-control @service-level
  Scenario: A refresh token expires after 7 days
    Given 8 days have passed
    When "alice" refreshes the session
    Then the request fails with status 401 and error code "unauthenticated"
